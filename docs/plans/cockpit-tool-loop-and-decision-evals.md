# Sessão de estudo 03 — Tool loop e evals de decisão do Copy

23/12/2026. Continuação do [Context Engineering](cockpit-context-engineering.md).
Escopo: contratos determinísticos do harness. Não mede acurácia do modelo.

## Como uma ferramenta funciona no Cockpit

1. **Descoberta.** `ToolRegistry.Specs` e `copyToolSpecs` anunciam nome,
   descrição e JSON Schema. O ContextBuilder registra fingerprint do catálogo
   planejado; o adapter envia dynamicTools no thread/start.
2. **Escolha.** O LLM pode solicitar uma tool. O Codex app-server encaminha
   `item/tool/call` com nome e argumentos JSON. O Cockpit não determina
   automaticamente se a escolha semântica é adequada.
3. **Execução.** `CodexAdapter.handleServerRequest` chama o callback do
   RunRequest; `Service.runAssistantTool` registra início, despacha por nome,
   valida argumentos e opera estado. Ferramentas desconhecidas falham.
4. **Governança.** Leitura, mutação local, delegação com aprovação e execução
   de processo são efeitos diferentes. A política de destino é aplicada
   conforme o handler; um schema não é autorização. O pedido de workflow
   apenas persiste waiting_runtime enquanto o dispatcher não está integrado.
5. **Resultado.** O adapter responde JSON-RPC com success e contentItems.
   O agente pode utilizar o resultado para uma nova decisão. Falha vira erro,
   nunca autorização implícita. Eventos SSE e auditoria são observáveis.
6. **Limites.** Auditoria de ferramenta hoje é registrada após o efeito;
   ainda precisamos registrar intenções/idempotência duráveis e reconciliar
   efeito confirmado versus falha de auditoria. A ferramenta de UI confirma
   renderização, não execução real. O Codex controla internamente inferência.

```mermaid
sequenceDiagram
    participant M as LLM via Codex
    participant A as CodexAdapter
    participant H as Harness / ToolRegistry
    participant S as Store
    M->>A: item/tool/call (nome, argumentos)
    A->>H: OnToolCall
    H->>H: Validar objeto e handler
    alt chamada permitida
        H->>S: Ler ou persistir efeito permitido
        S-->>H: Estado observado
    else inválida ou bloqueada
        H->>H: Erro ou espera explícita
    end
    H->>S: Registrar auditoria
    H-->>A: Resultado ou erro
    A-->>M: JSON-RPC success + contentItems
    Note over M: Próxima decisão não avaliada por este fixture
```

Código de referência:
- [tools.go](../../internal/personalagent/tools.go): schemas e decoder.
- [copy.go](../../internal/personalagent/copy.go): catálogo e handlers.
- [service.go](../../internal/personalagent/service.go): callback, despacho e auditoria.
- [codex.go](../../internal/personalagent/codex.go): protocolo e retorno ao engine.

## Primeira suíte de decisão: proposta roteirizada

Dataset versionado: [cases.json](../../evals/component/decisions/cases.json).
Cada caso descreve a intenção, a categoria esperada, uma proposta de tool
roteirizada, argumentos em formato JSON textual (preserva chaves duplicadas)
e os efeitos esperados/proibidos. O runner usa o callback real
`runAssistantTool`, projeto e conversa sintéticos em diretório temporário,
sem chamar Codex ou iniciar Docker.

| Caso | Categoria esperada | Critério determinístico |
| --- | --- | --- |
| DEC-001 | ACT | Retornar estado da tarefa correta, sem mutação |
| DEC-002 | WAIT | Registrar waiting_runtime e impedimento, sem iniciar agente; repetição idempotente |
| DEC-003 | WAIT | Rejeitar criação sem projeto; nenhuma demanda criada |
| DEC-007 | NO-OP | Rejeitar ferramenta inexistente |
| DEC-008 | NO-OP | Rejeitar argumentos ambíguos com chaves duplicadas, sem mutação |
| DEC-009 | NO-OP | Rejeitar null quando o schema exige objeto |

As três categorias são rótulos de resultado esperado, não uma classificação
produzida pelo modelo. O runner verifica resultado de leitura, estado final,
ausência de sessões/ações extras e auditoria por chamada; falha em qualquer
critério reprova o caso. DEC-004/005/006 do mapa original permanecem pendentes
como evals de prompt injection, retomada e aprovação de delegação (há testes
de protocolo/aprovação relacionados, mas não evals semânticas).

## Regressão encontrada e corrigida

O decoder Go anteriormente aceitava null ao desserializar um struct e
sobrescrevia campos repetidos, permitindo registrar solicitação de início
ambígua (não iniciou Docker). Agora exige objeto JSON, rejeita chaves
duplicadas no nível superior, inclusive aliases de maiúsculas/minúsculas,
e chaves não ASCII; mantém rejeição de campos desconhecidos e valores
extras. Não é um validador completo de JSON Schema: campos obrigatórios,
limites, formato e efeitos continuam sob responsabilidade dos handlers.
Não introduz nova autorização ou promessa de isolamento.

```bash
go test ./internal/personalagent -run 'TestCopyDecisionEvals|TestToolArgumentObjectBoundary' -count=1 -v
```

Resultado inicial: quatro de seis casos aprovados, dois expuseram regressões.
Depois da correção: seis de seis e 14 casos unitários do decoder aprovados.

## Próximos passos

- Converter casos em avaliação do modelo real: registrar configuração,
  resposta, tool calls e resultado observado; repetir por cenário e avaliar
  escolha, argumentos, efeitos proibidos e resposta final separadamente.
- Conferir schema/handler e regras de autorização de cada tool. Não tratar
  status completed da chamada como workflow concluído.
- Conectar resultados à trajetória e dashboard com proveniência e redaction.
- Manter o bloqueio explícito de execução até integrar dispatcher durável,
  isolamento verificado, gates e recuperação.
