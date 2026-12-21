# Plano — evolução do AICockpit como Agent Harness

**Status:** proposto para implementação incremental  
**Escopo:** runtime do Personal Agent, trajetória, evals e observabilidade  
**Branch:** `feature/personalagent-harness`

## Objetivo

Fazer do `internal/personalagent` o runtime oficial e único do assistente
Cockpit, mantendo `cockpit ask` como compatibilidade one-shot. Evoluir o runtime
para registrar trajetórias reproduzíveis, executar evals e expor observabilidade
vendor-neutral.

## Estado atual

- `cockpit agent` já instancia `personalagent.Service` e `ProviderRegistry`.
- A interface web embutida e o Electron usam o mesmo `HTTPHandler`.
- O Personal Agent já possui sessões, routing, adapters, streaming, ferramentas,
  aprovações, auditoria e workspace isolado.
- `cockpit ask` é separado e executa um único `Backend`.
- `Turn` já possui metadados de provider, modelo, workspace, sandbox, eventos e
  usage opcional.
- Não há ainda um contrato de trajetória exportável, ATIF, replay ou eval runner.
- A documentação anterior descrevia `cockpit agent` como inexistente; esta
  atualização corrige essa divergência.

## Princípios

1. Um único runtime de assistente: `internal/personalagent`.
2. Providers ficam atrás de adapters; o domínio não importa SDK de vendor.
3. Ações com efeito externo continuam sujeitas a aprovação explícita.
4. Transcript, trajetória e telemetria são dados diferentes, com redaction.
5. Todo novo comportamento tem teste unitário e teste de caracterização.
6. ATIF é formato de intercâmbio; o modelo interno pode ter campos adicionais.
7. Falha de observabilidade não deve executar uma ação com segurança reduzida.

## Fases

### Fase 0 — entrypoint e documentação

Critérios de aceite:

- `cockpit agent` é documentado como entrypoint oficial.
- `cockpit ask` é documentado como one-shot compatível.
- Web e Electron apontam para o mesmo Personal Agent.
- Não existem caminhos de runtime paralelos descritos como assistente oficial.

### Fase 1 — fronteiras do runtime

**Progresso:** `ToolRegistry`, `AuditRecorder` e a política pura de aprovação
extraídos. Normalização de política, validação das decisões de ferramenta e
transições `approve`/`reject` agora têm contrato e testes próprios. Storage,
eventos, locks e execução das ferramentas ainda permanecem no coordenador até
as próximas fatias do `ApprovalService`.

Extrair do `personalagent.Service` componentes com responsabilidade única:

- `TurnRunner`;
- `ToolRegistry`;
- `ApprovalService`;
- `AuditRecorder`;
- `RoutingService`;
- `ContextBuilder`;
- `FallbackPolicy`.

Critérios de aceite:

- o comportamento atual permanece igual;
- cada componente tem contrato e testes próprios;
- `Service` coordena, mas não contém todas as políticas;
- nenhum provider é importado no domínio de routing/aprovação.

### Fase 2 — trajetória canônica

**Progresso:** o contrato inicial `Trajectory`/`TrajectoryStep` e o projetor
`BuildTrajectory` já existem, reaproveitando metadados de `Turn`, eventos de
execução e auditoria do assistente sem alterar o transcript. Persistência
automática, redaction e replay continuam deliberadamente fora desta fatia.

Criar um modelo interno que registre task, turn, conversation e trace IDs;
provider, modelo, versões e catálogo; prompt/contexto transferido; eventos de
modelo, ferramentas, aprovações e resultados; retries, timeout, exit code e
erro sanitizado; tokens, custo e latência quando disponíveis; workspace,
sandbox e política de aprovação.

Critérios de aceite:

- toda execução finalizada produz uma trajetória local;
- secrets e conteúdo proibido são removidos antes da persistência/exportação;
- trajetória incompleta registra estado de falha/cancelamento;
- existe fixture de replay sem chamada de LLM.

### Fase 3 — exportação ATIF

Adicionar conversor da trajetória canônica para ATIF v2. O conversor não deve
alterar o transcript original nem depender de um provider específico.

Critérios de aceite:

- JSON ATIF valida contra fixtures versionadas;
- Codex e pelo menos um segundo adapter têm conversão coberta;
- tool calls, observações, retries e métricas preservam ordem;
- campos ausentes ficam ausentes/null, nunca inventados.

### Fase 4 — eval harness

Criar um runner com dois níveis:

- end-to-end: tarefa, execução isolada, `test.sh`/assertions e score;
- component-level: router, parser, prompt builder, tool schema, policy,
  approval e exporter.

Cada caso deve declarar provider/modelo, workspace, limites, critério de
sucesso, artefatos e timeout. O runner deve armazenar a trajetória junto do
resultado.

### Fase 5 — observabilidade

Projetar spans OpenTelemetry/OpenLLMetry a partir da trajetória:

- `assistant.turn`;
- `provider.run`;
- `model.request`;
- `tool.call`;
- `approval.wait`;
- `eval.case`.

Adicionar custo por turno, tokens, latência, retries, erro por provider e score
de eval. A exportação deve ser configurável e desligada por padrão em ambiente
local.

## Ordem de commits

1. `docs(harness): make personal agent the official runtime`
2. `refactor(personalagent): extract runtime policies`
3. `feat(trajectory): record canonical agent trajectories`
4. `feat(trajectory): export ATIF v2 trajectories`
5. `feat(evals): add end-to-end and component eval runner`
6. `feat(observability): emit agent spans and cost metrics`

Cada commit deve passar format, vet/lint, testes e revisão de diff. Nenhum
commit deve incluir secrets, artefatos de build ou as alterações locais
pré-existentes de `storage-preflight`.

## Riscos e rollback

- **Risco:** duplicar estado entre `ask` e `personalagent`. Mitigação: manter
  `ask` como adapter one-shot e não copiar o runtime.
- **Risco:** trajetória vazar prompt, segredo ou conteúdo sensível. Mitigação:
  redaction antes de persistir/exportar e fixtures negativas.
- **Risco:** refatoração mudar semântica de aprovação. Mitigação: testes de
  caracterização antes da extração.
- **Rollback:** cada fase é reversível por commit; ATIF/OTel são saídas
  adicionais e não substituem o transcript canônico.
