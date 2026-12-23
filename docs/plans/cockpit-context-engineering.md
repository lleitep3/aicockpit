# Sessão de estudo 02 — Context Engineering do Copy

Data: 23/12/2026. Continuação do [mapa arquitetural](cockpit-architecture-review.md).
Escopo: primeira fatia do ContextBuilder, sem alterar o provider, permissões,
identidade da sessão ou execução de agentes.

## Pergunta de engenharia

Como distinguir a mensagem recebida, o contexto preparado pelo Cockpit, a
requisição entregue ao Codex e o contexto que efetivamente chega ao modelo?
Esses níveis não são sinônimos.

## 1. Caminho do código

| Passo | Arquivo / função | Responsabilidade |
| --- | --- | --- |
| 1 | [app.js](../../internal/personalagent/web/app.js) / sendMessage | Texto, anexos e seleção enviados por HTTP |
| 2 | [http.go](../../internal/personalagent/http.go) / assistant | Validação HTTP e StartCopyTurn |
| 3 | [service.go](../../internal/personalagent/service.go) / startTurn | Validação de identidade/seleção, locks, modelo, sandbox e persistência |
| 4 | [copy_context.go](../../internal/personalagent/copy_context.go) / buildCopyContext | Plano determinístico: contrato, instruções, estratégia de sessão, evidência |
| 5 | [types.go](../../internal/personalagent/types.go) / RunRequest | Contrato entre o Harness e o adapter |
| 6 | [codex.go](../../internal/personalagent/codex.go) / RunTurn | initialize, thread/start ou thread/resume, turn/start e loop RPC |
| 7 | Codex app-server | Composição interna da requisição ao LLM; não observada diretamente pelo Cockpit |

### Exemplo de estudo (sintético, não é captura de uma requisição real)

Usuário seleciona projeto demo e tarefa T1 e pergunta “Qual o status?”.

```json
{
  "content": "Qual o status?",
  "attachments": [],
  "context": {"project_id": "demo", "task_id": "T1"}
}
```

O serviço valida que T1 pertence a demo. O request ao adapter separa:

| Grupo | Campo de RunRequest | Exemplo |
| --- | --- | --- |
| Conteúdo | Prompt, Attachments | Qual o status? |
| Instrução | DeveloperInstructions | Identidade do Copy, skill de estado, seleção validada |
| Capacidades | Tools, OnToolCall | get_task e outras tools registradas; callback para execução |
| Modelo | ProviderID, ModelID, ReasoningEffort | codex, modelo escolhido, effort |
| Sessão | NativeSessionID, callbacks | ID persistido se existe |
| Política | Sandbox, Workspace, ApprovalPolicy | read-only, workspace próprio, política de aprovação |
| Correlação | TurnID, OnStatus | Turno local e eventos |

No RPC `thread/start`, o adapter envia as instruções e dynamicTools; na
retomada, `thread/resume` envia instruções, mas não registra novamente as
dynamicTools. `turn/start` envia a mensagem/anexos e a seleção do modelo.
O Codex decide como compor o contexto da inferência. Não se pode deduzir
o prompt final a partir dos IDs locais de histórico.

## 2. Primeira fatia: ContextBuilder

A construção de contexto estava misturada ao `Service.startTurn`.
Extraímos a função pura `buildCopyContext`, chamada depois da validação de
seleção e do modelo. Seu resultado é um plano de contexto: identidade
nativa, modo de transferência, instruções efetivas para o adapter, IDs
locais de histórico e metadados de diagnóstico. O serviço continua dono
de IO, locks, autorização, persistência e lifecycle.

```mermaid
flowchart TD
    A[Seleção validada + instruções base + tools + modelo] --> B[buildCopyContext]
    C[Conversation local + identidade nativa] --> B
    B --> D{Sessão nativa conhecida?}
    D -->|Sim| E[Retomar mesma thread]
    D -->|Não, tentativa incerta| F[Rejeitar sem recriar]
    D -->|Não, sem tentativa incerta| G[Nova thread; pedir recuperação se há histórico]
    E --> H[Plano de contexto]
    G --> H
    H --> I[RunRequest para adapter]
    H --> J[CopyTurnContext persistido]
```

