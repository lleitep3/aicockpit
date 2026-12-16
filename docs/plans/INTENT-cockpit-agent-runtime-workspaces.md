# INTENT — Cockpit Agent Runtime & Project Workspace Management

**Data:** 2026-12-16  
**Status:** Intent de produto consolidado; decisões técnicas propostas, sujeitas a Inception e validação.  
**Projeto:** AICockpit (`lleitep3/aicockpit`)  
**Escopo:** Core nativo do Cockpit, execução local de agentes, gerenciamento de projetos/workspaces e AI-DLC.  
**Origem:** Discussões de 16/12/2026 sobre organização de `~/projects`, isolamento de agentes em Docker, continuidade de tarefas e convergência entre Cockpit, Agents e AI-DLC.

## 1. Intent

Transformar o Cockpit em um control plane local de desenvolvimento agêntico, capaz de receber uma intenção em linguagem natural, identificar o projeto, registrar uma tarefa, escolher o workflow, preparar o ambiente, delegar a execução a um agente isolado e manter o estado do trabalho atualizado e recuperável entre sessões.

O usuário deve poder atuar como direcionador, arquiteto e avaliador, sem precisar editar checkouts principais, abrir terminais, provisionar manualmente worktrees, acompanhar processos ou reconstruir o contexto de cada execução.

Consolidar o melhor das iniciativas existentes em um módulo nativo, conciso e confiável do Cockpit. Não construir um segundo orquestrador concorrente ou importar integralmente um framework externo sem justificar seu valor.

> Os agentes são substituíveis. As sessões são recuperáveis. Os containers são descartáveis. O conhecimento e o estado do trabalho pertencem ao Cockpit.

**Prioridade absoluta:** a continuidade e a atualização verificável do estado das tarefas são mais importantes que a quantidade de agentes, a sofisticação do roteamento ou o simples disparo do Codex.

## 2. Problema e oportunidade

- A pasta de projetos mistura repositórios, projetos com múltiplos repos, experimentos, clones e diretórios aparentemente temporários. Não há como determinar, apenas pelo nome, o que pode ser removido.
- A criação de worktrees por agentes pode deixar ambientes órfãos, consumir disco/inodes e dificultar a retomada, a revisão e a limpeza.
- Uma sessão de LLM não é uma fonte confiável do estado de uma entrega. Sessões podem ser encerradas, interrompidas, substituídas ou perder contexto.
- Agentes com acesso amplo à home, credenciais e outros projetos ampliam a superfície de risco.
- Há capacidades existentes no Cockpit, propostas anteriores de delegação multiagente e referências no projeto Agents que devem convergir, em vez de evoluírem como implementações redundantes.
- O usuário precisa acompanhar progresso real, estados de maturação, bloqueios, evidências e lead time sem depender de relatórios narrativos ou percentuais inventados.

## 3. Resultado esperado para o usuário

Exemplo hipotético: no chat, o usuário pede "Corrija a autenticação do Partilhar, valide os testes e publique em DEV".

1. Cockpit identifica o projeto e a intenção; registra ou vincula a uma tarefa existente sem duplicá-la.
2. Seleciona um workflow versionado, registra objetivo, escopo, critérios de aceite e política de autorização.
3. Provisiona um workspace por tarefa, com os repositórios necessários, e monta contexto e credenciais estritamente autorizados.
4. Inicia Codex em Docker; transmite eventos, progresso e pedidos de aprovação ao chat.
5. Persiste o estado à medida que a execução evolui, inclusive em caso de falha ou interrupção.
6. Em outro chat/sessão, o usuário pergunta como está a correção. Cockpit responde com estado persistido, evidências e bloqueios, não com a memória do último agente.
7. Retoma, revisa e valida a tarefa; só integra/publica conforme política e critérios comprovados.
8. Preserva os resultados e libera o ambiente quando houver condições seguras.

Chat, CLI e eventual MCP/API autenticada devem operar sobre a mesma fonte de verdade. Conversas informativas não precisam criar tarefas; pedidos de execução devem criar ou vincular uma tarefa e respeitar as políticas aplicáveis.

## 4. Princípios e decisões de produto

