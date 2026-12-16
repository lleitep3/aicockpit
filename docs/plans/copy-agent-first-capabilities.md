# Copy — primeiras competências

Copy é o agente nativo de supervisão do Operations Center. Seu perfil versionado, instruções e skill de estado são assets embutidos. As sessões/turnos carregam a identidade; o runtime usa developerInstructions e não cria fala artificial do usuário. O histórico é recuperável por ferramenta. Ações legadas aprovadas são identificadas como delegação.

Primeira entrega: identidade, consulta ao estado, projetos, tarefas, sessões, histórico e KB local. Próximas entregas: criar demanda no item canônico do Project Manager, escolher workflow versionado, registrar entregáveis, critérios e responsáveis, solicitar execução e supervisionar gates com evidências. Não afirmar que o runtime Docker está disponível enquanto não houver implementação/testes.

A skill state-management deve ser reconciliada com a versão local do usuário, inacessível nesta sessão. Reutilizar kb-search. Testes adicionados; build Go, suíte, lint e validação local pendentes.

## Segunda entrega — planejamento persistente

O catálogo inicial tem quatro templates versionados, com etapas e perfis planejados. O plano, objetivo, entregável, critérios e origem do pedido ficam no mesmo item de tarefa canônico, com deduplicação por projeto/sessão/turno/título. O início solicitado fica em waiting_runtime e não simula agentes ativos. UI lê o catálogo do backend e exibe o plano salvo. O mutex existente serializa alterações dentro do processo; concorrência entre processos, atomicidade do Project Manager legado, autorização robusta de mutações e reconciliação devem ser endurecidas antes de execução autônoma. Não operar simultaneamente múltiplas instâncias sobre os mesmos arquivos. Catálogo externo, runtime Docker, sessões vinculadas e gates ainda pendentes. Testes acrescentados, não executados no checkout local.
