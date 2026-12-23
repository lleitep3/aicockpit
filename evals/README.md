# Avaliações do Cockpit (evals)

Um teste de software verifica um contrato de implementação; um eval mede
comportamento contra casos e critérios de aceite versionados. Os dois se
complementam. Esta primeira fatia é uma avaliação determinística de componente,
não um benchmark de qualidade de LLM.

## Organização

| Caminho | Responsabilidade |
| --- | --- |
| `internal/<pacote>/*_test.go` | Testes unitários e de integração do código Go |
| `evals/component/` | Casos de comportamento isolado, sintéticos, offline |
| `evals/workflows/` (futuro) | Cenários de ponta a ponta, incluindo aprovação e recuperação |
| `evals/retrieval/` (futuro) | Golden sets de busca, recall@k e MRR |
| `internal/evals/` (futuro) | Runner reutilizável, métricas e exportação de resultados |

Não criar diretórios ou frameworks vazios. Promover casos reais redigidos para
datasets somente após revisão. Não versionar transcrições privadas, secrets,
paths reais ou identificadores de pacientes. Resultados de runs ficam fora do
dataset e devem ter proveniência: revisão Git, versão do caso e do harness,
modelo/configuração (quando houver), política, latência, tokens e custo
(quando medidos).

## Primeira suíte: trajetória

```bash
go test ./evals/... -count=1 -v
```

| Caso | Critério |
| --- | --- |
| TRAJ-001 | Ordem temporal entre execução e auditoria; exclusão de outro turno |
| TRAJ-002 | Preserva falha, rejeição, empate estável e horários desconhecidos |
| TRAJ-003 | Rejeita turno inexistente |

Os fixtures JSON são independentes de provedor. Para eventos de mesmo horário,
mantém-se a ordem de projeção, sem inferir causalidade. Horários desconhecidos
ficam ao final. O avaliador não inicia Codex, ferramentas, Docker ou rede;
não comprova que as políticas de aprovação foram aplicadas ao vivo.

Métrica inicial: casos aprovados / casos executados; nenhum resultado de LLM,
tempo ou custo é inferido. Cada regressão deve falhar explicitamente.

## Suíte de contratos de decisão do Copy (23/12)

Dataset: [component/decisions/cases.json](component/decisions/cases.json).
O runner está junto à fronteira interna do serviço para usar o callback real
sem tornar público o estado interno do harness. As propostas de tool são
roteirizadas; ACT, WAIT e NO-OP são rótulos de resultado esperado, não
decisões produzidas por um modelo. Há seis casos e uma repetição idempotente;
verifica efeitos proibidos e auditoria em estado sintético.

```bash
go test ./internal/personalagent -run TestCopyDecisionEvals -count=1 -v
```

A suíte de trajetória e esta suíte entram em `go test ./...`. Próxima fase:
[tool loop e evals de decisão](../docs/plans/cockpit-tool-loop-and-decision-evals.md)
com avaliação semântica do agente real.

## Próximos casos

1. Avaliação semântica ACT / WAIT / NO-OP com LLM real e evidência (contratos offline iniciados).
2. Ferramentas: argumentos, autorização, efeitos, refusas e auditoria.
3. Copy: seleção de contexto, retomada de sessão, separação de mensagens.
4. Workflows: isolamento, recuperação, gates e artefatos aceitos.
5. Busca: precisão/recall/MRR sobre golden set sintético e versionado.

Para contexto e sequência de evolução, ver
[trilha de engenharia](../docs/plans/cockpit-reference-engineering.md) e
[Agent Harness](../docs/plans/agent-harness-evolution.md).
