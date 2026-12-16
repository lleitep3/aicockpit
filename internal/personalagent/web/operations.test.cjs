const test = require("node:test");
const assert = require("node:assert/strict");
const {overview,statusLabel,copySessions,showCopyAction,copyTurnNotice} = require("./operations.js");

test("overview scopes actual tasks and excludes archived/assistant sessions", () => {
  const projects = [{id:"a",name:"A",tasks:[{id:"1",status:"inProgress"},{id:"2",status:"done"},{id:"3",status:"blocked"},{id:"4",status:"monitoring"}]},{id:"b",name:"B",tasks:[{id:"1",status:"todo"}]}];
  const sessions = [{id:"a1",project_id:"a",latest_turn_status:"running"},{id:"a2",project_id:"a",assistant_mode:true,latest_turn_status:"running"},{id:"a3",project_id:"a",archived:true,latest_turn_status:"running"},{id:"b1",project_id:"b",latest_turn_status:"running"}];
  const result = overview(projects,sessions,"a");
  assert.equal(result.tasks.length,4);
  assert.equal(result.active,2);
  assert.equal(result.done,1);
  assert.equal(result.blocked,1);
  assert.equal(result.running,1);
  assert.equal(result.tasks[0].projectID,"a");
  assert.equal(overview(projects,sessions,"").tasks.length,5);
  assert.equal(overview(projects,sessions,"missing").tasks.length,0);
});
test("absent tasks do not become invented task data", () => {
  assert.deepEqual(overview([{id:"a",task_count:7}],[],"a").tasks,[]);
  assert.equal(statusLabel("new_state"),"new_state");
  assert.equal(statusLabel(""),"Não informado");
  assert.equal(statusLabel("in_progress"),"Em andamento");
});
test("waiting runtime is blocked, not running", () => {
  const v = overview([{id:"a",tasks:[{id:"1",status:"todo",demand:{status:"waiting_runtime"}}]}],[],"a");
  assert.equal(v.blocked,1);
  assert.equal(v.active,0);
  assert.equal(v.running,0);
  assert.equal(statusLabel("waiting_runtime"),"Aguardando runtime");
});

test("Copy history is separate from execution history and scoped to the native agent", () => {
  const sessions = [
    {id:"copy",assistant_mode:true,agent_id:"copy"},
    {id:"old",assistant_mode:true},
    {id:"archived",assistant_mode:true,agent_id:"copy",archived:true},
    {id:"executor",agent_id:"fullstack-engineer"},
  ];
  assert.deepEqual(copySessions(sessions).map(s=>s.id),["copy"]);
  assert.deepEqual(overview([],sessions,"").sessions.map(s=>s.id),["executor"]);
});
test("Copy only surfaces actionable decisions and understandable errors", () => {
  assert.equal(showCopyAction("pending"),true);
  assert.equal(showCopyAction("approved"),true);
  assert.equal(showCopyAction("queued"),false);
  assert.equal(showCopyAction("rejected"),false);
  assert.equal(copyTurnNotice({status:"completed"}),"");
  assert.equal(copyTurnNotice({status:"running"}),"");
  assert.match(copyTurnNotice({status:"failed",error:"technical details"}),/histórico/);
  assert.doesNotMatch(copyTurnNotice({status:"failed",error:"technical details"}),/technical details/);
});

test("Copy receives selected project and task as structured context",()=>{
  const {selectionForCopy}=require("./operations.js");
  assert.deepEqual(selectionForCopy("p1",null),{project_id:"p1",task_id:""});
  assert.deepEqual(selectionForCopy("p1",{projectID:"p2",id:"t"}),{project_id:"p2",task_id:"t"});
  assert.deepEqual(selectionForCopy("",null),{project_id:"",task_id:""});
});
test("diagnostic export keeps message roles and omits attachment bodies and approval payloads",()=>{
  const {diagnosticExport}=require("./operations.js");
  const result=diagnosticExport({id:"s",messages:[{role:"user",content:"Oi",attachments:[{content:"binary"}]}],turns:[{id:"t",workspace:"secret-path"}],assistant_actions:[{content:"secret-action"}]});
  assert.equal(result.messages[0].role,"user");
  assert.equal(result.messages[0].attachments,undefined);
  assert.equal(result.turns[0].workspace,undefined);
  assert.equal(result.assistant_actions,undefined);
});

