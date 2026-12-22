#!/usr/bin/env python3
"""Opt-in local preview supervisor. Never modifies the source checkout."""
import argparse
import fcntl
import json
import os
from pathlib import Path
import re
import shutil
import signal
import socket
import subprocess
import tempfile
import time
import urllib.request

BRANCH = "refs/heads/feature/operations-center-mvp"
PREVIEW_REF = "refs/cockpit/agent-preview"
REVISION = re.compile(r"[0-9a-f]{40}")
ORIGINS = {"https://github.com/lleitep3/aicockpit", "git@github.com:lleitep3/aicockpit", "ssh://git@github.com/lleitep3/aicockpit"}


def run(cwd, *args, capture=False):
    # The supervisor is a long-lived process, not a model consuming terminal
    # output. For parsed Git values use the original, unfiltered stdout.
    # RTK remains in use for human-facing test/build output.
    command = list(args) if capture else ["rtk", *args]
    print("Preview step: " + " ".join(args), flush=True)
    # The private supervisor uses 077, but existing test fixtures create
    # files with explicit 0755/0644 modes and expect those modes to survive.
    # Isolate the conventional test umask to the child process only.
    # Git, build, server and supervisor state keep the inherited mask.
    test_umask = 0o022 if args[:2] in (("go", "test"), ("node", "--test")) else -1
    return subprocess.run(command, cwd=cwd, check=True, text=True,
                          stdout=subprocess.PIPE if capture else None,
                          umask=test_umask).stdout


def health(port):
    try:
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(f"http://127.0.0.1:{port}/healthz", timeout=2) as response:
            value = json.load(response)
        if value.get("service") == "cockpit-agent" and value.get("status") == "ok":
            return value
    except (OSError, ValueError, AttributeError):
        pass
    return None


def port_free(port):
    with socket.socket() as probe:
        probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            probe.bind(("127.0.0.1", port))
            return True
        except OSError:
            return False


def matches(value, revision):
    return bool(value and value.get("revision") == revision)


def idle(value, revision):
    return matches(value, revision) and type(value.get("active_turns")) is int and value["active_turns"] == 0


