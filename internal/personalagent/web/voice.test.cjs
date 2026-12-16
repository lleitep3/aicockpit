const test = require("node:test");
const assert = require("node:assert/strict");
const {crc32,encodeEvent,audioEvent,decodeEvents,transcriptAccumulator,validSession}=require("./voice.js");

test("CRC32 standard vector and audio event frame",()=>{
  assert.equal(crc32(Buffer.from("123456789")),0xcbf43926);
  const pcm=Uint8Array.from([0,0,255,127,0,128]);
  const [frame]=decodeEvents(audioEvent(pcm));
  assert.equal(frame.headers[":event-type"],"AudioEvent");
  assert.equal(frame.headers[":content-type"],"application/octet-stream");
  assert.deepEqual(frame.payload,pcm);
  assert.equal(decodeEvents(audioEvent(new Uint8Array()))[0].payload.length,0);
});
test("multiple frames, corruption, truncation and invalid header length",()=>{
  const one=audioEvent(Uint8Array.from([1,2]));
  const two=encodeEvent({":event-type":"TranscriptEvent"},Buffer.from("{}"));
  assert.equal(decodeEvents(Buffer.concat([one,two])).length,2);
  const corrupt=one.slice();corrupt[corrupt.length-5]^=1;
  assert.throws(()=>decodeEvents(corrupt),/checksum/);
  assert.throws(()=>decodeEvents(one.slice(0,8)),/Incomplete/);
  assert.throws(()=>decodeEvents(one.slice(0,-1)),/size/);
  const bad=one.slice();new DataView(bad.buffer).setUint32(4,bad.length);
  assert.throws(()=>decodeEvents(bad),/size/);
});
test("partial results do not become duplicated or unconfirmed final text",()=>{
  const t=transcriptAccumulator();
  const result=(id,partial,text,start=0)=>({Transcript:{Results:[{ResultId:id,IsPartial:partial,StartTime:start,Alternatives:[{Transcript:text}]}]}});
  t.add(result("r1",true,"Bom"));
  assert.equal(t.preview(),"Bom");assert.equal(t.finalText(),"");
  t.add(result("r1",false,"Bom dia."));
  t.add(result("r1",false,"Bom dia."));
  t.add(result("r2",true,"Como",1));
  assert.equal(t.preview(),"Bom dia. Como");assert.equal(t.finalText(),"Bom dia.");
  t.add(result("r2",false,"Como vai?",1));
  assert.equal(t.finalText(),"Bom dia. Como vai?");
  t.add(result("r2",true,"Como",1));
  assert.equal(t.preview(),"Bom dia. Como vai?");
});
test("only the intended regional Transcribe WebSocket is accepted",()=>{
  const base={language:"pt-BR",sample_rate:16000,url:"wss://transcribestreaming.sa-east-1.amazonaws.com:8443/stream-transcription-websocket?test=1"};
  assert.equal(validSession(base),true);
  assert.equal(validSession({...base,url:"wss://other.example/"}),false);
  assert.equal(validSession({...base,url:base.url.replace("wss:","ws:")}),false);
  assert.equal(validSession({...base,sample_rate:48000}),false);
  assert.equal(validSession({...base,language:"en-US"}),false);
});

