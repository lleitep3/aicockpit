const test=require("node:test");
const assert=require("node:assert/strict");
const fs=require("node:fs");
const path=require("node:path");
const source=fs.readFileSync(path.join(__dirname,"operations.js"),"utf8");

function fixture(){
  class Element{
    constructor(tag="div"){
      this.tag=tag;this.children=[];this.dataset={};this.events={};
      const classes=new Set();
      this.classList={add:x=>classes.add(x),remove:x=>classes.delete(x),contains:x=>classes.has(x),toggle:(x,on)=>{if(on)classes.add(x);else classes.delete(x);}};
      this.hidden=false;this.textContent="";this.value="";
    }
    append(...items){this.children.push(...items);}
    replaceChildren(...items){this.children=items;}
    setAttribute(name,value){this[name]=value;}
    addEventListener(name,fn){this.events[name]=fn;}
    querySelectorAll(tag){return this.children.filter(x=>x.tag===tag);}
    get options(){return this.children;}
    getClientRects(){return this.hidden?[]:[{}];}
    focus(){}
  }
  const elements=new Map();
  const element=id=>{if(!elements.has(id))elements.set(id,new Element());return elements.get(id);};
  const doc={body:new Element("body"),hidden:false,createElement:tag=>new Element(tag),getElementById:element,querySelector:element,addEventListener(){}};
  const window={crypto:{randomUUID:()=>"browser-abcdefghijklmnop"},location:{search:""},setInterval(){},setTimeout(){}};
  const state={conversation:{id:"copy-session",agent_id:"copy",assistant_mode:true},activeTurn:"turn",activeTurnConversationID:"copy-session",conversations:[]};
  const stamp="2026-12-16T15:21:03.123456789Z";
  const task={id:"task",title:"Correção",status:"todo",updated_at:stamp,demand:{source_conversation_id:"copy-session",status:"planned",workflow_id:"bugfix",workflow_version:1,stages:[]}};
  const projects=[{id:"p",name:"Projeto",tasks:[task]}];
  const receipts=[];
  let stateReads=0, fail=false;
  async function api(route,options){
    // Reproduce the independent objects returned by HTTP JSON decoding.
    if(route==="/projects"){stateReads++;if(fail)throw Error("offline");return JSON.parse(JSON.stringify({projects}));}
    if(route==="/conversations?summary=true")return {conversations:[]};
    if(route==="/providers")return {providers:[]};
    if(route==="/assistant/profile")return {workflows:[]};
    if(route.endsWith("/ui-receipt")){receipts.push(JSON.parse(options.body));return {status:"received"};}
    throw Error("Unexpected route "+route);
  }
  class SearchParams{get(){return null;}}
  new Function("window","document","state","api","cancelCopyVoice","URLSearchParams","showToast",source)(window,doc,state,api,()=>{},SearchParams,()=>{});
  const ops=window.CockpitOperations;
  function request(id="request"){
    const context=ops.contextSelection();
    return {id,client_id:context.ui_client_id,navigation_revision:context.navigation_revision,expires_at:new Date(Date.now()+10000).toISOString(),
      target:{view:"task",project_id:"p",task_id:"task",status:task.demand.status,updated_at:stamp}};
  }
  return {ops,doc,element,state,task,receipts,request,get stateReads(){return stateReads;},setFail(){fail=true;}};
}
test("Copy SSE view handler refreshes and renders task before acknowledging",async()=>{
  const f=fixture();f.ops.start();await f.ops.refresh();
  const request=f.request(),reads=f.stateReads;
  await f.ops.handleViewRequest("copy-session","turn",request);
  assert.ok(f.stateReads>reads);
  assert.equal(f.receipts.length,1);
  assert.equal(f.receipts[0].rendered,true);
  assert.equal(f.receipts[0].target.status,"planned");
  assert.equal(f.receipts[0].target.updated_at,request.target.updated_at);
  assert.equal(JSON.parse(f.element("ops-view").dataset.renderedView).task_id,"task");
  await f.ops.handleViewRequest("copy-session","turn",request);
  assert.equal(f.receipts.length,1);
});
test("Copy view handler preserves manual navigation and reports failed refresh",async()=>{
  const f=fixture();f.ops.start();await f.ops.refresh();
  const stale=f.request("manual");
  const tasks=f.element("ops-menu").children.find(b=>b.dataset.page==="tasks");
  tasks.events.click();
  await f.ops.handleViewRequest("copy-session","turn",stale);
  assert.equal(f.receipts[0].rendered,false);
  assert.equal(f.receipts[0].reason,"user_navigation_or_inactive");
  assert.equal(JSON.parse(f.element("ops-view").dataset.renderedView).view,"tasks");
  const request=f.request("offline");f.setFail();
  await f.ops.handleViewRequest("copy-session","turn",request);
  assert.equal(f.receipts[1].rendered,false);
  assert.equal(f.receipts[1].reason,"refresh_failed");
});
test("Copy ignores other tabs and emits one meaningful watched update",async()=>{
  const f=fixture();f.ops.start();await f.ops.refresh();
  await f.ops.handleViewRequest("copy-session","turn",{...f.request(),client_id:"another"});
  assert.equal(f.receipts.length,0);
  f.task.demand.status="waiting_runtime";
  await f.ops.refresh({fresh:true});
  assert.equal(f.element("ops-copy-notice").hidden,false);
  assert.match(f.element("ops-copy-notice-text").textContent,/Aguardando runtime/);
  f.element("ops-copy-notice-dismiss").events.click();
  await f.ops.refresh({fresh:true});
  assert.equal(f.element("ops-copy-notice").hidden,true);
});
