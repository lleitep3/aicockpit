/* Send 100 ms mono PCM signed 16-bit little-endian chunks, never WAV. */
class CockpitPCM16 extends AudioWorkletProcessor {
  constructor() {
    super();
    this.buffer = new ArrayBuffer(1600*2);
    this.view = new DataView(this.buffer);
    this.offset = 0;
    this.closed = false;
    this.port.onmessage = event => {
      if (event.data?.type !== "flush" || this.closed) return;
      this.closed = true;
      if (this.offset) this.emit(); // remainder is padded with silence
      this.port.postMessage({type:"flushed"});
    };
  }
  emit() {
    this.port.postMessage({type:"audio",data:this.buffer},[this.buffer]);
    this.buffer = new ArrayBuffer(1600*2);
    this.view = new DataView(this.buffer);
    this.offset=0;
  }
  process(inputs,outputs) {
    for(const output of outputs[0]||[])output.fill(0);
    if(this.closed)return true;
    const samples=inputs[0]?.[0];
    if(!samples)return true;
    for(const raw of samples){
      const value=Math.max(-1,Math.min(1,raw));
      this.view.setInt16(this.offset*2,value<0?Math.round(value*32768):Math.round(value*32767),true);
      if(++this.offset===1600)this.emit();
    }
    return true;
  }
}
registerProcessor("cockpit-pcm16",CockpitPCM16);