- Projeto não é sinônimo de repositório. Um projeto agrega repos, conhecimento, instruções, workflows, permissões e tarefas.
- O Cockpit controla os projetos, mas não precisa ser o proprietário físico de seus arquivos. Instalação e dados do runtime são separados dos projetos do usuário.
- Checkouts de referência são protegidos contra edições diretas de agentes; tarefas usam workspaces próprios.
- A tarefa é a unidade durável do trabalho. Chat, sessão de provider, run e container não definem sua identidade.
- Agentes propõem ações e resultados; o core aplica transições, autorização e critérios de aceite. Texto livre do modelo não é autorização nem prova de conclusão.
- Reutilizar antes de criar: aproveitar modelos, stores, adapters, Vault, Packages, conhecimento, eventos, tracking e aprovações existentes. Evitar cadastros paralelos, motores concorrentes e duplicação de estado.
- Segurança, recuperação e observabilidade fazem parte do MVP, não são extensões opcionais.
- Começar com um agente confiável (Codex), execução local e um fluxo completo. Expandir depois por evidência de necessidade.
- Nenhuma migração destrutiva ou limpeza automática indiscriminada; proteger trabalho local, metadados, evidências e capacidade de rollback.

## 5. Organização física dos projetos

### Layout de referência

```text
~/projects/                       # raiz configurável; fora da instalação
  partilhar-aba/
    project.yaml                  # manifesto proposto, se necessário
    repositories/                 # checkouts de referência
      partilhar-aba-api/
      partilhar-aba-web/
      partilhar-aba-infra/
      partilhar-aba-docs/
    worktrees/
      TASK-0126-pwa/
        web/
        api/
      TASK-0142-dns/
        infra/
    knowledge/                    # apenas se compatível com o KB existente
    docs/                         # opcional, documentação transversal
    artifacts/                    # evidências, relatórios e resultados
  cockpit/
  agents/
  outros-projetos/
```

Nomes e repos acima são ilustrativos. Inventariar o ambiente antes de definir nomes reais e migrar. Agrupar worktrees por tarefa para permitir mudanças coordenadas em vários repositórios. Uma tarefa possui um workspace lógico que pode conter vários checkouts; não pressupor que um único caminho Git representa todo o projeto.

| Área | Contrato |
| --- | --- |
| `repositories/` | Permanente; checkout de referência, sincronizado/controlado pelo Cockpit. |
| `worktrees/` | Temporária; alterações, testes e revisão por tarefa. |
| `knowledge/` | Conhecimento persistente, integrado ao gerenciador de KB atual, sem duplicação. |
| `docs/` | Opcional; documentação transversal que não pertença a um repo. |
| `artifacts/` | Evidências com retenção e controle de acesso configuráveis. |
| `project.yaml` | Possível manifesto declarativo; não criar fonte de verdade concorrente ao cadastro atual. |

A instalação do Cockpit deve continuar separada inclusive do projeto de desenvolvimento do próprio Cockpit. Avaliar compatibilidade com a estrutura atual e convenções XDG: binário em `~/.local/bin`, configurações em `~/.config/cockpit`, dados em `~/.local/share/cockpit`, estado em `~/.local/state/cockpit`, cache em `~/.cache/cockpit`. Não migrar automaticamente dados existentes de `~/.cockpit` sem plano de compatibilidade e rollback. A desinstalação do Cockpit nunca deve apagar projetos gerenciados sem operação explícita e distinta.

### Ciclo de vida do workspace

Discovery → provisionamento → execução → validação/revisão → integração → preservação de evidências → limpeza.

Inventariar os diretórios atuais, remotes, branches, Git common dirs, worktrees registrados, commits não publicados, alterações locais, arquivos ignorados relevantes, processos ativos, dependências e ocupação de disco/inodes. Classificar checkouts permanentes, worktrees, clones independentes e diretórios desconhecidos.

Usar operações Git apropriadas (`git worktree list --porcelain`, `add`, `remove`, `lock`, `move`, `repair`, `prune`) conforme o caso, não remoção cega por `rm -rf`. A migração deve ter dry-run, mapa origem/destino, validações, preservação e rollback; respeitar repositórios que não podem ser movidos por dependências externas.

