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
      assistant_audit:(session.assistant_audit||[]).map(e=>({turn_id:e.turn_id,tool:e.tool,status:e.status,duration_ms:e.duration_ms,error:e.error,occurred_at:e.occurred_at,ui_receipt:e.ui_receipt?{verified:e.ui_receipt.verified,reason:e.ui_receipt.reason,target:e.ui_receipt.target}:undefined}))
    };
  }
  function viewMarker(page,project,task,session){
    const marker={view:page,project_id:project||"",task_id:"",session_id:"",status:"",updated_at:""};
    if(page==="task"){
      if(!task)return null;
      Object.assign(marker,{project_id:task.projectID,task_id:task.id,status:task.demand?.status||task.status||"",updated_at:task.updated_at||""});
    }
    if(page==="session"){
      if(!session)return null;
      Object.assign(marker,{project_id:session.project_id||"",session_id:session.id,status:session.turns?.at(-1)?.status||"",updated_at:session.updated_at||""});
    }
    return marker;
  }
  function receiptTarget(marker) {
    // time.Time on the Go side rejects an empty timestamp. Views with no
    // record revision must omit it instead of sending an empty string.
    if (!marker) return {};
    const target={...marker};
    if(!target.updated_at)delete target.updated_at;
    return target;
  }
  function matchesView(marker,target){
    if(!marker||!target)return false;
    for(const key of ["view","project_id","task_id","session_id"]){
      if((marker[key]||"")!==(target[key]||""))return false;
    }
    // Preserve the exact RFC3339 revision (including nanoseconds); never
    // coerce to a JS Date before comparing the stored record revision.
    if(target.status&&marker.status!==target.status)return false;
    if(target.updated_at&&!target.updated_at.startsWith("0001-01-01")&&marker.updated_at!==target.updated_at)return false;
    return true;
  }
  function eligibleView(request,clientID,revision,now,visible,active){
    return Boolean(request&&request.client_id===clientID&&request.navigation_revision===revision&&
      Date.parse(request.expires_at)>now&&visible&&active);
  }
  const conciseTitle=value=>{const s=String(value||"").replace(/\s+/g," ").trim();return s.length>72?s.slice(0,69)+"…":s;};
  function watchedChanges(before,after,scope){
    if(!before)return [];
    const index=items=>new Map(items.map(t=>[JSON.stringify([t.projectID,t.id]),t]));
    const oldTasks=index(before.tasks),newTasks=index(after.tasks);
    const watched=t=>Boolean(t&&((scope.conversationID&&t.demand?.source_conversation_id===scope.conversationID)||
      (scope.task?.id===t.id&&scope.task?.projectID===t.projectID)));
    const changes=[],linked=new Set();
    for(const [key,t] of newTasks){
      if(!watched(t))continue;
      const old=oldTasks.get(key);
      for(const stage of t.demand?.stages||[])for(const id of stage.session_ids||[])linked.add(id);
      const status=t.demand?.status||t.status,previous=old?.demand?.status||old?.status;
      const target={view:"task",project_id:t.projectID,task_id:t.id};
      const title=conciseTitle(t.title||t.id);
      if(!old){changes.push({target,text:title+": registrada · "+statusLabel(status)+"."});continue;}
      if(status!==previous){changes.push({target,text:title+": "+statusLabel(previous)+" → "+statusLabel(status)+"."});continue;}
      const stages=t.demand?.stages||[];
      const oldStages=new Map((old.demand?.stages||[]).map(s=>[s.id,s]));
      const changed=stages.find(s=>oldStages.get(s.id)?.status!==s.status);
      if(changed){changes.push({target,text:title+": "+conciseTitle(changed.name||changed.id)+" · "+statusLabel(changed.status)+"."});continue;}
      if(t.demand?.priority!==old.demand?.priority)changes.push({target,text:title+": prioridade atualizada."});
      else if(t.demand?.workflow_id!==old.demand?.workflow_id||t.demand?.workflow_version!==old.demand?.workflow_version)changes.push({target,text:title+": workflow atualizado."});
    }
    const oldSessions=new Map(before.sessions.map(s=>[s.id,s]));
    for(const session of after.sessions){
      if(!linked.has(session.id))continue;
      const previous=oldSessions.get(session.id);
      if(previous&&previous.latest_turn_status===session.latest_turn_status)continue;
      if(!session.latest_turn_status)continue;
      changes.push({target:{view:"session",project_id:session.project_id||"",session_id:session.id},text:conciseTitle(session.title||session.id)+": sessão "+statusLabel(session.latest_turn_status).toLowerCase()+"."});
    }
    return changes;
  }
  function copyContextStatus(usage){
    if(!usage||!Number.isSafeInteger(usage.tokens)||!Number.isSafeInteger(usage.window)||usage.tokens<=0||usage.window<=0)return null;
    const percent=Math.round(100*usage.tokens/usage.window);
    const label="Contexto ~"+percent+"% ("+usage.tokens.toLocaleString("pt-BR")+"/"+usage.window.toLocaleString("pt-BR")+")"+(percent>=90?" · considere compactar":percent>=75?" · atenção":"");
    return {percent,label};
  }
  const result={statusKey,statusLabel,overview,copySessions,showCopyAction,copyTurnNotice,selectionForCopy,diagnosticExport,viewMarker,receiptTarget,matchesView,eligibleView,watchedChanges,copyContextStatus};
  if(!doc)return result;
  const el=id=>doc.getElementById(id);
  const make=(tag,content,cls)=>{const node=doc.createElement(tag);if(content!==undefined)node.textContent=String(content);if(cls)node.className=cls;return node;};
  const append=(parent,...children)=>{parent.append(...children);return parent;};
  const button=(label,action)=>{const b=make("button",label);b.type="button";b.addEventListener("click",action);return b;};
  const panel=(title,...children)=>append(make("section",undefined,"ops-panel"),make("h2",title),...children);
  const empty=message=>make("p",message,"ops-empty");
  const formatDate=value=>{const time=Date.parse(value);return Number.isFinite(time)&&time>0?new Date(time).toLocaleString("pt-BR"):"Não informado";};
  const nav=[["overview","Visão geral"],["tasks","Tarefas"],["agents","Agentes"],["workflows","Workflows"],["sessions","Sessões"],["knowledge","Conhecimento"],["workspaces","Workspaces"]];
  const clientID=host.crypto.randomUUID();
  const handledViews=new Set();
  const data={projects:[],conversations:[],providers:[],profile:null,project:"",page:"overview",task:null,session:null,sessionID:"",sessionRequest:0,ready:false,loading:false,open:true,expanded:false,revision:0,refreshPromise:null,snapshot:null,notice:null};
  function current(){return overview(data.projects,data.conversations,data.project);}
  function contextSelection(){return {...selectionForCopy(data.project,data.page==="task"?data.task:null),ui_client_id:clientID,navigation_revision:data.revision};}
  function page(name,automatic=false){if(!automatic)data.revision++;if(data.expanded)setAssistantPanel(true,false);data.page=name;data.task=null;data.session=null;data.sessionID="";data.sessionRequest++;render();}
  function labelStatus(value){return make("span",statusLabel(value),"ops-pill ops-"+statusKey(value));}
  function table(headers,rows){
    const table=make("table");const head=make("thead");append(head,append(make("tr"),...headers.map(h=>make("th",h))));
    const body=make("tbody");for(const row of rows)append(body,append(make("tr"),...row.map(v=>append(make("td"),typeof v==="object"?v:make("span",v)))));
    return append(make("div",undefined,"ops-table"),append(table,head,body));
  }
  function taskTable(tasks){
    return tasks.length?table(["Tarefa","Status","Responsáveis","Atualização"],tasks.map(t=>[button(t.title||t.id,()=>{data.revision++;data.sessionRequest++;data.sessionID="";data.session=null;data.task={id:t.id,projectID:t.projectID};data.page="task";render();}),labelStatus(["waiting_runtime","paused","cancelled"].includes(t.demand?.status)?t.demand.status:t.status),(t.assignees||[]).join(", ")||"Não atribuída",formatDate(t.updated_at||t.created_at)])):empty("Nenhuma tarefa registrada neste projeto.");
  }
  function sessionTable(sessions){
    return sessions.length?table(["Sessão","Estado do último turno","Atualização"],sessions.map(s=>[button(s.title||s.id,()=>openSession(s.id)),labelStatus(s.latest_turn_status),formatDate(s.updated_at)])):empty("Nenhuma sessão vinculada a este projeto.");
  }
  function heading(title,description){return append(make("div",undefined,"ops-heading"),make("h1",title),make("p",description,"ops-muted"));}
  function facts(entries){const list=make("dl",undefined,"ops-facts");for(const [k,v] of entries)append(list,make("dt",k),make("dd",v??"Não informado"));return list;}
  function render(){
    if(!enabled())return;
    const target=el("ops-view");
    delete target.dataset.renderedView;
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
    const actualTask=v.tasks.find(t=>t.id===data.task?.id&&t.projectID===data.task?.projectID);
    const marker=viewMarker(data.page,data.project,actualTask,data.session);
    if(marker)target.dataset.renderedView=JSON.stringify(marker);
    renderNotice();
  }
  async function openSession(id,automatic=false){
    if(!automatic)data.revision++;
    const request=++data.sessionRequest;data.page="session";data.task=null;data.sessionID=id;data.session=null;render();
    try{
      const session=await api("/conversations/"+encodeURIComponent(id));
      if(request===data.sessionRequest&&data.page==="session"&&data.sessionID===id){data.session=session;render();return true;}
    }catch(error){if(request===data.sessionRequest){el("ops-sync").textContent="Falha ao abrir sessão: "+error.message;}}
    return false;
  }
  function syncProjectSelect(){
    const select=el("ops-project");
    select.replaceChildren(make("option","Todos os projetos"));
    select.options[0].value="";
    for(const project of data.projects){const option=make("option",project.name);option.value=project.id;select.append(option);}
    select.value=data.project;
  }
  function renderNotice(){
    const notice=el("ops-copy-notice");
    if(!notice)return;
    const item=data.notice;
    const visible=item&&item.conversationID===state.conversation?.id&&data.open;
    notice.hidden=!visible;
    el("ops-copy-notice-text").textContent=visible?item.text:"";
  }
  async function loadState(){
    data.loading=true;el("ops-refresh").disabled=true;
    try{
      const [p,s,a,profile]=await Promise.all([api("/projects"),api("/conversations?summary=true"),api("/providers"),api("/assistant/profile")]);
      if(!enabled())return false;
      data.profile=profile;
      data.projects=p.projects||[];data.conversations=s.conversations||[];data.providers=a.providers||[];
      if(data.project&&!data.projects.some(p=>p.id===data.project))data.project="";
      syncProjectSelect();data.ready=true;
      const next=overview(data.projects,data.conversations,"");
      const conversationID=state.conversation?.agent_id==="copy"?state.conversation.id:"";
      const changes=watchedChanges(data.snapshot,next,{conversationID,task:data.page==="task"?data.task:null});
      data.snapshot=next;
      if(conversationID&&changes.length){
        const first=changes[0];
        data.notice={...first,conversationID,text:first.text+(changes.length>1?" +"+(changes.length-1)+" mudança(s).":"")};
      }
      // Keep the selected session details current too, not just its list row.
      if(data.page==="session"&&data.sessionID){
        const id=data.sessionID,request=data.sessionRequest;
        try{
          const session=await api("/conversations/"+encodeURIComponent(id));
          if(request===data.sessionRequest&&data.page==="session"&&data.sessionID===id)data.session=session;
        }catch{if(request===data.sessionRequest&&data.sessionID===id)data.session=null;}
      }
      el("ops-sync").textContent="Estado local consultado às "+new Date().toLocaleTimeString("pt-BR")+" · atualização automática";
      render();
      return true;
    }catch(error){el("ops-sync").textContent="Falha na atualização; dados anteriores podem estar desatualizados: "+error.message;return false;}
    finally{data.loading=false;el("ops-refresh").disabled=false;}
  }
  async function refresh({fresh=false}={}){
    if(!enabled())return false;
    if(data.refreshPromise){
      const previous=data.refreshPromise;
      const ok=await previous;
      if(!fresh)return ok;
      if(data.refreshPromise===previous)data.refreshPromise=null;
      return refresh({fresh:true});
    }
    const pending=loadState();
    data.refreshPromise=pending;
    try{return await pending;}
    finally{if(data.refreshPromise===pending)data.refreshPromise=null;}
  }
  async function navigate(target,automatic=false,guard=()=>true){
    if(!enabled()||!target||!guard())return false;
    const view=target.view;
    if(!["overview","tasks","task","sessions","session","workflows","agents","knowledge","workspaces"].includes(view))return false;
    const project=target.project_id||"";
    if(project&&!data.projects.some(p=>p.id===project))return false;
    if(view==="task"&&!data.projects.some(p=>p.id===project&&(p.tasks||[]).some(t=>t.id===target.task_id)))return false;
    if(view==="session"&&!data.conversations.some(s=>s.id===target.session_id&&(s.project_id||"")===project))return false;
    if(!automatic)data.revision++;
    if(data.expanded)setAssistantPanel(true,false);
    data.project=project;el("ops-project").value=project;
    if(view==="session")return openSession(target.session_id,true);
    if(view==="task"){
      data.sessionRequest++;data.sessionID="";data.session=null;
      data.task={id:target.task_id,projectID:project};data.page="task";render();return true;
    }
    page(view,true);return true;
  }
  async function handleViewRequest(conversationID,turnID,request){
    if(!request||request.client_id!==clientID||typeof request.id!=="string"||handledViews.has(request.id))return;
    // Bound memory and ignore expired/replayed requests before changing UI.
    if(Date.parse(request.expires_at)<=Date.now())return;
    handledViews.add(request.id);
    if(handledViews.size>128)handledViews.delete(handledViews.values().next().value);
    const active=()=>state.conversation?.id===conversationID&&state.activeTurn===turnID&&state.activeTurnConversationID===conversationID;
    const guard=()=>eligibleView(request,clientID,data.revision,Date.now(),enabled()&&!doc.hidden,active());
    let marker=null,reason="view_not_confirmed";
    try{
      if(!guard())reason="user_navigation_or_inactive";
      else if(!(await refresh({fresh:true})))reason="refresh_failed";
      else if(!guard())reason="user_navigation_or_inactive";
      else if(await navigate(request.target,true,guard)){
        // The marker is attached only after the view has rendered canonical
        // data. It includes the displayed record's exact persisted revision.
        const view=el("ops-view");
        if(guard()&&view.getClientRects().length&&view.dataset.renderedView){
          const actual=JSON.parse(view.dataset.renderedView);
          if(matchesView(actual,request.target)){marker=actual;reason="";}
          else reason="state_changed_or_stale";
        }
      }
    }catch{reason="view_not_confirmed";}
    if(Date.parse(request.expires_at)<=Date.now()||!active())return;
    try{
      await api("/assistant/sessions/"+encodeURIComponent(conversationID)+"/turns/"+encodeURIComponent(turnID)+"/ui-receipt",{
        method:"POST",body:JSON.stringify({request_id:request.id,client_id:clientID,rendered:Boolean(marker),target:receiptTarget(marker||request.target),reason,verified:false})
      });
    }catch{/* Timeout or duplicate receipt must not re-run the mutation. */}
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
  function toggleAssistant(){data.revision++;setAssistantPanel(!data.open,false);renderNotice();}
  function enter(){
    if(state.activeTurn&&!state.conversation?.assistant_mode){showToast("Conclua ou cancele o turno ativo antes de abrir as operações.");return;}
    doc.body.classList.add("ops-mode");doc.querySelector(".ops-navigation").hidden=false;doc.querySelector(".ops-content").hidden=false;doc.querySelector(".ops-assistant-head").hidden=false;
    setAssistantPanel(data.open,data.expanded);
    if(state.conversation&&state.conversation.agent_id!=="copy"){void createAssistantSession({focus:false});}
    refresh();
  }
  function leave(){data.revision++;cancelCopyVoice();setAssistantPanel(true,false);doc.body.classList.remove("ops-mode");doc.querySelector(".ops-navigation").hidden=true;doc.querySelector(".ops-content").hidden=true;doc.querySelector(".ops-assistant-head").hidden=true;}
  function start(){
    for(const [key,label] of nav){const b=button(label,()=>page(key));b.dataset.page=key;el("ops-menu").append(b);}
    el("ops-project").addEventListener("change",e=>{data.project=e.target.value;page("overview");});
    el("ops-refresh").addEventListener("click",refresh);
    el("ops-assistant-toggle").addEventListener("click",toggleAssistant);
    el("ops-close-assistant").addEventListener("click",()=>{data.revision++;setAssistantPanel(false,false);renderNotice();});
    el("ops-expand-assistant").addEventListener("click",()=>{data.revision++;setAssistantPanel(true,!data.expanded);renderNotice();});
    el("ops-copy-history").addEventListener("click",()=>page("sessions"));
    el("ops-copy-notice-open").addEventListener("click",()=>{const target=data.notice?.target;if(target){data.notice=null;renderNotice();void navigate(target);}});
    el("ops-copy-notice-dismiss").addEventListener("click",()=>{data.notice=null;renderNotice();});
    doc.addEventListener("keydown",event=>{if(enabled()&&data.expanded&&event.key==="Escape"){data.revision++;setAssistantPanel(true,false);el("ops-expand-assistant").focus();}});
    el("ops-new-assistant").addEventListener("click",()=>createAssistantSession({newSession:true}));
    el("ops-legacy").addEventListener("click",leave);
    el("ops-return").addEventListener("click",enter);
    host.setInterval(()=>{if(!doc.hidden)refresh();},5000);
    doc.addEventListener("visibilitychange",()=>{if(!doc.hidden&&enabled())void refresh({fresh:true});});
    if(new URLSearchParams(host.location.search).get("view")==="chat")return false;
    // Start in overview without initiating a provider or loading an arbitrary chat.
    enter();return true;
  }
  return {...result,start,refresh,enabled,leave,contextSelection,handleViewRequest,renderNotice};
};
  if (typeof module !== "undefined" && module.exports) module.exports = create(null, null);
  else window.CockpitOperations = create(window, document);
})();
