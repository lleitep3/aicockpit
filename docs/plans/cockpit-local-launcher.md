# Cockpit local launcher and MVP preview supervisor

## Normal launch

After installing a validated binary from this branch, `cockpit agent` (alias `cockpit agente`) starts the local service at http://127.0.0.1:8090 and opens the default browser. A healthy existing Cockpit on that port is reopened. Use `--no-open` for headless mode, or `--port 0` for an ephemeral port. `cockpit agent --desktop --source /path/to/checkout` uses the existing Electron application with npm dependencies installed, building from the chosen checkout. It does not also open the default browser.

## Local development

The opt-in Linux preview supervisor is launched once from the MVP checkout with `rtk python3 scripts/agent-dev.py`, or with the new CLI using `cockpit agent --watch --source /path/to/checkout`. It remains a foreground service until stopped. It does not install a daemon, overwrite the installed Cockpit CLI, or access production. It inherits the user's explicitly configured environment, including any required DEV transcription settings.

Every 30 seconds (after any current build finishes), fetch the authorized GitHub origin and MVP branch into a private ref. Build and run the full Go test suite, go vet, and frontend tests in a temporary detached worktree. Promote only after those commands pass, the current recorded turn count is zero, and the candidate health endpoint reports its exact SHA. A failed build leaves the old process running. A failed health check restores the last healthy binary if available. Never kill a process not launched by this supervisor. Store preview binaries and the last-good pointer under XDG_STATE_HOME/cockpit/agent-dev. The source checkout and conversation data are preserved. Modified candidate worktrees are retained for inspection. If the first build fails, there is no last-good binary to restore.

Browser pages poll the local revision and reload when idle; pending message drafts, attachments, recording, and active turns prevent automatic refresh. The idle check before graceful shutdown is best-effort, not an atomic drain protocol. Existing active browser drafts do not prevent a backend restart. This supervisor is not an autonomous production deployment tool. The repository's merge and coverage gates remain separate. No changes to main.

## Validation

Five isolated Python tests passed with real Git and simulated process operations. Test command: `rtk python3 -m unittest discover -s scripts -p test_agent_dev.py`. Full Go 1.26 build and test, actual browser/desktop startup and supervisor operation on the local machine remain unverified. Requires Linux, Python 3.9+, Git, Go per go.mod, Node, RTK and authorized repository access. The user must start the supervisor once; publishing a Git commit alone cannot start a process on their computer.

## First-launch diagnostics

Launch the supervisor itself unbuffered (`python3 -u scripts/agent-dev.py`); it uses RTK for build/test commands but requires unfiltered Git output for machine-readable identity/revision checks. It prints each stage. If the first launch fails and there is no last-good binary, it now exits nonzero with the failed step instead of silently waiting with the port closed. Later failed candidates preserve the previous healthy version. This change does not bypass validation gates. Local Go build/CI and actual startup remain unverified. The exact user's failure still requires the local terminal output.

## Test permissions regression

The first local run on 16/12/2026 reported 2025 Go tests passing, two failing and eight skipped. TestCopyDirectory_NestedDirs and TestCopyFile_PreservesPermissions failed because the supervisor's process-wide umask 077 was inherited by the test runner, masking 0755 fixtures to 0700. Run only Go/Node test subprocesses with the conventional 022 umask via subprocess.run(umask=...), preserving the private supervisor mask for Git, build and server operations. Candidate parent directories remain private. No test is skipped or weakened. Eight Python supervisor tests passed under umask 077 in the isolated Linux environment, including real child file creation using simulated Go/Node commands, real Git worktree cleanup, and failure/rollback paths. Full Go 1.26 suite and local health check still need to pass on the target machine.
