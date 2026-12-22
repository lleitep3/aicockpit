# Operations Center — first vertical slice

Reference: intent and UX approval in PR #299.

This branch changes the default Personal Agent interface into the native Operations Center, while retaining the previous conversation UI via “Conversas e configuração” or `/?view=chat`.

- The project board is read from the existing canonical Project Manager (additional read-only task projection in the existing project API).
- Session lists and details use the existing conversation API; the assistant panel reuses the actual existing assistant, including its current approval controls.
- Status counts describe persisted board tasks and recorded turn states. There is no fabricated workflow progress or task-to-session association. Agent and workflow templates are clearly marked as proposed/not executable.
- The workspaces view is configuration only. It is not an inventory of Git worktrees or Docker containers.
- Post-deploy monitoring appears in the proposed bug-fix workflow, not as a running monitoring service.
- No existing conversation or project files are deleted or migrated by this UI change.

Next: reconcile the task/run/session identities, workflow gates and native Docker runtime; inspect latest halppme/agents checkout and reconcile existing agents/workflows. Expand the assistant's typed tools to create and supervise tasks only after authorization and durable state are implemented.

Validation: pure model assertions executed during preparation. Full Go 1.26+, coverage, lint and browser/desktop tests pending on an authorized checkout; do not merge before the repository gates pass.

Commands:
```sh
rtk go test ./...
rtk node --test internal/personalagent/web/*.test.cjs
rtk make lint
rtk go run . agent
```
