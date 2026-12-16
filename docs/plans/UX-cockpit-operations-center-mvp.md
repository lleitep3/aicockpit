# UX — Cockpit Operations Center (MVP)

**Data:** 2026-12-16  
**Intent:** [Cockpit Agent Runtime & Project Workspace Management](INTENT-cockpit-agent-runtime-workspaces.md)  
**Escopo:** experiência de uso, não implementação de produção.

## Registro de aprovação

| Tela | Estado | Decisão |
| --- | --- | --- |
| UX-01 — Dashboard / visão geral do projeto | **Aprovada pelo usuário em 16/12/2026** | Preservar o layout da primeira versão do protótipo: navegação à esquerda, conteúdo operacional central, seletor de projeto e assistente recolhível à direita. |
| UX-02 — Central de controle da tarefa | **Aprovada visualmente em 16/12/2026** | Detalhar maturidade, agentes, decisões, sessões, evidências e histórico, com ações de direcionamento. |
| UX-03 — Detalhe de sessão | **Aprovada visualmente em 16/12/2026** | Abrir sessão a partir de tarefa e inspecionar contrato, chat, metadados, eventos e artefatos. |

A aprovação visual abrange UX-01, UX-02 e UX-03: dashboard explicitamente aprovado e feedback positivo do usuário sobre as demais telas apresentadas. Não implica aprovação das telas ainda não detalhadas, dos dados fictícios ou da implementação do runtime. O workflow de correção de bugs recebeu uma solicitação adicional: monitoramento pós-entrega. A versão 2 do protótipo preservou o dashboard: a comparação das capturas da primeira e segunda versões em Chromium (1440 × 1060, página inteira, mesmas condições) resultou em igualdade de pixels.

## UX-01 — Dashboard aprovado

- Entrada padrão do produto: visão geral do projeto, não uma conversa vazia.
- Navegação: Visão geral, Tarefas, Agentes, Workflows, Sessões, Conhecimento e Workspaces.
- Indicadores de tarefas, estados, etapas concluídas, idade, agentes responsáveis, atividade recente, itens que exigem atenção e capacidade dos agentes.
- Uma linha de tarefa abre UX-02; sessões e evidências podem ser acessadas sem solicitar resumo ao assistente.
- Assistente orquestrador na lateral direita, persistente/recolhível, com contexto do projeto. Ele consulta conhecimento, tarefas e workflows; delega execução em vez de implementar diretamente.
- Catálogos iniciais de perfis de agentes e workflows devem vir disponíveis na instalação, conciliados com os assets existentes e com a disponibilidade real de providers.

## UX-02 — Central de controle da tarefa (aprovada visualmente)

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

## UX-03 — Detalhe de sessão (aprovada visualmente)

- Contrato da delegação: objetivo, entregável, critérios, contexto, tarefa e workflow.
- Chat da sessão: instrução do orquestrador, respostas do executor e eventos de ferramentas, em leitura no fluxo padrão.
- Metadados: provider/modelo, esforço quando disponível, runtime/imagem, identificador da sessão nativa, workspace, tempos, uso/custo reportado, política de aprovação e exit code.
- Eventos e artefatos: logs sanitizados, mudanças, testes e resultados verificáveis.
- Retorno à tarefa e direcionamentos pelo assistente orquestrador; não confundir chat de supervisão com chat de execução.

## UX-04 — Workflow de correção de bug: monitoramento pós-entrega

**Decisão de produto (16/12/2026):** a entrega de uma correção não encerra a tarefa quando o resultado depende de comportamento observável em uso real. O template de correção de bug inclui Diagnóstico → Correção → Validação → Entrega → Monitoramento pós-entrega → Encerramento e aprendizado.

- No diagnóstico, definir a assinatura do bug (erro, evento, cenário ou métrica), ambiente, população/volume relevante, baseline, fonte de telemetria, versão/release, critério de sucesso, janela de observação e evidência mínima. Quando não existir instrumentação, criar/validar a necessária ou explicitar o impedimento.
- Após o deploy e o smoke test, mostrar o estado **Em monitoramento** (Operations), distinto de execução ativa de agente, entrega e conclusão. O tempo de monitoramento não é tempo de execução de um modelo.
- No dashboard e na tarefa, apresentar início/fim previstos da janela, última/próxima coleta, métrica antes/depois, limiar, volume observado e situação (saudável, recorrência, dados insuficientes ou fonte indisponível); permitir abrir série temporal e evidências.
- Exibir o agente/perfil responsável pela observabilidade (SRE/DevOps, a reconciliar com o catálogo existente), mesmo sem sessão ativa. Coleta por job/evento determinístico; criar sessão de investigação quando necessária, sem manter Codex ou container permanentemente ligado.
- Se o bug reaparecer, notificar, registrar evidência e reabrir/retornar a tarefa para diagnóstico/correção, preservando o histórico. Se o impacto exigir rollback, seguir políticas e autorização do ambiente; não executar rollback apenas por texto do modelo.
- Se não houver tráfego suficiente, a métrica estiver indisponível ou o resultado for inconclusivo, não marcar resolvido por ausência de erros; estender/reavaliar a observação ou registrar impedimento. A duração e os limites são configuráveis por bug/ambiente, não uma regra fixa de 24 h.
- Encerrar quando os critérios de sucesso e cobertura forem satisfeitos, consolidando evidências e aprendizado na KB. A supervisão continua podendo detectar recorrências após o encerramento e vincular nova ocorrência à tarefa original conforme política.
- Exemplo de UI (fictício): taxa de falhas de autenticação, baseline antes do deploy, taxa pós-release, quantidade de tentativas, evolução temporal, janela e status do gate. New Relic é uma fonte candidata para o piloto Partilhar; não pressupor métrica existente ou acesso funcional.

A adição da etapa é aprovada como requisito pelo usuário; desenho específico, integração e valores dos thresholds/janelas ainda precisam ser validados. Preservar o dashboard e os detalhes de tarefa/sessão aprovados, adicionando indicadores somente onde forem pertinentes.

## Validação e limitações

Protótipo v2 HTML, com dados fictícios, avaliado no Chromium: dashboard preservado, abertura de tarefa e sessão, metadados, aba de workflow, filtro de histórico e fluxo simulado de aceleração. Nenhuma alteração de código do Cockpit, agente real, credencial, tarefa real ou deploy foi realizada. A comparação visual com a versão mais recente de halppme/agents continua pendente de acesso ao checkout/repositório. As telas UX-02 e UX-03 receberam feedback positivo do usuário em 16/12/2026; a nova experiência de monitoramento pós-entrega ainda precisa ser prototipada e avaliada.

## Critérios de aceite de UX para a implementação

- A navegação entre dashboard, tarefa e sessão mantém contexto do projeto e IDs.
- O estado exibido é derivado da fonte durável do runtime e se atualiza por eventos, sem depender de perguntas ao assistente.
- O usuário distingue trabalho em execução de agentes apenas planejados; vê bloqueios e próximos passos.
- Maturidade é derivada dos gates efetivamente satisfeitos; duração e idade são rotuladas separadamente.
- Ações de supervisão exibem efeito esperado e respeitam políticas, dependências e evidências.
- Detalhes de sessões permanecem disponíveis após falhas e retomadas.
- Informações indisponíveis são sinalizadas, não inventadas.
- O workflow de correção de bug mostra a etapa pós-entrega e só exibe conclusão após evidência suficiente de sucesso; recorrência, falta de tráfego e indisponibilidade da telemetria são distinguíveis no dashboard e no detalhe.
