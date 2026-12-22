# Cockpit como projeto de referência em engenharia agêntica

Data: 22/12/2026. Base: main após PR #300. Plano incremental de estudo,
documentação e avaliação; complementa [Agent Harness](agent-harness-evolution.md)
e [Operations Center](operations-center-resumption.md), sem substituí-los.

## Objetivo

Conseguir explicar, demonstrar e evoluir o Cockpit: de uma demanda recebida
pelo Copy até a execução isolada, evidências, aceite humano e acompanhamento
do projeto. A interface azul apresenta estado real, não progresso simulado.

A [revisão técnica e arquitetural](cockpit-architecture-review.md) detalha o fluxo real,
a matriz de capacidades, riscos e os critérios de evolução.

## Mapa de leitura do código (primeira passagem)

| Conceito | Código real | O que estudar e demonstrar |
| --- | --- | --- |
| Entrada e UI | `cmd/agent.go`, `internal/personalagent/http.go`, `internal/personalagent/web/` | CLI, HTTP, UI embutida, fronteira entre apresentação e runtime |
| Modelo e execução | `internal/personalagent/service.go`, `codex.go`, `providers.go`, `router.go` (no mesmo pacote) | Contrato de provider, seleção, lifecycle, erros e streaming |
| Contexto e sessão | `internal/personalagent/copy_context.go`, `copy_session.go`, `store.go`, `types.go` | Instruções, histórico, sessão nativa única, janela de contexto |
| Skills e configuração | `ai-assets/skills/`, `internal/providers/`, `internal/packages/` | Recursos reutilizáveis e compilação por provider; não confundir skill com ferramenta |
| Ferramentas e governança | `internal/personalagent/copy.go`, `tools.go`, `approval.go`, `audit.go` | JSON, contratos tipados, aprovações, efeitos e auditoria |
| Conhecimento / retrieval / memory | `internal/kb/`, `internal/hindsight/`, `internal/memory/`, `internal/memoryhindsight/`, `internal/providers/mcp_adapter.go` | Diferença entre fonte, mecanismo de busca, memória e protocolo MCP; inventariar o que o Copy efetivamente usa |
| Tarefas e agentes | `internal/personalagent/copy_demand.go`, `copy_manage.go`, `internal/project/`, `internal/agents/`, `internal/copyruntime/` | Catálogo, estado, dispatcher e isolamento; execução Docker ainda é piloto separado |
| Avaliação | `internal/personalagent/trajectory.go`, `evals/` | Separar trajetória de resultado, critérios e reprodução sem modelo |

Fluxo de estudo: seguir uma chamada HTTP de chat, identificar quem monta o
contexto, como o provider recebe a chamada, como uma ferramenta é validada e
como turno/auditoria são persistidos. Depois ler as projeções do dashboard.
Não assumir que todos os módulos listados já são integrados entre si.

## Trilha retomada

Referências anotadas nas conversas de 14 e 22/12/2026; são pontos de estudo,
não uma auditoria externa concluída nesta fatia.

- Yudi Ganeko e AI Engineer Roadmap (https://roadmap.sh/ai-engineer): mapear
  modelo, contexto, ferramentas, runtime e orquestração.
- Andrej Karpathy, Intro to Large Language Models, e Tiktokenizer: entender
  tokens e janela de contexto; confrontar estimativas do Copy com uso real.
- Martin Keen / IBM, Skills vs MCP vs RAG vs Memory: classificar recursos e
  interfaces existentes, sem tratar os conceitos como equivalentes.
- Second Brain MCP e PR #82, “Search eval: recall@k and MRR against a private
  golden set”: estudar o desenho de dataset e métricas de recuperação, sem
  reutilizar dados privados.
- Marina Wyss, AI Evals Full Course: evoluir casos, rubricas e graders.
- Manjeet Singh, [How to Evaluate an AI Agent](https://live.bytebytego.com/masterclasses/evaluate-ai-agents),
  e guia da Anthropic: comportamento ACT/WAIT/NO-OP, trajetória versus resultado
  e avaliação de segurança, qualidade, eficiência e intervenção.

## Sequência e critérios de aceite

| Ordem | Entrega | Aceite verificável |
| --- | --- | --- |
| P0 | Baseline de qualidade | Recuperar cobertura global >=90%, lint e scan; não ocultar falhas de CI |
| P0 | Mapa de código + eval de trajetória | Guia de leitura, casos sintéticos, regressão reproduzível e execução offline |
| P1 | Fronteiras do Agent Harness | Extrair serviços por responsabilidade com testes de caracterização; preservar comportamento |
| P1 | Avaliar Copy/contexto/ferramentas | Dataset ACT/WAIT/NO-OP, permissões, sessão e orçamento de contexto; medir sem inventar |
| P1 | Dispatcher isolado | Integração com tarefa real sintética, IDs, cancelamento, retomada, cleanup e aprovação |
| P2 | Conhecimento e dashboard | Docs/roadmap ligados ao commit e à tarefa; lead time e maturidade por evidência |
| P2 | Trajetórias/replay/ATIF e observabilidade | Redaction, exportação versionada, métricas de execução e resultados de eval no painel |

Cada fatia deve conter: uma questão de engenharia, código ou documentação
revisável, testes, resultado medido e explicação para apresentação. Usar ADRs
para decisões significativas; evitar abstração ou framework de eval prematuro.
Separar qualidade de software, correção do agente e qualidade de resultado.
Não usar média de score para compensar violações de segurança.

## Primeira lição

A projeção original de trajetória anexava todos os eventos de execução antes
da auditoria. O fixture TRAJ-001 demonstra que o resultado de uma ferramenta
podia aparecer antes da aprovação registrada. A correção ordena por horário,
estavelmente, sem fabricar timestamps. Este é um caso de integridade de
evidência, não prova de bypass ou de eficácia do gate real.

Próxima sessão recomendada: percorrer `copy_context.go` e `copy_session.go`
junto ao usuário, fazer um diagrama do caminho modelo/contexto/ferramentas e
definir o primeiro dataset de decisões do Copy.
