---
title: Copy — operação e supervisão do Cockpit
description: Contratos iniciais do agente nativo.
tags: [cockpit, copy, orchestration, state-management]
context: aicockpit
---

Copy é o agente supervisor do Operations Center. Seu manifesto e instruções são assets nativos. O runtime transmite as instruções pelo campo developerInstructions do Codex, não como mensagem do usuário. Sessões são identificadas pelo agent_id e agent_version. O estado da conversa é separado da tarefa.

O Project Manager guarda projetos e tarefas em documentos Markdown com frontmatter YAML. O Personal Agent guarda conversas e turnos. As ferramentas get_cockpit_state, list_tasks, get_task, list_sessions, get_agent_session, read_copy_history, read_conversation e search_knowledge consultam esses componentes. O estado de workflow e o despacho Docker ainda não estão integrados. Não inferir execução a partir de um plano.

O catálogo inicial versionado inclui feature, bugfix (com monitoramento e encerramento), code-review e deploy-dev. list_workflows consulta o catálogo; create_demand grava o plano no item canônico do Project Manager; request_workflow_start registra uma solicitação bloqueada por runtime. Os estágios e responsáveis previstos não são execuções. Não afirmar progresso sem sessões e evidências vinculadas.
