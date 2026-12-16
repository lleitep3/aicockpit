# Copy — primeiras competências

Copy é o agente nativo de supervisão do Operations Center. Seu perfil versionado, instruções e skill de estado são assets embutidos. As sessões/turnos carregam a identidade; o runtime usa developerInstructions e não cria fala artificial do usuário. O histórico é recuperável por ferramenta. Ações legadas aprovadas são identificadas como delegação.

Primeira entrega: identidade, consulta ao estado, projetos, tarefas, sessões, histórico e KB local. Próximas entregas: criar demanda no item canônico do Project Manager, escolher workflow versionado, registrar entregáveis, critérios e responsáveis, solicitar execução e supervisionar gates com evidências. Não afirmar que o runtime Docker está disponível enquanto não houver implementação/testes.

A skill state-management deve ser reconciliada com a versão local do usuário, inacessível nesta sessão. Reutilizar kb-search. Testes adicionados; build Go, suíte, lint e validação local pendentes.

## Segunda entrega — planejamento persistente

O catálogo inicial tem quatro templates versionados, com etapas e perfis planejados. O plano, objetivo, entregável, critérios e origem do pedido ficam no mesmo item de tarefa canônico, com deduplicação por projeto/sessão/turno/título. O início solicitado fica em waiting_runtime e não simula agentes ativos. UI lê o catálogo do backend e exibe o plano salvo. O mutex existente serializa alterações dentro do processo; concorrência entre processos, atomicidade do Project Manager legado, autorização robusta de mutações e reconciliação devem ser endurecidas antes de execução autônoma. Não operar simultaneamente múltiplas instâncias sobre os mesmos arquivos. Catálogo externo, runtime Docker, sessões vinculadas e gates ainda pendentes. Testes acrescentados, não executados no checkout local.

## Ajuste de UX — 16/12/2026

O chat do Copy deve ser simples. Provider Codex, modelo padrão, raciocínio, roteamento e política de aprovação são responsabilidades internas, não controles do chat. O servidor resolve o modelo padrão quando o cliente não envia uma escolha. Não mudar a política de aprovação nem remover registros de auditoria. Mostrar decisões reais pendentes e avisos compreensíveis de falha; preservar todos os detalhes técnicos em Sessões → Histórico do Copy. Painel lateral mais largo, com ampliação/redução, recolhimento e histórico; manter a navegação e os demais chats legados. Validação visual e testes Go/Node completos pendentes no checkout local.

## Correções de continuidade e contexto — 16/12/2026

A seleção de projeto/tarefa é validada no backend e registrada por turno; não altera o prompt do usuário. Retomada nativa Codex somente após turno concluído e contrato idêntico (seleção, instruções, ferramentas e modelo). Mudança de contrato ou sessão legada exige thread nova e recuperação paginada do histórico. Não repetir automaticamente um turno que possa ter produzido efeitos. Exportação local de diagnóstico com mensagens, IDs, estados, erros e auditoria; não inclui anexos ou payloads de aprovação. O texto ainda pode conter dados sensíveis e deve ser revisado antes de compartilhar. Testes Go de contrato adicionados; execução integral depende do checkout e Codex locais.

## Gerenciamento de demandas e descoberta

get_project, busca paginada list_tasks e referência KB nativa tornam o estado mais descobrível. manage_demand suporta configuração/replanejamento, prioridade, pausa, retomada e cancelamento pré-execução com revisão otimista e trilha de alteração; não permite pular gates ou modificar etapas iniciadas. Criação recusa duplicata aberta com mesmo título. Gravação de projetos passa a ser atômica no mesmo diretório. O mutex continua sendo intraprocesso; concorrência entre CLI e serviço precisa de lock comum antes de dispatch autônomo. Testes de contrato adicionados, suíte Go ainda não executada.

## Interface dirigida pelo Copy e comunicação concisa

O Copy possui uma ferramenta tipada show_operations_view, restrita a rotas internas e IDs existentes. Após create_demand, manage_demand e request_workflow_start, o core também solicita a exibição da demanda. A solicitação SSE pertence ao turno, navegador iniciador e revisão da navegação. Expira em dez segundos, recebe um único recibo autenticado, e valida estado/revisão renderizados. A falta de confirmação não transforma uma mutação persistida em falha nem justifica repeti-la. Recibos integram a auditoria. O navegador não recebe código arbitrário, aprovação ou ação de execução. A confirmação é observação da renderização, não prova de leitura humana. Comunicação operacional normal limitada a quatro linhas; detalhes em Sessões e Tarefas, salvo pedido explícito. A implementação do dispatcher Docker e gates permanece separada.

### Sincronização e avisos da interface

O frontend recebe copy_ui_request por SSE, recarrega estado após o evento, navega apenas se a aba e revisão manual ainda corresponderem, e confirma o marcador DOM com projeto/tarefa/sessão e revisão exata. Requisições expiradas, repetidas, de outra aba, ocultas ou posteriores a navegação manual não controlam a tela. O painel continua editável, sem executar JS arbitrário. Atualização após mutação, conclusão de turno e reconciliação periódica a cada 5 segundos enquanto a aba estiver visível. O detalhe de sessão também é recarregado. Avisos concisos de mudanças de estado relevantes para demandas originadas na conversa do Copy ou tarefa selecionada e sessões vinculadas; sem aviso de hidratação inicial, sem repetir estados idênticos, sem novo turno de modelo. Avisos são observações da UI, não mensagens artificiais nem prova de conclusão do workflow. Não persistimos ainda uma assinatura de acompanhamento fora do navegador; dispatcher, notificações em segundo plano e gates requerem integração posterior.
