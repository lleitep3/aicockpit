/* Amazon Transcribe WebSocket protocol; credentials are resolved by the local server. */
(function exposeVoice(global) {
  const sampleRate = 16000;
  const endpoint = "transcribestreaming.sa-east-1.amazonaws.com:8443";
  const streamPath = "/stream-transcription-websocket";
  const encoder = new TextEncoder();
  const decoder = new TextDecoder();
  const crcTable = Uint32Array.from({length:256}, (_, i) => {
    let crc = i;
    for (let bit=0; bit<8; bit++) crc = (crc & 1) ? 0xedb88320 ^ (crc >>> 1) : crc >>> 1;
    return crc >>> 0;
  });
  function crc32(bytes) {
    let crc = 0xffffffff;
    for (const byte of bytes) crc = crcTable[(crc ^ byte) & 255] ^ (crc >>> 8);
    return (crc ^ 0xffffffff) >>> 0;
  }
  function encodeEvent(headers, payload = new Uint8Array()) {
    const parts = Object.entries(headers).map(([key,value]) => {
      const name = encoder.encode(key), text = encoder.encode(value);
      if (name.length > 255 || text.length > 65535) throw new Error("Invalid event header");
      const bytes = new Uint8Array(4 + name.length + text.length);
      bytes[0] = name.length;
      bytes.set(name, 1);
      bytes[1+name.length] = 7; // event-stream string
      new DataView(bytes.buffer).setUint16(2+name.length, text.length);
      bytes.set(text, 4+name.length);
      return bytes;
    });
    const headerLength = parts.reduce((sum, part) => sum+part.length, 0);
    const frame = new Uint8Array(16+headerLength+payload.length);
    const view = new DataView(frame.buffer);
    view.setUint32(0, frame.length);
    view.setUint32(4, headerLength);
    view.setUint32(8, crc32(frame.subarray(0,8)));
    let offset = 12;
    for (const part of parts) { frame.set(part, offset); offset+=part.length; }
    frame.set(payload, offset);
    view.setUint32(frame.length-4, crc32(frame.subarray(0,-4)));
    return frame;
  }
  function audioEvent(bytes) {
    return encodeEvent({":content-type":"application/octet-stream",":event-type":"AudioEvent",":message-type":"event"}, bytes);
  }
  function decodeEvents(input) {
    const bytes = input instanceof Uint8Array ? input : new Uint8Array(input);
    const frames = [];
    let offset = 0;
    while (offset < bytes.length) {
      if (bytes.length-offset < 16) throw new Error("Incomplete event-stream frame");
      const view = new DataView(bytes.buffer, bytes.byteOffset+offset, bytes.length-offset);
      const length = view.getUint32(0), headerLength = view.getUint32(4);
      if (length < 16 || length > bytes.length-offset || headerLength > length-16) throw new Error("Invalid event-stream size");
      const frame = bytes.subarray(offset, offset+length);
      if (view.getUint32(8) !== crc32(frame.subarray(0,8)) || view.getUint32(length-4) !== crc32(frame.subarray(0,-4))) throw new Error("Invalid event-stream checksum");
      let pos=12;
      const end=12+headerLength, headers=Object.create(null);
      while (pos<end) {
        const nameLength=frame[pos++];
        if (!nameLength || pos+nameLength+3>end) throw new Error("Invalid event header");
        const key=decoder.decode(frame.subarray(pos,pos+nameLength)); pos+=nameLength;
        if (frame[pos++]!==7) throw new Error("Unexpected event header type");
        const size=view.getUint16(pos); pos+=2;
        if (pos+size>end) throw new Error("Invalid event header length");
        headers[key]=decoder.decode(frame.subarray(pos,pos+size)); pos+=size;
      }
      frames.push({headers,payload:frame.slice(end,length-4)});
      offset+=length;
    }
    return frames;
  }
  function transcriptAccumulator() {
    const completed = new Map();
    let partial = "";
    function finalText() {
      return [...completed.values()].sort((a,b)=>a.start-b.start).map(x=>x.text).join(" ").trim();
    }
    return {
      add(event) {
        const results = event?.Transcript?.Results;
        if (!Array.isArray(results) || !results.length) return;
        const pending=[];
        for (const result of results) {
          const text=String(result.Alternatives?.[0]?.Transcript||"").trim();
          if (!text) continue;
          const key=result.ResultId || String(result.StartTime ?? text);
          if (result.IsPartial) {
            if (!completed.has(key)) pending.push(text);
          } else completed.set(key,{start:Number(result.StartTime)||0,text});
        }
        partial=pending.join(" ");
      },
      finalText,
      preview() { return [finalText(),partial].filter(Boolean).join(" "); }
    };
  }
  function validSession(value) {
    if (!value || value.sample_rate !== sampleRate || value.language !== "pt-BR") return false;
    try {
      const url=new URL(value.url);
      return url.protocol==="wss:" && url.host===endpoint && url.pathname===streamPath && !url.username && !url.password;
    } catch { return false; }
  }

  // The browser sends microphone audio only after an explicit user action.
  // No audio is recorded to disk and no transcript is automatically submitted.
  function createRecorder(options, host=global) {
    let phase="idle", attempt=null;
    const state = next => { phase=next; options.onState?.(next); };
    function clear(attemptToClear) {
      const a=attemptToClear;
      if (!a) return;
      a.abort.abort();
      for (const timer of a.timers) host.clearTimeout(timer);
      a.timers.clear();
      a.node?.disconnect();
      a.source?.disconnect();
      a.mute?.disconnect();
      a.stream?.getTracks().forEach(t=>t.stop());
      if (a.context && a.context.state!=="closed") void a.context.close().catch(()=>{});
      if (a.socket) {
        a.socket.onopen=a.socket.onmessage=a.socket.onerror=a.socket.onclose=null;
        if (a.socket.readyState<2) a.socket.close();
      }
    }
    function timer(a, ms, callback) {
      const id=host.setTimeout(()=>{a.timers.delete(id);if(attempt===a)callback();},ms);
      a.timers.add(id);return id;
    }
    function conclude(a,error="",discard=false) {
      if (attempt!==a) return;
      attempt=null;
      const transcript=discard?"":a.transcript.finalText();
      clear(a);
      options.onPreview?.("");
      state("idle");
      if (transcript) options.onFinish?.(transcript,error);
      else if (!discard) options.onError?.(error||"Não foi detectada fala. Tente novamente.");
    }
    function fail(a,message) { conclude(a,message); }
    function send(a,bytes) {
      if (attempt!==a || a.socket?.readyState!==1) return false;
      if (a.socket.bufferedAmount>256*1024) { fail(a,"Conexão lenta com a AWS. Gravação interrompida.");return false; }
      try { a.socket.send(audioEvent(bytes));return true; }
      catch { fail(a,"A transmissão de áudio foi interrompida.");return false; }
    }
    function stop() {
      const a=attempt;
      if (!a) return;
      if (phase==="connecting") { conclude(a,"",true);return; }
      if (phase!=="recording") return;
      state("finishing");
      // Flush the final PCM chunk before the empty end-of-stream event.
      a.node.port.postMessage({type:"flush"});
      timer(a,700,()=>endStream(a));
    }
    function endStream(a) {
      if(attempt!==a || a.ended)return;
      a.ended=true;
      a.stream?.getTracks().forEach(track=>track.stop());
      a.source?.disconnect();
      a.node?.disconnect();
      a.mute?.disconnect();
      if (a.context && a.context.state!=="closed") void a.context.close().catch(()=>{});
      if (send(a,new Uint8Array())) timer(a,12000,()=>fail(a,"A AWS não confirmou o final da transcrição. O texto confirmado foi preservado."));
      else if(attempt===a) fail(a,"A conexão terminou antes da confirmação da transcrição.");
    }
    async function start() {
      if (attempt) return;
      if (!host.navigator?.mediaDevices?.getUserMedia || !host.AudioContext || !host.AudioWorkletNode || !host.WebSocket) {
        options.onError?.("O navegador não oferece captura de áudio em contexto seguro. Use o Cockpit em localhost no Chrome.");
        return;
      }
      const a={abort:new AbortController(),timers:new Set(),transcript:transcriptAccumulator(),ended:false};
      attempt=a;state("connecting");
      timer(a,45000,()=>fail(a,"Não foi possível iniciar o microfone e a sessão AWS a tempo."));
      try {
        // Create/resume the audio context directly within the click gesture.
        a.context=new host.AudioContext({sampleRate,latencyHint:"interactive"});
        await a.context.resume();
        if(attempt!==a)return;
        if(a.context.sampleRate!==sampleRate)throw new Error("O navegador não disponibilizou áudio a 16 kHz.");
        const media=await host.navigator.mediaDevices.getUserMedia({audio:{channelCount:1,echoCancellation:true,noiseSuppression:true,autoGainControl:true},video:false});
        if(attempt!==a){media.getTracks().forEach(t=>t.stop());return;}
        a.stream=media;
        await a.context.audioWorklet.addModule("/voice-worklet.js");
        if(attempt!==a)return;
        const session=await options.requestSession(a.abort.signal);
        if(attempt!==a)return;
        if(!validSession(session))throw new Error("Sessão de transcrição inválida.");
        // Do not include the signed URL in logs, errors or DOM.
        try { a.socket=new host.WebSocket(session.url); }
        catch { fail(a,"Não foi possível abrir a conexão segura com o AWS Transcribe.");return; }
        a.socket.binaryType="arraybuffer";
        a.socket.onopen=()=>{
          if(attempt!==a)return;
          for(const id of a.timers)host.clearTimeout(id);
          a.timers.clear();
          try {
            a.source=a.context.createMediaStreamSource(a.stream);
            a.node=new host.AudioWorkletNode(a.context,"cockpit-pcm16",{numberOfInputs:1,numberOfOutputs:1,outputChannelCount:[1]});
            a.mute=a.context.createGain();a.mute.gain.value=0;
            a.node.port.onmessage=event=>{
              if(attempt!==a || a.ended)return;
              if(event.data?.type==="audio" && event.data.data instanceof ArrayBuffer)send(a,new Uint8Array(event.data.data));
              if(event.data?.type==="flushed")endStream(a);
            };
            a.source.connect(a.node).connect(a.mute).connect(a.context.destination);
            state("recording");
            const limit=Math.min(180,Math.max(1,Number(session.max_recording_seconds)||180));
            timer(a,limit*1000,stop);
            for(const track of a.stream.getAudioTracks())track.onended=()=>{if(attempt===a&&phase==="recording")stop();};
          } catch { fail(a,"Não foi possível preparar a captura do microfone."); }
        };
        a.socket.onmessage=event=>{
          if(attempt!==a)return;
          try {
            for(const frame of decodeEvents(event.data)){
              if(frame.headers[":message-type"]==="exception" || frame.headers[":message-type"]==="error"){
                fail(a,"A AWS recusou a transcrição. Confira as permissões e a autenticação DEV.");return;
              }
              if(frame.headers[":event-type"]==="TranscriptEvent"){
                a.transcript.add(JSON.parse(decoder.decode(frame.payload)));
                options.onPreview?.(a.transcript.preview());
              }
            }
          }catch{fail(a,"Não foi possível interpretar a resposta de transcrição da AWS.");}
        };
        a.socket.onerror=()=>fail(a,"Não foi possível conectar ao AWS Transcribe. Verifique rede, credenciais e permissão IAM.");
        a.socket.onclose=event=>{
          if(attempt!==a)return;
          if(a.ended && (event.code===1000 || event.wasClean))conclude(a);
          else fail(a,"A conexão com a AWS foi encerrada antes de concluir a gravação.");
        };
        timer(a,12000,()=>{if(phase==="connecting")fail(a,"Tempo limite na conexão com o AWS Transcribe.");});
      }catch(error){
        if(attempt!==a)return;
        if(error?.name==="NotAllowedError" || error?.name==="PermissionDeniedError") fail(a,"Permita o acesso ao microfone no navegador.");
        else if(error?.name==="NotFoundError") fail(a,"Nenhum microfone foi encontrado.");
        else if(error?.name==="AbortError") conclude(a,"",true);
        else fail(a, a.socket ? "Não foi possível abrir a sessão de transcrição." : String(error?.message||"Não foi possível iniciar o ditado.").slice(0,260));
      }
    }
    return {start,stop,cancel(){if(attempt)conclude(attempt,"",true);},get phase(){return phase;},get busy(){return phase!=="idle";}};
  }
  const api={crc32,encodeEvent,audioEvent,decodeEvents,transcriptAccumulator,validSession,createRecorder};
  if(typeof module!=="undefined"&&module.exports)module.exports=api;
  else global.CockpitVoice=api;
})(globalThis);