### Evidência v1 (contexto preparado, nunca contexto confirmado do LLM)

| Campo | Significado |
| --- | --- |
| schema_version | Versão do contrato de diagnóstico |
| developer_instructions_sha256 | SHA-256 do texto exato de instruções preparado para RunRequest |
| tool_catalog_sha256 | SHA-256 da serialização JSON do catálogo pretendido pelo Harness |
| tool_count | Quantidade de tools planejadas |
| local_history_records | Registros existentes na conversa local antes do turno, não mensagens usadas pelo modelo |
| history_recovery_requested | Instrução de recuperar histórico foi incluída, não confirmação de chamada de tool |

A evidência é opcional para ler turnos antigos sem inventar dados. Não
persiste o texto das instruções, histórico, resposta do modelo ou secrets
adicionais. O hash identifica conteúdo, não substitui redaction nem garante
confidencialidade. A evidência fica no registro do turno para diagnóstico,
não é devolvida ao LLM por get_current_context. O campo histórico de
contrato permanece estável para entradas válidas. Serialização inválida
falha explicitamente em vez de gerar fingerprint de dados ausentes.

O catálogo registrado é **planejado**, não confirmação de atualização da
thread no provider. O estado da sessão e o contexto são independentes:
trocar projeto, modelo ou tools não pode silenciosamente abrir outra thread.

## 3. Critérios e testes

- [context_builder_test.go](../../internal/personalagent/context_builder_test.go):
  thread nova, retomada, ID legado, recuperação de histórico, criação incerta,
  alteração de seleção e catálogo, IDs de browser excluídos, contrato inválido,
  compatibilidade com turnos históricos.
- [copy_message_path_test.go](../../internal/personalagent/copy_message_path_test.go):
  percorre HTTP até RunRequest simulado e SSE; compara evidência persistida
  com instruções e catálogo capturados no adapter. Nenhum LLM real.
- [codex_protocol_test.go](../../internal/personalagent/codex_protocol_test.go):
  fixture JSON-RPC local, não certifica o app-server real.

```bash
go test ./internal/personalagent -run 'TestBuildCopyContext|TestCopyMessagePath|TestLegacyCopyContext' -count=1 -v
go test ./...
```

## 4. Próximas fatias

1. Diferenciar contexto planejado, contexto efetivamente enviado ao RPC,
   uso reportado pelo provider e contexto desconhecido. Não fabricar
   contagens de tokens por camada.
2. Investigar atualização de tool schemas em retomada nativa, com teste
   explícito contra o provider real autorizado antes de prometer comportamento.
3. Implementar evals DEC-001/002/003 do mapa: IDs, consulta, bloqueio e
   ausência de efeito indevido. Começar pela avaliação determinística do
   harness; depois executar dataset de decisões com LLM versionado.
4. Definir política de contexto entre projetos e orçamento explícito sem
   fragmentar a sessão única. Separar regras de confiança e autorização de
   retrieval, memória e apresentação de texto ao modelo.
5. Integrar contexto e trajetórias à observabilidade, com redaction e
   retenção explícitas, e só depois exibir diagnósticos no dashboard.

A evolução não autoriza merge, execução Docker nem acesso a projetos reais.

## Resultado local da primeira fatia (23/12)

- Suíte Go integral e vet dos pacotes personalagent/evals aprovados.
- Cobertura do novo buildCopyContext: 93,8%; copyContextContract: 100%.
- Personal Agent: 69,8%; global: 83,4%, ainda abaixo do gate de 90%.
- Nenhuma chamada de LLM ou Docker real. O restante da recuperação de
  cobertura, lint integral e scan continuam pendentes.

Continuação: [Tool loop e evals de decisão](cockpit-tool-loop-and-decision-evals.md).