| Situação | Política proposta |
| --- | --- |
| Tarefa ou processo ativo; lease válido | Preservar. |
| PR em revisão, tarefa bloqueada ou pausada | Preservar. |
| Alterações locais, commits não integrados/publicados ou artefatos não preservados | Bloquear remoção. |
| Tarefa concluída, integração comprovada, evidências preservadas e workspace seguro | Elegível para limpeza. |
| Inatividade por 7 dias | Sinalizar; não apagar por idade. Prazo configurável. |
| Sem vínculo com tarefa; diretório desconhecido | Quarentena lógica/investigação. |
| Protegido manualmente | Nunca limpar automaticamente. |

No MVP, inventário e limpeza em dry-run; habilitar coleta automática apenas após validar as salvaguardas. Avaliar squash/rebase, mudanças de branch e PRs fechados sem merge; não inferir integração apenas por ausência de diff.

## 6. Arquitetura lógica proposta

```mermaid
flowchart TD
  U[Usuário] --> C[Chat / CLI / MCP autenticado]
  C --> A[Personal Agent / Assistente]
  A --> T[Task e Workflow Engine]
  T <--> S[(Estado durável e eventos)]
  T --> P[Project Manager / Knowledge]
  T --> W[Workspace Manager]
  T --> R[Agent Runtime / Dispatcher]
  W --> F[Projetos em raiz configurável]
  R --> V[Vault / políticas / autorizações]
  R --> D[Docker runner Codex]
  D --> E[Eventos e evidências]
  E --> T
  S --> O[Dashboard / observabilidade]
```

Os nomes representam responsabilidades lógicas, não serviços separados. Proposta inicial: monólito modular em Go, com fila persistente e store transacional local, reaproveitando o serviço atual. SQLite é candidato, não imposição: avaliar stores, concorrência, migrações e compatibilidade existentes primeiro. Não introduzir Kubernetes, Redis, brokers distribuídos ou microserviços no MVP sem necessidade demonstrada.

| Responsabilidade | Contrato |
| --- | --- |
| Personal Agent | Interpreta intenção, usa ferramentas tipadas, delega/consulta e informa resultados. |
| Project Manager | Fonte de identidade, repos, contexto, políticas e layout. |
| Task & Workflow Engine | Objetivos, etapas, gates, critérios, transições e dependências. |
| State Manager | Persistência transacional, eventos, checkpoints, concorrência e recuperação. |
| Workspace Manager | Provisionar, proteger, inventariar, recuperar e liberar ambientes. |
| Agent Runtime | Despacho, lifecycle Docker, limites, cancelamento, heartbeat, reconciliação. |
| Provider adapter | Comunicação e normalização de eventos; primeiro Codex App Server. |
| Vault/Policies | Autorização por projeto/tarefa/run e credenciais com menor privilégio. |
| Observabilidade | Linha do tempo, auditoria, evidências, métricas e visibilidade operacional. |

### Reutilização e convergência

| Origem | Aproveitamento pretendido | Situação |
| --- | --- | --- |
| Cockpit Personal Agent | Chat, histórico, seleção/routing, sessões e eventos | Estruturas/código identificados. |
| Codex adapter | App Server, thread/start, thread/resume, eventos e aprovações | Implementação identificada. |
| Runner atual | Contratos de processo, streams, cancelamento e testes | Existe executor local; avaliar unificação com runtime do Personal Agent. |
| Project, KB, Packages, Vault | Cadastro, contexto, instruções e credenciais | Componentes existentes; validar integração. |
| FLOW-002 | Ferramentas tipadas, autorização auditável e idempotência | Primeira fatia documentada/identificada. |
| Proposta Multi-Bot | Assistente principal, delegação, atividade, especialistas e rotinas | Proposta; não presumir implementação completa. |
| Agents (halppme/agents, referido nas discussões como projeto do Alchemy) | Supervisor, dispatcher, isolamento Docker, agentes, estado, revisão e retomada | Referência a estudar diretamente no checkout; acesso remoto indisponível nesta análise. |
| AI-DLC | Workflows, gates, evidências, aprendizado, métricas | Reutilizar definições canônicas e validar o que existe. |

O trabalho de Inception deve produzir uma matriz capacidade × componente × arquivo/commit × testes × lacunas × decisão (reutilizar, adaptar, substituir ou adiar). Conferir licença antes de copiar qualquer código de Agents. Nenhuma implementação de referência deve ser considerada validada apenas por documentação ou conversa anterior.

## 7. Estado durável: núcleo da iniciativa

### Entidades e relações

