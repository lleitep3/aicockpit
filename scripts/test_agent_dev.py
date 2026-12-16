import importlib.util
import os
import stat
import sys
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("agent_dev", Path(__file__).with_name("agent-dev.py"))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class SupervisorTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.directory = Path(self.tmp.name)
        self.source = self.directory / "repository"
        self.source.mkdir()
        self.supervisor = module.Supervisor(self.source, self.directory, 8090, no_open=True)
        self.old = "a" * 40
        self.new = "b" * 40

    def tearDown(self):
        self.tmp.cleanup()

    def test_last_good_is_persisted_and_checked(self):
        self.assertIsNone(self.supervisor.last_good())
        (self.supervisor.bins / self.old).touch()
        self.supervisor.remember(self.old)
        self.assertEqual(self.supervisor.last_good(), self.old)
        self.supervisor.good_file.write_text("../../other")
        with self.assertRaises(RuntimeError):
            self.supervisor.last_good()

    def test_defers_when_busy_or_unreachable(self):
        self.supervisor.process = unittest.mock.Mock()
        self.supervisor.process.poll.return_value = None
        self.supervisor.running = self.old
        for health in (None, {"revision": self.old, "active_turns": 1}, {"revision": self.new, "active_turns": 0}):
            with patch.object(module, "health", return_value=health), patch.object(self.supervisor, "stop") as stop:
                self.assertFalse(self.supervisor.promote(self.new, self.old))
                stop.assert_not_called()

    def test_health_failure_restores_previous(self):
        with patch.object(self.supervisor, "start", side_effect=[RuntimeError("health failed"), None]) as start, patch.object(self.supervisor, "stop"):
            with self.assertRaises(RuntimeError):
                self.supervisor.promote(self.new, self.old)
            self.assertEqual([call.args[0] for call in start.call_args_list], [self.new, self.old])
        self.assertIsNone(self.supervisor.last_good())

    def test_unrelated_origin_is_rejected_before_fetch(self):
        with patch.object(module, "run", return_value="https://example.invalid/other") as run:
            with self.assertRaises(RuntimeError):
                self.supervisor.fetch()
            self.assertEqual(run.call_count, 1)

    def test_build_failure_preserves_real_source_and_last_good(self):
        def git(*args):
            return subprocess.check_output(["git", "-C", str(self.source), *args], text=True).strip()
        git("init", "-q")
        git("config", "user.name", "Test")
        git("config", "user.email", "test@example.invalid")
        (self.source / "tracked").write_text("old")
        git("add", "tracked")
        git("commit", "-qm", "old")
        revision = git("rev-parse", "HEAD")
        (self.source / "tracked").write_text("uncommitted")
        (self.supervisor.bins / self.old).touch()
        self.supervisor.remember(self.old)
        def run(cwd, *args, capture=False):
            if args[0] == "git":
                return subprocess.run(args, cwd=cwd, check=True, text=True, capture_output=capture).stdout
            raise subprocess.CalledProcessError(1, args)
        with patch.object(module, "run", side_effect=run):
            with self.assertRaises(subprocess.CalledProcessError):
                self.supervisor.build(revision, None)
        self.assertEqual((self.source / "tracked").read_text(), "uncommitted")
        self.assertEqual(self.supervisor.last_good(), self.old)
        self.assertFalse((self.supervisor.bins / revision).exists())
        self.assertEqual(len(list(self.directory.glob("candidate-*"))), 0)

    def test_first_launch_failure_exits_instead_of_waiting(self):
        with patch.object(self.supervisor, "fetch", return_value=self.new), patch.object(self.supervisor, "build", side_effect=subprocess.CalledProcessError(1, ["go", "test"])), patch.object(module.time, "sleep") as sleep:
            with self.assertRaisesRegex(RuntimeError, "First launch failed"):
                self.supervisor.loop(30)
            sleep.assert_not_called()

    def test_machine_readable_git_output_not_filtered(self):
        with patch.object(module.subprocess, "run") as run:
            run.return_value.stdout = self.new + "\n"
            self.assertEqual(module.run(self.source, "git", "rev-parse", "HEAD", capture=True), self.new + "\n")
            self.assertEqual(run.call_args.args[0], ["git", "rev-parse", "HEAD"])
            self.assertEqual(run.call_args.kwargs["umask"], -1)
            module.run(self.source, "go", "test", "./...")
            self.assertEqual(run.call_args.args[0], ["rtk", "go", "test", "./..."])
            self.assertEqual(run.call_args.kwargs["umask"], 0o022)
            module.run(self.source, "go", "build", ".")
            self.assertEqual(run.call_args.kwargs["umask"], -1)

    def test_test_subprocess_umask_does_not_leak_to_supervisor(self):
        tools = self.directory / "tools"
        tools.mkdir(mode=0o700)
        rtk = tools / "rtk"
        rtk.write_text('#!/bin/sh\nexec "$@"\n')
        rtk.chmod(0o700)
        # Reproduce the Go permission fixtures with real child file creation.
        for name in ("go", "node"):
            tool = tools / name
            tool.write_text(f"#!{sys.executable}\nimport os, sys\nfd = os.open(sys.argv[-1], os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o755)\nos.close(fd)\n")
            tool.chmod(0o700)
        previous = os.umask(0o077)
        try:
            with patch.dict(os.environ, {"PATH": str(tools) + os.pathsep + os.environ.get("PATH", "")}):
                module.run(self.source, "go", "test", "go-test-mode")
                module.run(self.source, "node", "--test", "node-test-mode")
                module.run(self.source, "go", "build", "build-mode")
            fd = os.open(self.source / "private-mode", os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o755)
            os.close(fd)
            for name in ("go-test-mode", "node-test-mode"):
                self.assertEqual(stat.S_IMODE((self.source / name).stat().st_mode), 0o755)
            for name in ("build-mode", "private-mode"):
                self.assertEqual(stat.S_IMODE((self.source / name).stat().st_mode), 0o700)
        finally:
            os.umask(previous)


if __name__ == "__main__":
    unittest.main()