class Supervisor:
    def __init__(self, source, directory, port, workspace="", no_open=False):
        self.source, self.directory, self.port = source, directory, port
        self.workspace, self.no_open = workspace, no_open
        self.process, self.running, self.opened = None, None, False
        self.good_file = directory / "last-good"
        self.bins = directory / "bin"
        self.bins.mkdir(mode=0o700, exist_ok=True)

    def last_good(self):
        if not self.good_file.exists():
            return None
        value = self.good_file.read_text().strip()
        if not REVISION.fullmatch(value) or not (self.bins / value).is_file():
            raise RuntimeError("Invalid last-good state; refusing to launch an unknown binary")
        return value

    def remember(self, revision):
        with tempfile.NamedTemporaryFile(mode="w", dir=self.directory, delete=False) as handle:
            handle.write(revision + "\n")
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(handle.name, self.good_file)

    def fetch(self):
        origin = run(self.source, "git", "remote", "get-url", "origin", capture=True).strip().removesuffix(".git")
        if origin not in ORIGINS:
            raise RuntimeError("Source origin is not the authorized AICockpit repository")
        run(self.source, "git", "fetch", "--no-tags", "origin", BRANCH + ":" + PREVIEW_REF)
        revision = run(self.source, "git", "rev-parse", PREVIEW_REF, capture=True).strip()
        if not REVISION.fullmatch(revision):
            raise RuntimeError("Invalid remote revision")
        return revision

    def build(self, revision, previous):
        if previous:
            run(self.source, "git", "merge-base", "--is-ancestor", previous, revision)
        parent = Path(tempfile.mkdtemp(prefix="candidate-", dir=self.directory))
        checkout = parent / "source"
        artifact = parent / "cockpit"
        added = False
        try:
            run(self.source, "git", "worktree", "add", "--detach", str(checkout), revision)
            added = True
            run(checkout, "go", "test", "./...")
            run(checkout, "go", "vet", "./...")
            tests = sorted(str(p) for p in (checkout / "internal/personalagent/web").glob("*.test.cjs"))
            if not tests:
                raise RuntimeError("Missing frontend tests")
            run(checkout, "node", "--test", *tests)
            run(checkout, "go", "build", "-ldflags", "-X github.com/lleitep3/aicockpit/internal/personalagent.agentBuildRevision=" + revision, "-o", str(artifact), ".")
            os.replace(artifact, self.bins / revision)
        finally:
            if artifact.exists():
                artifact.unlink()
            if added:
                try:
                    run(self.source, "git", "worktree", "remove", str(checkout))
                except subprocess.CalledProcessError:
                    print(f"Preserved modified candidate worktree: {checkout}", flush=True)
            try:
                parent.rmdir()
            except OSError:
                pass

    def stop(self):
        if self.process is None:
            return
        if self.process.poll() is None:
            self.process.terminate()
        try:
            self.process.wait(timeout=25)
        except subprocess.TimeoutExpired:
            raise RuntimeError("Cockpit did not stop gracefully; refusing to start another instance")
        self.process, self.running = None, None

    def start(self, revision):
        if not port_free(self.port):
            raise RuntimeError(f"Port {self.port} is occupied; no unrelated process was stopped")
        args = [str(self.bins / revision), "agent", "--no-open", "--port", str(self.port)]
        if self.workspace:
            args += ["--workspace", self.workspace]
        self.process = subprocess.Popen(args, cwd=self.source)
        self.running = revision
        for _ in range(30):
            if self.process.poll() is not None:
                break
            if matches(health(self.port), revision):
                print(f"Cockpit ready: {revision[:12]} at http://127.0.0.1:{self.port}/", flush=True)
                if not self.opened and not self.no_open:
                    self.opened = True
                    if shutil.which("xdg-open"):
                        try:
                            subprocess.Popen(["xdg-open", f"http://127.0.0.1:{self.port}/"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                        except OSError:
                            print("Browser could not open; use the address above", flush=True)
                return
            time.sleep(1)
        self.stop()
        raise RuntimeError("Candidate failed the local health check")

    def promote(self, revision, previous):
        if self.process is not None and self.process.poll() is None:
            if not idle(health(self.port), self.running):
                return False  # Defer while a recorded agent turn is active.
            self.stop()
        try:
            self.start(revision)
            self.remember(revision)
        except (OSError, RuntimeError):
            self.stop()
            if previous and previous != revision:
                print("Candidate rejected; restoring the last healthy binary", flush=True)
                self.start(previous)
            raise
        return True

    def loop(self, interval):
        previous = self.last_good()
        if previous:
            self.start(previous)
        else:
            print("First launch: no previous healthy binary. The browser opens only after tests, build and health check.", flush=True)
        attempted = None
        pending = None
        while True:
            try:
                if self.process is not None and self.process.poll() is not None:
                    self.stop()
                    if previous:
                        self.start(previous)
                revision = self.fetch()
                if revision != previous and revision != attempted:
                    attempted, pending = revision, None
                    self.build(revision, previous)
                    pending = revision
                if pending and self.promote(pending, previous):
                    previous, pending = pending, None
            except (OSError, RuntimeError, subprocess.CalledProcessError) as error:
                print(f"Preview update not promoted: {error}", flush=True)
                pending = None
                if previous is None:
                    raise RuntimeError("First launch failed: no healthy binary is available on port " + str(self.port) + ". Inspect the failed step above; do not wait for the browser.") from error
            time.sleep(interval)


def interrupt(_signum, _frame):
    raise KeyboardInterrupt


def main():
    signal.signal(signal.SIGTERM, interrupt)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, default=Path(__file__).resolve().parent.parent)
    parser.add_argument("--port", type=int, default=8090)
    parser.add_argument("--workspace", default="")
    parser.add_argument("--no-open", action="store_true")
    args = parser.parse_args()
    if not 1 <= args.port <= 65535:
        parser.error("a fixed port is required")
    for command in ("rtk", "git", "go", "node"):
        if not shutil.which(command):
            parser.error(f"required command missing: {command}")
    os.umask(0o077)
    directory = Path(os.environ.get("XDG_STATE_HOME", str(Path.home() / ".local/state"))) / "cockpit" / "agent-dev"
    directory.mkdir(parents=True, exist_ok=True, mode=0o700)
    with (directory / "supervisor.lock").open("a") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            parser.error("a preview supervisor is already running")
        if not port_free(args.port):
            parser.error("port occupied; stop the existing instance before the first supervisor launch")
        supervisor = Supervisor(args.source.resolve(), directory, args.port, args.workspace, args.no_open)
        try:
            supervisor.loop(30)
        except KeyboardInterrupt:
            pass
        except (OSError, RuntimeError, subprocess.CalledProcessError) as error:
            parser.exit(1, f"Cockpit preview unavailable: {error}\n")
        finally:
            supervisor.stop()


if __name__ == "__main__":
    main()