- Project: identidade, contexto e políticas.
- Task: objetivo, requisitos, critérios de aceite, responsáveis, estado e workflow associado.
- WorkflowDefinition / WorkflowInstance: versão imutável das regras escolhidas, etapas, gates e estado de cada execução.
- Workspace: diretórios, repos/branches/SHAs, estratégia de isolamento, proteção e ocupação.
- Session: identidade de conversa/provider, histórico e referência nativa quando disponível.
- Run: tentativa de execução com IDs, executor, provider/modelo, versão da imagem, timestamps, estado, lease, erro e uso.
- Event: evento persistido, ordenado e associado a task/run; deduplicação.
- Evidence: referência ao artefato e resultado verificável (commit, testes, PR, CI, deploy), com origem e integridade.
- Approval: ação específica, payload, escopo, identidade, decisão, expiração, uso único e auditoria.

Uma tarefa pode atravessar várias sessões, runs, agentes e repos. Uma sessão pode receber instruções adicionais, mas nunca deve substituir o estado da tarefa. Conversas existentes e seus IDs permanecem compatíveis.

### Três máquinas de estado independentes

| Máquina | Caminho ilustrativo | Exceções |
| --- | --- | --- |
| Task | backlog → ready → in_progress → review → validation → monitoring (quando aplicável) → done | blocked, paused, cancelled; retorno a diagnóstico/implementação se gate falhar ou houver recorrência. |
| Workflow | inception → construction → operations (etapas internas definidas pelo workflow) | etapas opcionais/condicionais, gates, reabertura e revisão explícita. |
| Run | queued → provisioning → running → succeeded | failed, interrupted, cancelled, awaiting_approval; timeout e retry controlados. |

Estados e transições acima são exemplos para reconciliar com o schema atual do Cockpit e os workflows AI-DLC. Run bem-sucedido não significa tarefa concluída. Falha de teste ou revisão deve impedir o avanço do gate correspondente.

### Atualização durante a sessão

Persistir eventos assim que observados, não apenas ao receber o resumo final do agente. Exemplos: task.created, workflow.stage_started, workspace.provisioned, run.started, heartbeat, approval.requested/decided, evidence.recorded, validation.failed/completed, workflow.transitioned, run.interrupted e task.completed.

```yaml
task_id: TASK-001
run_id: RUN-004
event_id: EVT-00042
event: validation.completed
workflow_stage: construction
evidence:
  tests_passed: 42
  tests_failed: 0
  commit: abc1234
next_action: request_review
```

Exemplo ilustrativo, não schema definitivo. Distinguir relato do agente de evidência confirmada por comandos, ferramentas e integrações autorizadas. O core valida transições e registra o motivo, ator e vínculo com a evidência. Não permitir que uma ferramenta de atualização de status ignore gates.

Persistir o snapshot materializado e eventos relevantes atomicamente, com IDs de idempotência, ordenação por tarefa, controle de versão/concorrência e checkpoints. Usar leases/heartbeats e reconciliar runs e containers após reiniciar. Evitar estado eterno "running"; distinguir interrompido de falha terminal. O despacho de trabalho e operações externas devem tolerar repetição sem duplicar commits, PRs, deploys ou mensagens; se o resultado externo for incerto, reconciliar antes de tentar novamente.

A retomada usa workspace preservado, workflow, critérios, resultados, último checkpoint, erros, próximos passos e histórico autorizado. Retomar a thread nativa quando possível; caso contrário, criar sessão nova com contexto canônico. Persistência do provider não pode ser condição para recuperar a tarefa.

O progresso é calculado a partir de etapas/gates satisfeitos (ex.: 3 de 5), não de estimativas do modelo. Explicitar denominator, etapas opcionais, reaberturas e versão do workflow; não confundir progresso, tempo decorrido e esforço restante.

### Monitoramento pós-entrega e validação do resultado

Decisão de produto de 16/12/2026: o workflow de correção de bug inclui uma etapa formal de Operations após o deploy/smoke test e antes do encerramento. Entrega técnica e resolução efetiva são marcos distintos.

Na Inception/diagnóstico, registrar contrato de observação: assinatura do bug, métricas/eventos, fonte, ambiente, versão, baseline comparável, janela, volume mínimo, limiares de sucesso/regressão e responsável. Se a instrumentação não existir, tratar como parte do trabalho ou impedimento explícito. New Relic é candidato a fonte para o Partilhar ABA.

