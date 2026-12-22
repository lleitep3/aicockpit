# Command: `cockpit agent`

Start the official local Cockpit Personal Agent interface.

## Usage

```bash
cockpit agent
cockpit agent --workspace ~/projects/my-repo
cockpit agent --port 43123
cockpit agent --desktop
cockpit agent --watch --source ~/projects/aicockpit
```

## Runtime contract

`cockpit agent` is the canonical entrypoint for the Cockpit assistant. It
creates a `personalagent.Service`, a provider registry and a loopback HTTP
handler. The web interface and Electron shell both use this same runtime; the
desktop is only a presentation shell.

The runtime owns:

- persistent conversations and projects;
- provider/model catalogs and routing rules;
- normalized turn events and streaming;
- provider adapters for supported local CLIs;
- structured Cockpit tools;
- approval gates for proposed actions;
- audit records, cancellation and shutdown;
- an isolated assistant workspace.

The service binds only to `127.0.0.1`. The API uses a per-process session token,
host validation and origin checks for mutations. Provider authentication stays
with the provider CLI; the browser does not receive provider credentials.

## Flags

| Flag | Description |
|---|---|
| `--workspace` | Workspace available to the agent. Defaults to `~/.cockpit/workspace`. |
| `--port` | Loopback TCP port (default 8090). `0` selects an available port outside watch mode. |
| `--desktop` | Open the Electron shell backed by the same Personal Agent runtime. |
| `--no-open` | Do not open the default browser. |
| `--watch` | Opt-in local development supervisor; uses a fixed port and an authorized checkout. |
| `--source` | Source checkout for watch or desktop mode. An explicit checkout overrides the desktop environment path. |

When `--desktop` is used from a source checkout, run `npm ci` in
`internal/personalagent/desktop`. When using an installed binary, set
`COCKPIT_PERSONAL_AGENT_DESKTOP_DIR` to the directory containing the Electron
shell. The CLI does not assume a developer-specific filesystem path.

## Relationship with `cockpit ask`

`cockpit ask` is the one-shot compatibility command. It is useful for scripts
and simple worker calls, but it is not a second assistant implementation.
Interactive work, tools, approvals, routing and persistent sessions belong to
`cockpit agent` and `internal/personalagent`.