function simulatedBrowser() {
  let socket, node, stopped=0;
  const chain={connect(target){return target;},disconnect(){}};
  class AudioContext {
    constructor(){this.sampleRate=16000;this.state="suspended";this.audioWorklet={addModule:async()=>{}};this.destination={};}
    async resume(){this.state="running";}
    async close(){this.state="closed";}
    createMediaStreamSource(){return {...chain};}
    createGain(){return {...chain,gain:{value:1}};}
  }
  class AudioWorkletNode {
    constructor(){Object.assign(this,chain);this.port={postMessage:()=>{this.port.onmessage({data:{type:"flushed"}});}};node=this;}
  }
  class WebSocket {
    constructor(){socket=this;this.readyState=0;this.bufferedAmount=0;this.sent=[];}
    send(frame){this.sent.push(frame);}
    close(){this.readyState=3;}
    open(){this.readyState=1;this.onopen();}
    receive(frame){this.onmessage({data:frame.buffer});}
    finish(){this.readyState=3;this.onclose({code:1000,wasClean:true});}
  }
  const track={stop(){stopped++;}};
  const stream={getTracks:()=>[track],getAudioTracks:()=>[track]};
  const timers=new Set();
  const host={navigator:{mediaDevices:{getUserMedia:async()=>stream}},AudioContext,AudioWorkletNode,WebSocket,
    setTimeout(fn){const id={fn};timers.add(id);return id;},clearTimeout(id){timers.delete(id);}};
  return {host,get socket(){return socket;},get node(){return node;},get stopped(){return stopped;},timers};
}
const sessionFixture={language:"pt-BR",sample_rate:16000,max_recording_seconds:180,url:"wss://transcribestreaming.sa-east-1.amazonaws.com:8443/stream-transcription-websocket?fixture"};
function transcriptFrame(id,partial,text){
  return encodeEvent({":event-type":"TranscriptEvent",":message-type":"event"},new TextEncoder().encode(JSON.stringify({Transcript:{Results:[{ResultId:id,IsPartial:partial,Alternatives:[{Transcript:text}]}]}})));
}
test("recorder streams, stops microphone and returns only confirmed text",async()=>{
  const sim=simulatedBrowser(), phases=[], results=[], errors=[];
  const recorder=require("./voice.js").createRecorder({requestSession:async()=>sessionFixture,onState:x=>phases.push(x),onFinish:(...x)=>results.push(x),onError:x=>errors.push(x)},sim.host);
  await recorder.start();
  assert.equal(recorder.phase,"connecting");assert.equal(sim.socket.sent.length,0);
  sim.socket.open();assert.equal(recorder.phase,"recording");
  sim.node.port.onmessage({data:{type:"audio",data:Uint8Array.from([0,0,1,0]).buffer}});
  assert.equal(decodeEvents(sim.socket.sent[0])[0].payload.length,4);
  sim.socket.receive(transcriptFrame("a",true,"Bom"));
  sim.socket.receive(transcriptFrame("a",false,"Bom dia."));
  assert.equal(results.length,0);
  recorder.stop();assert.equal(recorder.phase,"finishing");
  assert.ok(sim.stopped>0);assert.equal(decodeEvents(sim.socket.sent.at(-1))[0].payload.length,0);
  sim.socket.finish();
  assert.deepEqual(phases,["connecting","recording","finishing","idle"]);
  assert.deepEqual(results,[["Bom dia.",""]]);assert.deepEqual(errors,[]);assert.equal(sim.timers.size,0);
});
test("discarding an active recording never returns a draft and closes resources",async()=>{
  const sim=simulatedBrowser(), results=[], errors=[];
  const recorder=require("./voice.js").createRecorder({requestSession:async()=>sessionFixture,onFinish:x=>results.push(x),onError:x=>errors.push(x)},sim.host);
  await recorder.start();sim.socket.open();sim.socket.receive(transcriptFrame("a",false,"Texto"));
  recorder.cancel();
  assert.equal(recorder.busy,false);assert.equal(sim.socket.readyState,3);assert.ok(sim.stopped>0);assert.equal(sim.timers.size,0);
  assert.deepEqual(results,[]);assert.deepEqual(errors,[]);
});
test("a signing or account validation error never opens a socket",async()=>{
  const sim=simulatedBrowser(), errors=[];
  const recorder=require("./voice.js").createRecorder({requestSession:async()=>{throw Error("Conta DEV divergente");},onError:x=>errors.push(x)},sim.host);
  await recorder.start();
  assert.equal(sim.socket,undefined);assert.equal(recorder.busy,false);assert.ok(sim.stopped>0);assert.deepEqual(errors,["Conta DEV divergente"]);
});
