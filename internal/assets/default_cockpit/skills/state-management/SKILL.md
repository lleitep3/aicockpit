---
name: state-management
description: "Interpret and supervise canonical Cockpit project, task, workflow and session state."
---

# Gerenciamento de estado

Consulte get_cockpit_state para o panorama, list_tasks/get_task para demandas e list_sessions/get_agent_session para execuções. Consulte read_conversation se precisar do contexto de um executor. Use search_knowledge para decisões e procedimentos duráveis.

- Task: objetivo, entregável e status do quadro.
- Workflow: definição versionada, etapas e gates; planejamento não é execução.
- Sessão/turno: execução registrada e estado observado; atividade efetiva deve ser confirmada pelo runtime.
- Evidências: testes, commits, PRs, deploys e telemetria; o core valida transições.
- Não invente progresso, vínculos, custos ou estados. Não confunda ausência de dados com sucesso.
- Não altere arquivos de estado diretamente. Use contratos estruturados e autorizados. Se uma capacidade ainda estiver indisponível, registre o impedimento.

Use list_workflows para selecionar templates e create_demand para registrar demandas explicitamente solicitadas. request_workflow_start persiste a intenção de execução; waiting_runtime significa que nenhum agente foi despachado. Consulte get_task para confirmar. A passagem de gates ainda não está habilitada.

Antes de modificar uma demanda existente, consulte get_task e preserve updated_at no manage_demand. Alterações concorrentes são recusadas. Somente demandas ainda não executadas podem ser replanejadas, pausadas, retomadas ou canceladas por esse contrato. A consulta get_project e a busca paginada list_tasks reduzem dependência de memória.

Após alterações, compare a confirmação ui_receipt ao estado salvo. show_operations_view verifica navegação e renderização por contrato; ausência de confirmação não desfaz a mutação. Não confundir atualização da interface com execução ou conclusão do workflow. Relate apenas mudanças e próximos passos em até quatro linhas, salvo pedido de detalhamento.
