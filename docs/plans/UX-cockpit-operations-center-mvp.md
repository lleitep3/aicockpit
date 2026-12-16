# UX — Cockpit Operations Center (MVP)

**Data:** 2026-12-16  
**Intent:** [Cockpit Agent Runtime & Project Workspace Management](INTENT-cockpit-agent-runtime-workspaces.md)  
**Escopo:** experiência de uso, não implementação de produção.

## Registro de aprovação

| Tela | Estado | Decisão |
| --- | --- | --- |
| UX-01 — Dashboard / visão geral do projeto | **Aprovada pelo usuário em 16/12/2026** | Preservar o layout da primeira versão do protótipo: navegação à esquerda, conteúdo operacional central, seletor de projeto e assistente recolhível à direita. |
| UX-02 — Central de controle da tarefa | Proposta para avaliação | Detalhar maturidade, agentes, decisões, sessões, evidências e histórico, com ações de direcionamento. |
| UX-03 — Detalhe de sessão | Proposta para avaliação | Abrir sessão a partir de tarefa e inspecionar contrato, chat, metadados, eventos e artefatos. |

A aprovação é da tela UX-01 e sua experiência visual, não de toda a aplicação, dos dados fictícios, das demais telas ou da implementação do runtime. A versão 2 do protótipo preservou o dashboard: a comparação das capturas da primeira e segunda versões em Chromium (1440 × 1060, página inteira, mesmas condições) resultou em igualdade de pixels.

## UX-01 — Dashboard aprovado

- Entrada padrão do produto: visão geral do projeto, não uma conversa vazia.
- Navegação: Visão geral, Tarefas, Agentes, Workflows, Sessões, Conhecimento e Workspaces.
- Indicadores de tarefas, estados, etapas concluídas, idade, agentes responsáveis, atividade recente, itens que exigem atenção e capacidade dos agentes.
- Uma linha de tarefa abre UX-02; sessões e evidências podem ser acessadas sem solicitar resumo ao assistente.
- Assistente orquestrador na lateral direita, persistente/recolhível, com contexto do projeto. Ele consulta conhecimento, tarefas e workflows; delega execução em vez de implementar diretamente.
- Catálogos iniciais de perfis de agentes e workflows devem vir disponíveis na instalação, conciliados com os assets existentes e com a disponibilidade real de providers.

## UX-02 — Central de controle da tarefa (proposta)

O usuário deve conseguir saber imediatamente: onde a tarefa está, quem atua, por que está nessa etapa, o que falta, o que ocorreu e qual ação pode destravá-la.

### Hierarquia de informação

1. Cabeçalho: breadcrumb/retorno, ID, título, projeto, repos, status, prioridade e workflow/versionamento.
2. Indicadores: etapas aprovadas/total, agentes efetivamente ativos, idade da tarefa e tempo acumulado de execução (distinto do lead time), quantidade de sessões.
3. Workflow visual: etapas aprovadas, etapa atual, gates abertos, dependências e etapas aguardando. Não contar uma etapa em execução como concluída.
4. Abas: Visão geral, Workflow, Sessões, Evidências e Histórico.
5. Na visão geral, priorizar os agentes em execução e os itens que exigem atenção: missão, sessão, provider/modelo, runtime, duração, último evento e próxima decisão. Diferenciar agente ativo, aguardando e não iniciado.
6. Objetivo, entregável, critérios de aceite e workspace; permitir expandir contexto.
7. Sessões recentes e atividade cronológica; cada sessão ou evento vinculado abre seu detalhe.
8. Assistente lateral assume o contexto da tarefa sem perder a conversa principal.

### Ações de supervisão

- **Acelerar:** avaliar prioridade, paralelização de atividades independentes e replanejamento; apresentar efeitos sobre capacidade, custo, conflitos, dependências e demais tarefas.
- **Pausar/redirecionar:** preservar trabalho, checkpoint e evidências, respeitar efeitos externos em andamento.
- **Consultar assistente:** abrir o chat com contexto da tarefa, permitindo perguntas e direcionamentos adicionais.
- As ações passam pelo orquestrador e por contratos/autorização do core. Não pular gates, não iniciar duplicatas, não mudar estado apenas por texto do modelo. No protótipo, as ações preenchem um pedido editável no chat e simulam uma análise, sem execução real.

### Abas e estado

| Aba | Conteúdo |
| --- | --- |
| Visão geral | Agentes, bloqueios, decisão seguinte, objetivo, sessões recentes e atividade. |
| Workflow | Etapa, responsável, entregável, critério e situação da transição. |
| Sessões | Missão, executor, estado, duração e acesso ao detalhe. |
| Evidências | Testes, commits, PRs, deploys, resultados e gates associados. |
| Histórico | Eventos e decisões ordenados, filtros de sessões, validação e decisões. |

## UX-03 — Detalhe de sessão (proposta)

- Contrato da delegação: objetivo, entregável, critérios, contexto, tarefa e workflow.
- Chat da sessão: instrução do orquestrador, respostas do executor e eventos de ferramentas, em leitura no fluxo padrão.
- Metadados: provider/modelo, esforço quando disponível, runtime/imagem, identificador da sessão nativa, workspace, tempos, uso/custo reportado, política de aprovação e exit code.
- Eventos e artefatos: logs sanitizados, mudanças, testes e resultados verificáveis.
- Retorno à tarefa e direcionamentos pelo assistente orquestrador; não confundir chat de supervisão com chat de execução.

## Validação e limitações

Protótipo v2 HTML, com dados fictícios, avaliado no Chromium: dashboard preservado, abertura de tarefa e sessão, metadados, aba de workflow, filtro de histórico e fluxo simulado de aceleração. Nenhuma alteração de código do Cockpit, agente real, credencial, tarefa real ou deploy foi realizada. A comparação visual com a versão mais recente de halppme/agents continua pendente de acesso ao checkout/repositório. As telas UX-02 e UX-03 aguardam avaliação do usuário.

## Critérios de aceite de UX para a implementação

- A navegação entre dashboard, tarefa e sessão mantém contexto do projeto e IDs.
- O estado exibido é derivado da fonte durável do runtime e se atualiza por eventos, sem depender de perguntas ao assistente.
- O usuário distingue trabalho em execução de agentes apenas planejados; vê bloqueios e próximos passos.
- Maturidade é derivada dos gates efetivamente satisfeitos; duração e idade são rotuladas separadamente.
- Ações de supervisão exibem efeito esperado e respeitam políticas, dependências e evidências.
- Detalhes de sessões permanecem disponíveis após falhas e retomadas.
- Informações indisponíveis são sinalizadas, não inventadas.