test("render receipt matches the exact canonical task revision and status",()=>{
  const {viewMarker,matchesView}=require("./operations.js");
  const task={id:"t",projectID:"p",status:"todo",updated_at:"2026-12-16T15:21:03.123456789Z",demand:{status:"planned"}};
  const marker=viewMarker("task","",task,null);
  const target={view:"task",project_id:"p",task_id:"t",status:"planned",updated_at:task.updated_at};
  assert.equal(matchesView(marker,target),true);
  assert.equal(matchesView(marker,{...target,status:"running"}),false);
  assert.equal(matchesView(marker,{...target,updated_at:"2026-12-16T15:21:03.123456788Z"}),false);
  assert.equal(matchesView(marker,{...target,project_id:"other"}),false);
  assert.equal(viewMarker("task","p",null,null),null);
  assert.equal(matchesView(viewMarker("overview","p",null,null),{view:"overview",project_id:"p",updated_at:"0001-01-01T00:00:00Z"}),true);
});
test("view requests cannot navigate another tab, an expired turn or after manual navigation",()=>{
  const {eligibleView}=require("./operations.js");
  const now=Date.parse("2026-12-16T15:21:03Z");
  const request={client_id:"browser",navigation_revision:4,expires_at:"2026-12-16T15:21:13Z"};
  assert.equal(eligibleView(request,"browser",4,now,true,true),true);
  for(const args of [["other",4,now,true,true],["browser",5,now,true,true],["browser",4,now,false,true],["browser",4,now,true,false],["browser",4,now+10000,true,true]])assert.equal(eligibleView(request,...args),false);
});
test("watched updates are relevant, deduplicated by actual state, and distinguish sessions from tasks",()=>{
  const {watchedChanges}=require("./operations.js");
  const task={id:"t",projectID:"p",title:"Corrigir login",status:"todo",demand:{source_conversation_id:"copy",status:"planned",stages:[{id:"validation",name:"Validação",status:"planned",session_ids:["s"]}]}};
  const other={id:"other",projectID:"q",title:"Outra",status:"todo",demand:{source_conversation_id:"another"}};
  const before={tasks:[task,other],sessions:[{id:"s",latest_turn_status:"running",title:"QA"}]};
  const after={tasks:[{...task,updated_at:"new"},{...other,status:"done"}],sessions:[{id:"s",latest_turn_status:"completed",title:"QA",project_id:"p"}]};
  const scope={conversationID:"copy"};
  assert.deepEqual(watchedChanges(null,after,scope),[]);
  const updates=watchedChanges(before,after,scope);
  assert.equal(updates.length,1);
  assert.equal(updates[0].target.view,"session");
  assert.match(updates[0].text,/sessão concluída/);
  assert.deepEqual(watchedChanges(after,after,scope),[]);
  assert.deepEqual(watchedChanges(before,after,{conversationID:"different"}),[]);
  const blocked={...after,tasks:[{...task,demand:{...task.demand,status:"waiting_runtime"}}]};
  assert.match(watchedChanges(after,blocked,scope)[0].text,/Aguardando runtime/);
});

test("receipt omits missing revisions but preserves exact record timestamps",()=>{
  const {viewMarker,receiptTarget}=require("./operations.js");
  const overview=viewMarker("overview","p",null,null);
  const receipt=receiptTarget(overview);
  assert.equal(receipt.updated_at,undefined);
  assert.equal(receipt.view,"overview");
  const stamp="2026-12-16T15:21:03.123456789Z";
  assert.equal(receiptTarget({...overview,updated_at:stamp}).updated_at,stamp);
  assert.equal(overview.updated_at,"");
});

test("context status uses the reported model window rather than accumulated conversation usage",()=>{
  const {copyContextStatus}=require("./operations.js");
  assert.equal(copyContextStatus({tokens:96000,window:128000}).percent,75);
  assert.equal(copyContextStatus({tokens:230400,window:256000}).percent,90);
  assert.match(copyContextStatus({tokens:230400,window:256000}).label,/compactar/);
  assert.equal(copyContextStatus({tokens:1000,window:0}),null);
  assert.equal(copyContextStatus(null),null);
});
