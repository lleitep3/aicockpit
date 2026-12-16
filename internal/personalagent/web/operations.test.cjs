const test = require("node:test");
const assert = require("node:assert/strict");
const {overview,statusLabel} = require("./operations.js");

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
