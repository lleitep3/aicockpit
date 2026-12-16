# Copy — piloto de execução isolada (ainda não integrado)

Data: 2026-12-16. Referências: PR #299 (Intent e UX) e #300 (Operations Center).

O pacote internal/copyruntime é uma primeira implementação de um executor de análise, isolada do serviço existente. Não há chamadas ao pacote pelo Copy nesta revisão: request_workflow_start permanece em waiting_runtime. Não é uma entrega do workflow completo nem uma liberação para produção.

## Contrato do piloto

- Uma tarefa explicitamente autorizada, um repositório, uma etapa de análise (inception, diagnosis ou context). Snapshot do commit HEAD via git archive; não monta checkout, .git ou arquivos não rastreados. Arquivos rastreados também precisam de política de classificação de dados; o snapshot não é sanitização de segredos.
- Imagem local de Codex com digest fixado, GNU timeout, usuário não-root, raiz e snapshot somente leitura, capabilities removidas, no-new-privileges, limites de CPU, memória, processos, tamanho de snapshot e duração. Não monta socket Docker, home do usuário, vault, AWS ou SSH no container.
- Rede dedicada explicitamente configurada, com política de saída a ser validada pelo operador. O nome da rede sozinho não garante restrição de egress. A credencial temporária/dedicada do provider é uma alternativa de piloto, não uma decisão definitiva sobre a autenticação Codex. O processo no container pode acessar sua credencial: não reutilizar a chave ampla nem o login global.
- Evento de conclusão e entregável textual são necessários para sucesso do processo, não para aprovação do gate. Parse de JSONL, limite de saída, sem persistir stdout de comandos arbitrários. Cancelamento tenta remover somente o ID do container criado pelo job. Sem garantia de limpeza após falha do daemon; registrar impedimento.
- Estado durável, dispatcher, vinculação de sessão real ao estágio, recuperação, revisão e autorização ainda precisam de integração. Nunca usar host Codex como fallback de um executor Docker.

## Evidência de teste

Os arquivos runtime.go e runtime_test.go foram executados isoladamente em Go 1.23.2, sem dependências externas, com Git real e executável Docker simulado. A primeira execução revelou a necessidade de tratar PAX global headers do git archive; correção e reexecução concluídas. Sete testes passaram; cobertura 84,2%, abaixo do gate de 90%. Os blobs correspondem exatamente aos testados: runtime.go 1ad2a6e8f1d8374fa276743636c510e81f04557d e runtime_test.go bad915078808401cfa1caf79238f94ac314ed3c0.

Os sete testes de lógica do frontend de operações também passaram em um harness V8 com asserções equivalentes às do Node, usando as fontes e casos do commit 9f03a3878ff934b8cf10ffa19605445d852e24c9. Isso não equivale à suíte Node inteira nem ao teste do navegador.

## Gate de liberação

- [ ] Integrar claim durável, dispatcher, sessão, cancelamento e recuperação sem duplicar runs.
- [ ] Validar imagem e política de egress reais, autenticação com privilégio mínimo, isolamento entre projetos, ausência de fallback no host e cleanup.
- [ ] Testar contexto do Copy em turnos sucessivos no Codex real, seleção de projeto/tarefa e recuperação após reinício.
- [ ] Testar edição de demandas com concorrência, gravação atômica, reconciliação com a CLI, histórico e sessão exportável.
- [ ] Implementar execução das demais etapas, evidências/gates e observação pós-entrega; nenhum deploy automático sem política específica.
- [ ] Executar suíte do repositório em Go 1.26+, Node, lint e cobertura >=90%.
- [ ] Validar localmente no lleitepc, em http://127.0.0.1:8090, com dados de teste.

A sessão remota não tem acesso ao checkout local, Docker ou credenciais; GitHub não registrou workflow/checks para o commit 9f03a38. Nenhuma execução real, merge ou publicação local foi realizada. O PR permanece draft.
