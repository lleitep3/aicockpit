/* Native operations view. Existing services remain authoritative. */
(function () {
  const create = function operationsModule(host,doc){
  const statusNames={planned:"Planejada",waitingruntime:"Aguardando runtime",todo:"A fazer",backlog:"Backlog",ready:"Pronta",inprogress:"Em andamento",test:"Em teste",review:"Em revisão",validation:"Validação",monitoring:"Em monitoramento",blocked:"Bloqueada",paused:"Pausada",done:"Concluída",cancelled:"Cancelada",running:"Em execução",completed:"Concluída",failed:"Falhou",interrupted:"Interrompida",awaitingapproval:"Aguardando aprovação"};
  const statusKey=value=>String(value||"").toLowerCase().replace(/[\s_-]/g,"");
  const statusLabel=value=>statusNames[statusKey(value)]||String(value||"Não informado");
  function overview(projects,conversations,projectID){
    const selected=projects.filter(p=>!projectID||p.id===projectID);
    const tasks=selected.flatMap(p=>(p.tasks||[]).map(t=>({...t,projectID:p.id,projectName:p.name})));
    const sessions=conversations.filter(s=>!s.assistant_mode&&!s.archived&&(!projectID||s.project_id===projectID));
    return {projects:selected,tasks,sessions,done:tasks.filter(t=>statusKey(t.status)==="done").length,active:tasks.filter(t=>["inprogress","test","review","validation","monitoring"].includes(statusKey(t.status))).length,blocked:tasks.filter(t=>statusKey(t.status)==="blocked"||t.demand?.status==="waiting_runtime").length,running:sessions.filter(s=>statusKey(s.latest_turn_status)==="running").length};
  }
  function copySessions(conversations) {
    return conversations.filter(s=>s.assistant_mode&&s.agent_id==="copy"&&!s.archived);
  }
  function showCopyAction(status) {
    return status==="pending"||status==="approved";
  }
  function copyTurnNotice(turn) {
    if(turn.status==="cancelled")return "Conversa interrompida a seu pedido.";
    if(turn.status==="interrupted")return "A execução foi interrompida. Consulte o histórico da sessão.";
    if(turn.status==="failed"||turn.error)return "Não consegui concluir esta resposta. Consulte o histórico da sessão.";
    return "";
  }
  function selectionForCopy(project, task) {
    return {project_id:task?.projectID||project||"",task_id:task?.id||""};
  }
  function diagnosticExport(session) {
    // Deliberate local export: omit structured attachment and credential fields,
    // workspace paths, approval payloads and provider event contents.
    return {
      id:session.id,agent_id:session.agent_id,agent_version:session.agent_version,
      updated_at:session.updated_at,
      messages:(session.messages||[]).map(m=>({id:m.id,turn_id:m.turn_id,role:m.role,content:m.content,created_at:m.created_at})),
      turns:(session.turns||[]).map(t=>({id:t.id,status:t.status,model_id:t.model_id,context_transfer_mode:t.context_transfer_mode,copy_context:t.copy_context,duration_ms:t.duration_ms,error:t.error})),
      assistant_audit:(session.assistant_audit||[]).map(e=>({turn_id:e.turn_id,tool:e.tool,status:e.status,duration_ms:e.duration_ms,error:e.error,occurred_at:e.occurred_at}))
    };
  }
  const result={statusKey,statusLabel,overview,copySessions,showCopyAction,copyTurnNotice,selectionForCopy,diagnosticExport};
  if(!doc)return result;
  const el=id=>doc.getElementById(id);
  const make=(tag,content,cls)=>{const node=doc.createElement(tag);if(content!==undefined)node.textContent=String(content);if(cls)node.className=cls;return node;};
  const append=(parent,...children)=>{parent.append(...children);return parent;};
  const button=(label,action)=>{const b=make("button",label);b.type="button";b.addEventListener("click",action);return b;};
  const panel=(title,...children)=>append(make("section",undefined,"ops-panel"),make("h2",title),...children);
  const empty=message=>make("p",message,"ops-empty");
  const formatDate=value=>{const time=Date.parse(value);return Number.isFinite(time)&&time>0?new Date(time).toLocaleString("pt-BR"):"Não informado";};
  const nav=[["overview","Visão geral"],["tasks","Tarefas"],["agents","Agentes"],["workflows","Workflows"],["sessions","Sessões"],["knowledge","Conhecimento"],["workspaces","Workspaces"]];
  const data={projects:[],conversations:[],providers:[],profile:null,project:"",page:"overview",task:null,session:null,sessionRequest:0,ready:false,loading:false,open:true,expanded:false};
  function current(){return overview(data.projects,data.conversations,data.project);}
  function contextSelection(){return selectionForCopy(data.project,data.page==="task"?data.task:null);}
  function page(name){if(data.expanded)setAssistantPanel(true,false);data.page=name;data.task=null;data.session=null;data.sessionRequest++;render();}
  function labelStatus(value){return make("span",statusLabel(value),"ops-pill ops-"+statusKey(value));}
  function table(headers,rows){
    const table=make("table");const head=make("thead");append(head,append(make("tr"),...headers.map(h=>make("th",h))));
    const body=make("tbody");for(const row of rows)append(body,append(make("tr"),...row.map(v=>append(make("td"),typeof v==="object"?v:make("span",v)))));
    return append(make("div",undefined,"ops-table"),append(table,head,body));
  }
  function taskTable(tasks){
    return tasks.length?table(["Tarefa","Status","Responsáveis","Atualização"],tasks.map(t=>[button(t.title||t.id,()=>{data.task={id:t.id,projectID:t.projectID};data.page="task";render();}),labelStatus(["waiting_runtime","paused","cancelled"].includes(t.demand?.status)?t.demand.status:t.status),(t.assignees||[]).join(", ")||"Não atribuída",formatDate(t.updated_at||t.created_at)])):empty("Nenhuma tarefa registrada neste projeto.");
  }
  function sessionTable(sessions){
    return sessions.length?table(["Sessão","Estado do último turno","Atualização"],sessions.map(s=>[button(s.title||s.id,()=>openSession(s.id)),labelStatus(s.latest_turn_status),formatDate(s.updated_at)])):empty("Nenhuma sessão vinculada a este projeto.");
  }
  function heading(title,description){return append(make("div",undefined,"ops-heading"),make("h1",title),make("p",description,"ops-muted"));}
  function facts(entries){const list=make("dl",undefined,"ops-facts");for(const [k,v] of entries)append(list,make("dt",k),make("dd",v??"Não informado"));return list;}
  function render(){
    if(!enabled())return;
    const target=el("ops-view");
    const selected=data.projects.find(p=>p.id===data.project);
    el("ops-project-name").textContent=selected?.name||"Todos os projetos";
    const scope=contextSelection();
    el("ops-copy-scope").textContent=scope.project_id?(data.projects.find(p=>p.id===scope.project_id)?.name||scope.project_id)+(scope.task_id?" · "+scope.task_id:""):"Todos os projetos";
    el("ops-crumb").textContent="Operações / "+(nav.find(n=>n[0]===data.page)?.[1]||({task:"Tarefa",session:"Sessão"}[data.page]||"Detalhe"));
    for(const b of el("ops-menu").querySelectorAll("button"))b.setAttribute("aria-current",b.dataset.page===data.page?"page":"false");
    if(!data.ready){target.replaceChildren(empty("Aguardando leitura do estado local."));return;}
    const v=current();
    let nodes=[];
    if(data.page==="overview"){
      const metrics=make("div",undefined,"ops-kpis");
      for(const [label,value] of [["Tarefas",v.tasks.length],["Em andamento",v.active],["Bloqueadas",v.blocked],["Concluídas",v.done]])append(metrics,append(make("section",undefined,"ops-kpi"),make("small",label),make("strong",value)));
      nodes=[heading("Visão geral",selected?.description||"Acompanhe os projetos, tarefas e sessões registrados no Cockpit."),metrics,panel("Tarefas do projeto",taskTable(v.tasks)),panel("Sessões recentes",make("p",v.running+" sessões com último turno registrado em execução. Não equivale a agentes Docker ativos.","ops-muted"),sessionTable(v.sessions.slice(0,6))),panel("Atenção",empty("Copy pode registrar demandas e planos; execução isolada, gates e telemetria aguardam integração."))];
    }else if(data.page==="tasks"){
      nodes=[heading("Tarefas","Quadro persistido do Project Manager."),panel("Todas as tarefas",taskTable(v.tasks))];
    }else if(data.page==="task"){
      const task=v.tasks.find(t=>t.id===data.task?.id&&t.projectID===data.task?.projectID);
      if(!task)nodes=[button("Voltar às tarefas",()=>page("tasks")),empty("Tarefa não encontrada no estado atual.")];
      else nodes=[button("← Tarefas",()=>page("tasks")),heading(task.title||task.id,task.projectName+" · "+task.id),panel("Detalhes",facts([["Status",statusLabel(task.status)],["Responsáveis",(task.assignees||[]).join(", ")||"Não atribuída"],["Repositório",task.repository],["Criada",formatDate(task.created_at)],["Atualizada",formatDate(task.updated_at)]]),make("p",task.description||"Sem descrição registrada.")),panel("Workflow, sessões e evidências",...(task.demand?[facts([["Workflow",task.demand.workflow_id+" · v"+task.demand.workflow_version],["Estado do plano",statusLabel(task.demand.status)],["Prioridade",task.demand.priority||"normal"],["Entregável",task.demand.deliverable],["Critérios",(task.demand.acceptance_criteria||[]).join(" · ")],["Impedimento",task.demand.blocked_reason||"—"]]),table(["Etapa","Agente previsto","Status","Sessões"],(task.demand.stages||[]).map(s=>[s.name,s.agent_id,labelStatus(s.status),String((s.session_ids||[]).length)]))]:[empty("Sem workflow vinculado. Não inferimos vínculos pelo título.")]),button("Consultar Copy",()=>{if(!data.open)toggleAssistant();if(state.conversation&&!state.conversation.assistant_mode){state.conversation=null;renderConversation();}el("message-input").value="Consulte a tarefa "+task.id+" do projeto "+task.projectName+": "+(task.title||"")+". Qual é o próximo direcionamento?";el("message-input").dispatchEvent(new Event("input"));el("message-input").focus();}))];
    }else if(data.page==="sessions"){
      nodes=[heading("Sessões","Histórico das execuções e da supervisão."),panel("Sessões de execução",sessionTable(v.sessions)),panel("Histórico do Copy — todos os projetos",sessionTable(copySessions(data.conversations)))];
    }else if(data.page==="session"){
      const s=data.session;
      nodes=[button("← Sessões",()=>page("sessions")),heading(s?.title||"Sessão",s?.id||"Carregando sessão…")];
      if(s){nodes.push(panel("Metadados",facts([["Workspace",s.workspace],["Provider",s.selection?.provider_id],["Modelo",s.selection?.model_id],["Criada",formatDate(s.created_at)],["Atualizada",formatDate(s.updated_at)]])));
        nodes.push(panel("Turnos",...(s.turns||[]).map(t=>append(make("div",undefined,"ops-turn"),labelStatus(t.status),facts([["Provider / modelo",(t.provider_id||"—")+" / "+(t.model_id||"—")],["Sessão nativa",t.native_session_id],["Duração",Number.isFinite(t.duration_ms)?t.duration_ms+" ms":"Não informado"],["Uso",t.usage?JSON.stringify(t.usage):"Não reportado"],["Eventos",String((t.events||[]).length)],["Erro",t.error||"—"]])))));
        if(s.agent_id==="copy")nodes.push(panel("Detalhes técnicos e auditoria",...(s.turns||[]).map(t=>append(make("div",undefined,"ops-turn"),turnDetails(t),...(s.assistant_audit||[]).filter(e=>e.turn_id===t.id).map(e=>renderAssistantAuditEvent(e)))),empty(!(s.turns||[]).length?"Nenhum turno executado.":"Os registros ficam disponíveis aqui sem interromper a conversa com o Copy.")));
        nodes.push(panel("Chat da sessão",...(s.messages||[]).slice(-40).map(m=>append(make("div",undefined,"ops-turn"),make("strong",m.role),make("p",m.content||""))),make("small","Até 40 mensagens recentes."),button("Exportar diagnóstico",()=>{const payload=diagnosticExport(s);const url=URL.createObjectURL(new Blob([JSON.stringify(payload,null,2)],{type:"application/json"}));const a=make("a");a.href=url;a.download="cockpit-session-"+s.id+".json";a.click();host.setTimeout(()=>URL.revokeObjectURL(url),1000);}),button("Abrir conversa completa",()=>{if(s.agent_id==="copy"&&!data.open)setAssistantPanel(true,false);openConversation(s.id);})));
      }else nodes.push(empty("Carregando ou sessão indisponível."));
    }else if(data.page==="agents"){
      nodes=[heading("Agentes e providers","Disponibilidade detectada pelo runtime atual; perfis de agentes ainda não provisionados."),panel("Providers locais",...data.providers.map(p=>append(make("div",undefined,"ops-turn"),make("strong",p.name||p.id),make("p",p.supported&&p.detected?"Detectado e suportado":"Indisponível ou não suportado"),make("small",p.status||"Status não informado")))),panel("Agente nativo",make("strong",data.profile?.display_name||"Copy"),make("p",data.profile?.description||"Perfil indisponível"),make("small","Skills: "+(data.profile?.skills||[]).join(" · "))),panel("Perfis previstos",make("p","Arquiteto · Full-stack Engineer · Frontend Engineer · QA / Reviewer · DevOps / SRE"),empty("Catálogo proposto; não executável até a integração do Agent Runtime."))];
    }else if(data.page==="workflows"){
      nodes=[heading("Workflows","Catálogo nativo versionado. Execução isolada ainda indisponível."),...(data.profile?.workflows||[]).map(w=>panel(w.name,make("small",w.id+" · v"+w.version),table(["Etapa","Agente previsto","Entregável"],w.stages.map(s=>[s.name,s.agent_id,s.deliverable]))))];
    }else if(data.page==="knowledge"){
      nodes=[heading("Conhecimento","Bases referenciadas pelos projetos cadastrados."),...v.projects.map(p=>panel(p.name,(p.knowledge_bases||[]).length?make("p",p.knowledge_bases.join(" · ")):empty("Sem bases vinculadas.")))];
    }else if(data.page==="workspaces"){
      nodes=[heading("Workspaces","Configuração registrada; não representa inventário de worktrees ou containers."),...v.projects.map(p=>panel(p.name,facts([["Workspaces",(p.workspaces||[]).join(" · ")||p.workspace||"Não informado"],["Repositórios",(p.repositories||[]).join(" · ")||"Não informado"]])))];
    }
    target.replaceChildren(...nodes);
  }
  async function openSession(id){
    const request=++data.sessionRequest;data.page="session";data.session=null;render();
    try{const session=await api("/conversations/"+encodeURIComponent(id));if(request===data.sessionRequest){data.session=session;render();}}
    catch(error){if(request===data.sessionRequest){el("ops-sync").textContent="Falha ao abrir sessão: "+error.message;}}
  }
  async function refresh(){
    if(!enabled()||data.loading)return;
    data.loading=true;el("ops-refresh").disabled=true;
    try{
      const [p,s,a,profile]=await Promise.all([api("/projects"),api("/conversations?summary=true"),api("/providers"),api("/assistant/profile")]);
      data.profile=profile;
      data.projects=p.projects||[];data.conversations=s.conversations||[];data.providers=a.providers||[];
      if(data.project&&!data.projects.some(p=>p.id===data.project))data.project="";
      const select=el("ops-project");
      select.replaceChildren(make("option","Todos os projetos"));
      select.options[0].value="";
      for(const project of data.projects){const option=make("option",project.name);option.value=project.id;select.append(option);}
      select.value=data.project;data.ready=true;
      el("ops-sync").textContent="Estado local consultado às "+new Date().toLocaleTimeString("pt-BR")+" · atualização a cada 15 s";
      render();
    }catch(error){el("ops-sync").textContent="Falha na atualização; dados anteriores podem estar desatualizados: "+error.message;}
    finally{data.loading=false;el("ops-refresh").disabled=false;}
  }
  function enabled(){return doc.body.classList.contains("ops-mode");}
  function setAssistantPanel(open,expanded=false){
    if(!open)cancelCopyVoice();
    data.open=Boolean(open);
    data.expanded=data.open&&Boolean(expanded);
    doc.body.classList.toggle("ops-chat-closed",!data.open);
    doc.body.classList.toggle("ops-chat-expanded",data.expanded);
    el("ops-assistant-toggle").setAttribute("aria-expanded",String(data.open));
    const expand=el("ops-expand-assistant");
    expand.setAttribute("aria-pressed",String(data.expanded));
    expand.textContent=data.expanded?"Reduzir":"Ampliar";
    expand.title=data.expanded?"Voltar ao painel lateral":"Ampliar conversa";
  }
  function toggleAssistant(){setAssistantPanel(!data.open,false);}
  function enter(){
    if(state.activeTurn&&!state.conversation?.assistant_mode){showToast("Conclua ou cancele o turno ativo antes de abrir as operações.");return;}
    doc.body.classList.add("ops-mode");doc.querySelector(".ops-navigation").hidden=false;doc.querySelector(".ops-content").hidden=false;doc.querySelector(".ops-assistant-head").hidden=false;
    setAssistantPanel(data.open,data.expanded);
    if(state.conversation&&state.conversation.agent_id!=="copy"){const assistant=state.conversations.find(c=>c.agent_id==="copy"&&!c.archived);if(assistant)openConversation(assistant.id);else{state.conversation=null;renderConversation();updateSelectionControls();void createAssistantSession({focus:false});}}
    refresh();
  }
  function leave(){cancelCopyVoice();setAssistantPanel(true,false);doc.body.classList.remove("ops-mode");doc.querySelector(".ops-navigation").hidden=true;doc.querySelector(".ops-content").hidden=true;doc.querySelector(".ops-assistant-head").hidden=true;}
  function start(){
    for(const [key,label] of nav){const b=button(label,()=>page(key));b.dataset.page=key;el("ops-menu").append(b);}
    el("ops-project").addEventListener("change",e=>{data.project=e.target.value;page("overview");});
    el("ops-refresh").addEventListener("click",refresh);
    el("ops-assistant-toggle").addEventListener("click",toggleAssistant);
    el("ops-close-assistant").addEventListener("click",()=>setAssistantPanel(false,false));
    el("ops-expand-assistant").addEventListener("click",()=>setAssistantPanel(true,!data.expanded));
    el("ops-copy-history").addEventListener("click",()=>page("sessions"));
    doc.addEventListener("keydown",event=>{if(enabled()&&data.expanded&&event.key==="Escape"){setAssistantPanel(true,false);el("ops-expand-assistant").focus();}});
    el("ops-new-assistant").addEventListener("click",()=>createAssistantSession());
    el("ops-legacy").addEventListener("click",leave);
    el("ops-return").addEventListener("click",enter);
    host.setInterval(()=>{if(!doc.hidden)refresh();},15000);
    if(new URLSearchParams(host.location.search).get("view")==="chat")return false;
    // Start in overview without initiating a provider or loading an arbitrary chat.
    enter();return true;
  }
  return {...result,start,refresh,enabled,leave,contextSelection};
};
  if (typeof module !== "undefined" && module.exports) module.exports = create(null, null);
  else window.CockpitOperations = create(window, document);
})();