Durante a janela, coletar dados de forma determinística e persistir observações, timestamps, versão, volume, fonte, próxima coleta e decisão do gate. Não exigir sessão de IA ou container permanentemente ativo; o runtime aciona o orquestrador/agente em caso de evento relevante, falha de coleta, recorrência ou decisão pendente. A coleta deve sobreviver a reinícios e não duplicar alertas/execuções.

- Critérios atendidos com evidência suficiente: autorizar encerramento e curadoria do aprendizado.
- Recorrência ou regressão: registrar evidência, notificar e retornar ao diagnóstico/correção, preservando a mesma tarefa e histórico. Rollback segue autorização e política do ambiente.
- Dados insuficientes, ausência de tráfego ou telemetria indisponível: manter gate pendente/impedimento; não inferir sucesso. Reavaliar janela e instrumentação.

A janela e os limiares são definidos por tarefa/ambiente e não possuem duração universal. O dashboard mostra Em monitoramento, evolução antes/depois, período, cobertura e conclusão do gate; separa tempo de observação de tempo efetivo de agente. O MVP deve demonstrar o contrato com pelo menos um fluxo de observação verificável, sem presumir uma integração real antes da validação. Detalhes de UX em [UX Cockpit Operations Center](UX-cockpit-operations-center-mvp.md).

## 8. Agent Runtime em Docker

Preparar imagem versionada e reproduzível com Codex CLI, Git, ferramentas necessárias, runtime do projeto e integração mínima com o Cockpit. Evitar instalar o CLI a cada run. Começar com imagem conhecida e um executor por run/tarefa; reutilização de containers só se justificar benefícios sem comprometer isolamento. Validar a versão do Codex, protocolo e método de autenticação compatível com o ambiente e os termos do provider; não presumir que autenticação da máquina host funcione dentro do container.

| Montagem / acesso | Política |
| --- | --- |
| /workspace | Apenas checkout(s) da tarefa; leitura/escrita autorizada. |
| /context | Instruções, skills e recorte do conhecimento; somente leitura. |
| /session | Estado nativo necessário para retomada, segregado por sessão/provider. |
| /artifacts | Resultados da execução; retenção, integridade e acesso controlados. |
| Credenciais | Apenas as necessárias ao run, com prazo/escopo e revogação quando suportados. |

A camada host controla Docker; o agente nunca recebe o socket Docker, modo privileged, a home inteira, credenciais globais ou ambiente completo do processo pai. Executar como não root, com capabilities mínimas, no-new-privileges, filesystem restrito, rede controlada, limites de CPU/memória/processos/disco/duração e isolamento do escopo de outros projetos. Avaliar rootless e sandbox adicional conforme o threat model. Docker e worktree não são, isoladamente, garantias completas de segurança.

Worktrees compartilham metadados Git e podem conter referências a caminhos do host. Validar layout de mounts e resolução de gitdir/common dir. Preferir operações Git privilegiadas mediadas pelo Cockpit; usar clones independentes em tarefas que requeiram autonomia Git ou isolamento forte. Não montar metadados Git compartilhados com escrita ampla apenas para fazer o agente funcionar.

Garantir autenticação Codex por mecanismo autorizado, sem copiar todo o perfil ou expor tokens em logs/artefatos. Separar AWS DEV/PROD e credenciais por projeto. Ações de produção, merge e outras operações sensíveis obedecem políticas e autorização específica; aprovação não é uma string emitida pelo modelo. Validar paths, symlinks, mounts, tool calls e contexto não confiável antes de executar. Falhar fechado em caso de autorização ausente.

## 9. Experiência e observabilidade

O chat deve permitir criar, iniciar, consultar, pausar, cancelar, retomar e direcionar tarefas através de contratos tipados e autorizados. Fornecer tarefas relacionadas, estado de execução e decisões pendentes. Um evento de aprovação deve mostrar ação exata, projeto/ambiente e efeito esperado. A UI reconecta ao stream sem perder o histórico persistido; chat externo via MCP/API exige autenticação, escopo e auditoria.

Dashboard por projeto e tarefa:

