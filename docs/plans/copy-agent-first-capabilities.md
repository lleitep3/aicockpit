# Copy — primeiras competências

Copy é o agente nativo de supervisão do Operations Center. Seu perfil versionado, instruções e skill de estado são assets embutidos. As sessões/turnos carregam a identidade; o runtime usa developerInstructions e não cria fala artificial do usuário. O histórico é recuperável por ferramenta. Ações legadas aprovadas são identificadas como delegação.

Primeira entrega: identidade, consulta ao estado, projetos, tarefas, sessões, histórico e KB local. Próximas entregas: criar demanda no item canônico do Project Manager, escolher workflow versionado, registrar entregáveis, critérios e responsáveis, solicitar execução e supervisionar gates com evidências. Não afirmar que o runtime Docker está disponível enquanto não houver implementação/testes.

A skill state-management deve ser reconciliada com a versão local do usuário, inacessível nesta sessão. Reutilizar kb-search. Testes adicionados; build Go, suíte, lint e validação local pendentes.
