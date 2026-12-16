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