- Estados de maturação e progresso de etapas/gates; bloqueios e ação seguinte.
- Idade da tarefa, tempo na etapa, lead time (entrada → conclusão) e cycle time (início → conclusão), tempo em fila, tempo de execução e espera por aprovação.
- Sessões/runs, retomadas, falhas, retries, provider/modelo, tokens e custo quando reportados; desconhecido não equivale a zero.
- Evidências: testes, commits, PRs, CI e deploys; links para detalhes e trilha de auditoria.
- Workspaces ativos, em revisão, protegidos, removíveis e possíveis órfãos; disco/inodes ocupados e recuperáveis.

Mostrar visão sintética com barras e estados comparáveis ao longo do tempo, permitindo aprofundar em cada tarefa. Não inventar percentuais, estimativas ou dados ausentes. Preservar logs com sanitização de dados sensíveis e política de retenção.

## 10. MVP e ordem proposta de entrega

| Fase | Entrega verificável |
| --- | --- |
| 0 — Inception | Inventário de código Cockpit e Agents, checkout local, licença, versões/SHAs, mapas AI-DLC, contratos já existentes, testes, threat model e decisões registradas. |
| 1 — Task & State Engine | Um workflow versionado e tarefas duráveis, eventos/gates/checkpoints, fila, concorrência e reconciliação. |
| 2 — Project & Workspace Manager | Layout configurável, inventário, provisionamento multi-repo, proteção e dry-run de limpeza/migração. |
| 3 — Docker Agent Runtime | Codex adapter reutilizado em runner isolado, autenticação, streaming, cancelamento, evidências e recuperação. |
| 4 — Chat e dashboard | Criar/vincular, delegar, consultar e retomar uma tarefa por linguagem natural, com autorização e status verificável. |
| 5 — Experimento e endurecimento | Fluxo real ponta a ponta em ambiente controlado, falhas injetadas, segurança, métricas, migração piloto e relatório de aprendizados. |

Desenvolver em fatias verticais; integrar estado, workspace, runtime e chat cedo por meio de um caso simples em vez de construir subsistemas isolados por meses. Primeiro validar com um repo e um agente; depois demonstrar tarefa multi-repo e retomada em nova sessão. O Partilhar ABA é candidato a piloto em DEV, preferencialmente com tarefa pequena e sem dados reais ou mudanças de produção; escopo específico será escolhido na Inception.

### Critérios de aceite do MVP

- [ ] Solicitação pelo chat cria ou vincula tarefa durável, com objetivo, critérios e workflow versionado.
- [ ] O projeto correto é resolvido e o workspace é criado fora do checkout principal.
- [ ] Um Codex CLI roda autenticado dentro de Docker com imagem registrada e permissões mínimas.
- [ ] Eventos e etapas são persistidos durante a execução; UI/CLI conseguem consultar o mesmo estado.
- [ ] Falha de testes mantém gate pendente e tarefa não é marcada concluída.
- [ ] Interrupção deliberada do container no meio do trabalho preserva alterações, diagnóstico e checkpoint.
- [ ] Reinício do Cockpit reconcilia runs e containers; tarefa não fica indefinidamente "running".
- [ ] Nova sessão retoma a tarefa mesmo sem thread nativa, sem duplicar efeitos externos.
- [ ] Disparo simultâneo/duplicado é bloqueado ou reconciliado; aprovação expirada/repetida não produz efeito duplicado.
- [ ] Agente não consegue ler/escrever outros projetos, acessar socket Docker ou usar credenciais não autorizadas; testes negativos comprovam as fronteiras.
- [ ] Integração/publicação respeitam os gates, autorização e evidências reais; tarefa finaliza apenas após satisfazer seus critérios.
- [ ] Correção de bug permanece em monitoramento após a entrega; observações persistidas e critérios de cobertura/sucesso determinam encerramento ou retorno à correção. Dados insuficientes ou falha de coleta não geram sucesso falso; retomada não duplica alertas.
- [ ] Limpeza preserva alterações locais, commits não integrados, arquivos importantes e evidências; dry-run mostra o que faria e por quê.
- [ ] Uma tarefa multi-repo pode ser acompanhada como uma unidade e seus workspaces são inventariáveis.
- [ ] Relatório do piloto demonstra progresso, lead time, sessões, falhas, retomadas, evidências e custo/uso quando disponível.

