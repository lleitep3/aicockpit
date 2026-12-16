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
