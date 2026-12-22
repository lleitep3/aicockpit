# Operations Center — retomada do MVP

Data: 22/12/2026. Base: PR #300, branch `feature/operations-center-mvp`.

## Objetivo

O Operations Center (interface azul) é a entrada operacional do Cockpit. O
Copy é o supervisor permanente, com um único chat nativo até o usuário
solicitar outro. O Personal Agent anterior permanece acessível em modo legado.
O dashboard deve responder o que está sendo desenvolvido, estado, bloqueios,
roadmap, próximos passos, maturidade e lead time com evidências reais.

## Inventário da retomada

| Capacidade | Situação no código |
| --- | --- |
| Visão geral, tarefas e sessões | Projeção do Project Manager e conversas locais |
| Copy, contexto, histórico, ferramentas de estado e KB | Implementado; teste de integração com Codex real pendente |
| Continuidade de conversa única | Revisão remota e83d7ca; deve ser validada antes de estabilizar |
| Demanda e catálogo versionado | Persistidos; início em `waiting_runtime`, sem simular execução |
| Execução isolada | Piloto read-only separado; sem dispatcher nem gates integrados |
| Conhecimento | Referências vinculadas, sem indexação automática do roadmap |
| Métricas de fluxo/monitoramento | Não consolidadas no dashboard |

A worktree local em 8c3ff5c foi confirmada funcionando pelo usuário. A branch
remota contém a revisão seguinte e83d7ca; não confundir a validação visual da
primeira revisão com a aprovação da segunda. Os checks remotos anteriores
falharam; os logs indisponíveis não permitem atribuir a causa.

## Backlog priorizado e critérios de aceite

1. **P0 — Estabilização do PR #300.** Sincronizar a revisão remota, preservar
   a interface azul, testar reinício/retomada do Copy e executar build, vet,
   lint, suíte Go/Node e cobertura >=90% conforme o gate. Sem merge enquanto
   evidência obrigatória estiver ausente. Não substituir a instalação global
   até validar o binário e a revisão servida.
2. **P0 — Dispatcher durável para uma etapa de análise.** Vincular demanda,
   etapa, run e sessão por IDs estáveis; autorização explícita e isolamento
   por projeto; claim atômico/lock compartilhado, recuperação após falha,
   cancelamento, evidência, cleanup verificável. Nenhum fallback ao host.
   Sucesso de execução não aprova gate. Validar Docker real com repositório
   de teste, egress restrito, imagem fixada e credencial dedicada.
3. **P1 — Documentação como fonte de verdade.** Definir adaptadores de leitura
   para docs/roadmap/backlog dos repositórios autorizados. Importar referências
   e IDs estáveis, commit de origem, data de leitura e status de reconciliação;
   não criar duplicatas, inventar estados nem editar docs sem uma ação autorizada.
   Piloto: Partilhar ABA DEV, sem dados de pacientes nas evidências.
4. **P1 — Dashboard de fluxo.** Mostrar roadmap por feature, etapa e progresso
   calculado de gates/evidências verificadas, idade da demanda, lead time,
   bloqueios, última alteração e detalhamento por demanda. Quando ausente,
   exibir desconhecido em vez de percentuais inventados. Separar idade de
   demanda de lead time concluído e comparar séries históricas.
5. **P2 — Workflows completos e monitoramento.** Executar etapas sucessivas
   com contratos, revisão humana quando exigida, evidências e recuperação;
   incorporar observabilidade pós-entrega e abrir demandas de correção por
   sinais confirmados. Não automatizar deploy em produção nesta fase.

## Política de publicação

Reutilizar o PR #300; não abrir duplicata ou enviar diretamente à main.
Manter alterações de estabilização restritas ao escopo atual, documentar
resultados negativos e criar PRs incrementais para os itens seguintes.