Teste prioritário: iniciar tarefa real, interromper o container, reiniciar Cockpit, retomar com nova sessão, validar e concluir sem perda de trabalho nem efeitos duplicados. Executar também testes de autorização, persistência, falhas de rede, falta de espaço e inconsistências entre estado interno e Git/Docker.

## 11. Fora do MVP

Sociedade de bots especializados, agendamento sofisticado de rotinas, escolha automática avançada de modelos por benchmark, clusters/distribuição entre hosts, execução remota geral, marketplace de agentes, múltiplos provedores containerizados, otimização automática de workflows e limpeza autônoma em massa. Não impedem desenho de interfaces extensíveis, mas não devem desviar o primeiro experimento.

## 12. Pendências e decisões a validar na Inception

1. Identificar branch e commit atuais do checkout local de Agents, sua licença, Dockerfiles, supervisor, despacho, estado, testes e evidências de funcionamento; confirmar se é o mesmo projeto referido pelo usuário.
2. Mapear coexistência de `internal/agents` e `internal/personalagent`, modelos de projeto e stores já existentes; determinar como unificar contratos sem duplicá-los.
3. Escolher fonte de verdade do cadastro, estado transacional e workflows; decidir manifesto versus configuração persistida, migrações e compatibilidade.
4. Validar comunicação com Codex App Server em Docker, autenticação/sessão e integração de aprovação sem segredos globais.
5. Definir estratégia Git para mounts e worktrees, mediação de operações, clones isolados e critérios de integração/limpeza.
6. Validar threat model, permissões por projeto, política de rede, recursos, proteção contra prompt injection, caminhos e ações externas.
7. Registrar backlog, dependências, ADRs das escolhas relevantes e plano de testes/evals; alinhar com AI-DLC canônico e issue de operações existente.
8. Inventariar `~/projects` do lleitepc sem mutação; classificar diretórios antigos e preparar migração reversível. Nenhuma pasta será apagada por inferência.
9. Escolher tarefa piloto, limites de autonomia, gates humanos e baseline de métricas.

## 13. Referências e limites da evidência

Referências internas consultadas na discussão:

- [FLOW-001 — Conversar com agente CLI local](FLOW-001-UC-001-cockpit-personal-agent.md).
- [FLOW-002 — Assistente operacional](FLOW-002-UC-002-assistente-operacional-cockpit.md).
- [Proposta Multi-Bot Engine (27/10/2026)](proposta-cockpit-multi-bots-architecture.md).
- [Personal Agent: tipos de projeto, conversa, turno e eventos](../../internal/personalagent/types.go).
- [Personal Agent: adapter Codex App Server](../../internal/personalagent/codex.go).
- [Runner local e contrato de processo](../../internal/agents/runner.go).
- [Gerenciamento de projetos](../architecture/07-project-management.md).
- [Issue #298 — AI-DLC Operations, aprovação auditável e execução remota de deploy](https://github.com/lleitep3/aicockpit/issues/298).
- [Agents](https://github.com/halppme/agents) — referência indicada pelo usuário; conector retornou 404 na tentativa de inspeção, requer acesso ao checkout local.
- [Git worktree](https://git-scm.com/docs/git-worktree), [XDG Base Directory](https://specifications.freedesktop.org/basedir-spec/latest/), [Docker Engine security](https://docs.docker.com/engine/security/), [Codex App Server](https://developers.openai.com/codex/app-server/) — referências técnicas para aprofundamento.

As estruturas e trechos de código do Cockpit foram inspecionados pelo conector GitHub na discussão de 16/12/2026; isso não prova execução ponta a ponta. O checkout do lleitepc, Docker, credenciais, a implementação atual de Agents e os workflows completos não foram validados nessa discussão. Layout, SQLite, desenho modular, estados e ordem de entrega são propostas a validar, não funcionalidades declaradas prontas. Nenhum dado foi migrado ou apagado.

## 14. Definition of Done do intent

Este intent é a referência de produto para a próxima Inception. Considera-se atendido como iniciativa de engenharia quando o MVP demonstrar que o usuário pode delegar trabalho pelo Cockpit, acompanhar evolução verificável por tarefa e recuperar o trabalho após falhas sem operar diretamente os repositórios, mantendo isolamento e governança.

A próxima entrega não é implementar todo o documento de uma vez: é uma Inception baseada em evidências, com decisões de reúso, contratos mínimos, riscos, backlog priorizado e um experimento ponta a ponta.
