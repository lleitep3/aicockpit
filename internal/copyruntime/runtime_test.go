package copyruntime

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixture() Config {
	return Config{ProjectID: "demo", Repo: "/workspace/repo", Image: "registry/codex@sha256:" + strings.Repeat("a", 64), Network: "cockpit-egress", Socket: "/var/run/docker.sock", Key: "fixture-key", Model: "codex-model"}
}
func TestConfigAndArguments(t *testing.T) {
	c := fixture()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	args := strings.Join(DockerArgs(c, "cockpit-copy-1", "/tmp/source", "/tmp/cid"), " ")
	for _, want := range []string{"--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--user=65532:65532", "target=/workspace,readonly", "--pull=never", "--network cockpit-egress", "--env OPENAI_API_KEY"} {
		if !strings.Contains(args, want) {
			t.Fatal(want)
		}
	}
	for _, bad := range []string{c.Key, c.Repo, "--privileged", "--network host", "/var/run/docker.sock,target="} {
		if strings.Contains(args, bad) {
			t.Fatal(bad)
		}
	}
	for _, change := range []func(*Config){func(x *Config) { x.Image = "codex:latest" }, func(x *Config) { x.Network = "host" }, func(x *Config) { x.Key = "" }, func(x *Config) { x.Repo = "relative" }} {
		bad := c
		change(&bad)
		if bad.Validate() == nil {
			t.Fatal("accepted unsafe configuration")
		}
	}
}
func tarFixture(t *testing.T, name string, kind byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	h := &tar.Header{Name: name, Typeflag: kind, Mode: 0644}
	if kind == tar.TypeReg {
		h.Size = 2
	}
	if err := w.WriteHeader(h); err != nil {
		t.Fatal(err)
	}
	if h.Size > 0 {
		_, _ = w.Write([]byte("ok"))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestSnapshot(t *testing.T) {
	root := t.TempDir()
	if err := ExtractSnapshot(bytes.NewReader(tarFixture(t, "src/main.go", tar.TypeReg)), root); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "src/main.go"))
	if err != nil || string(data) != "ok" {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		kind byte
	}{{"../escape", tar.TypeReg}, {"/absolute", tar.TypeReg}, {".git/config", tar.TypeReg}, {"link", tar.TypeSymlink}, {"hard", tar.TypeLink}} {
		if ExtractSnapshot(bytes.NewReader(tarFixture(t, tc.name, tc.kind)), t.TempDir()) == nil {
			t.Fatalf("accepted %s", tc.name)
		}
	}
}
func TestEvents(t *testing.T) {
	stream := "{\"type\":\"thread.started\",\"thread_id\":\"thread-1\"}\n{\"type\":\"item.completed\",\"item\":{\"type\":\"command_execution\",\"text\":\"sensitive\"}}\n{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":\"analysis\"}}\n{\"type\":\"turn.completed\"}\n"
	var text string
	r, err := ReadEvents(strings.NewReader(stream), func(s string) { text += s })
	if err != nil || r.Text != "analysis" || text != r.Text || r.ThreadID != "thread-1" {
		t.Fatalf("result=%+v err=%v", r, err)
	}
	for _, bad := range []string{"{}\n", "{\"type\":\"turn.failed\"}\n", "{\"type\":\"turn.completed\"}\n", "not json\n"} {
		if _, err := ReadEvents(strings.NewReader(bad), nil); err == nil {
			t.Fatal("accepted incomplete run")
		}
	}
	if !AnalysisStage("diagnosis") || AnalysisStage("delivery") {
		t.Fatal("unsafe stage scope")
	}
}

func TestRunWithSimulatedDocker(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(repo, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git: %s: %v", out, err)
		}
	}
	git("init", "-q")
	git("config", "user.name", "fixture")
	git("config", "user.email", "fixture@example.invalid")
	if err := os.WriteFile(filepath.Join(repo, "main.txt"), []byte("tracked"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "main.txt")
	git("commit", "-qm", "fixture")
	if err := os.WriteFile(filepath.Join(repo, "private.txt"), []byte("untracked"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	script := filepath.Join(bin, "docker")
	success := `#!/bin/sh
set -eu
snapshot=""
while [ "$#" -gt 0 ]; do
 case "$1" in
 --mount) shift; snapshot="${1#type=bind,source=}"; snapshot="${snapshot%,target=/workspace,readonly}";;
 esac
 shift
done
[ -f "$snapshot/main.txt" ] && [ ! -e "$snapshot/private.txt" ] && [ ! -e "$snapshot/.git" ]
[ "$OPENAI_API_KEY" = fixture-key ]
[ "$(cat)" = 'Analyze' ]
printf '%s\n' '{"type":"thread.started","thread_id":"real-fixture"}' '{"type":"item.completed","item":{"type":"agent_message","text":"analysis"}}' '{"type":"turn.completed"}'
`
	if err := os.WriteFile(script, []byte(success), 0700); err != nil {
		t.Fatal(err)
	}
	c := fixture()
	c.Repo = repo
	r, err := Run(context.Background(), c, "cockpit-copy-test", "Analyze", nil)
	if err != nil || r.Text != "analysis" || !commitID.MatchString(r.Commit) {
		t.Fatalf("run=%+v err=%v", r, err)
	}
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' '{\"type\":\"turn.failed\"}'\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), c, "cockpit-copy-test", "Analyze", nil); err == nil {
		t.Fatal("failure accepted")
	}
	if _, err := Run(context.Background(), c, "wrong-name", "Analyze", nil); err == nil {
		t.Fatal("bad name accepted")
	}
	c.Repo = filepath.Join(root, "missing")
	if _, err := Run(context.Background(), c, "cockpit-copy-test", "Analyze", nil); err == nil {
		t.Fatal("missing repo accepted")
	}
}

func TestEnvironment(t *testing.T) {
	t.Setenv("COCKPIT_COPY_PILOT_ENABLED", "0")
	if _, err := FromEnv(); err == nil {
		t.Fatal("enabled by default")
	}
	t.Setenv("COCKPIT_COPY_PILOT_ENABLED", "1")
	t.Setenv("COCKPIT_COPY_PILOT_PROJECT", "")
	if _, err := FromEnv(); err == nil {
		t.Fatal("missing configuration accepted")
	}
	c := fixture()
	for name, value := range map[string]string{"PROJECT": c.ProjectID, "REPO": c.Repo, "IMAGE": c.Image, "NETWORK": c.Network, "KEY": c.Key, "MODEL": c.Model, "SOCKET": ""} {
		t.Setenv("COCKPIT_COPY_PILOT_"+name, value)
	}
	if got, err := FromEnv(); err != nil || got.Socket != "/var/run/docker.sock" || got.ProjectID != c.ProjectID {
		t.Fatalf("env=%+v err=%v", got, err)
	}
}
func TestSnapshotFailures(t *testing.T) {
	root := t.TempDir()
	data := tarFixture(t, "dir/", tar.TypeDir)
	if err := ExtractSnapshot(bytes.NewReader(data), root); err != nil {
		t.Fatal(err)
	}
	data = tarFixture(t, "dir/a", tar.TypeReg)
	if err := ExtractSnapshot(bytes.NewReader(data), root); err != nil {
		t.Fatal(err)
	}
	if ExtractSnapshot(bytes.NewReader(data), root) == nil {
		t.Fatal("overwrote snapshot")
	}
	if ExtractSnapshot(bytes.NewReader([]byte("invalid tar")), root) == nil {
		t.Fatal("bad archive accepted")
	}
	if ExtractSnapshot(bytes.NewReader(data[:513]), t.TempDir()) == nil {
		t.Fatal("truncated file accepted")
	}
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	if err := w.WriteHeader(&tar.Header{Name: "large", Size: MaxSnapshotBytes + 1, Mode: 0644, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if ExtractSnapshot(bytes.NewReader(b.Bytes()), root) == nil {
		t.Fatal("oversized archive accepted")
	}
}
func TestEventLimits(t *testing.T) {
	event := func(s string) string {
		return `{"type":"item.completed","item":{"type":"agent_message","text":"` + s + `"}}` + "\n"
	}
	r, err := ReadEvents(strings.NewReader(event("one")+event("two")+`{"type":"turn.completed"}`+"\n"), nil)
	if err != nil || r.Text != "one\n\ntwo" {
		t.Fatal(err)
	}
	if _, err := ReadEvents(strings.NewReader(event(strings.Repeat("a", (256<<10)+1))), nil); err == nil {
		t.Fatal("oversized text accepted")
	}
	const limit = 256 << 10
	first := strings.Repeat("a", limit-3)
	for _, tc := range []struct {
		name, second string
		wantError    bool
	}{{"exact", "b", false}, {"separator overflow", "bc", true}} {
		t.Run(tc.name, func(t *testing.T) {
			var streamed strings.Builder
			got, err := ReadEvents(strings.NewReader(event(first)+event(tc.second)+`{"type":"turn.completed"}`+"\n"), func(text string) { streamed.WriteString(text) })
			if (err != nil) != tc.wantError || got.Text != streamed.String() || len(got.Text) > limit {
				t.Fatalf("err=%v result len=%d streamed len=%d", err, len(got.Text), streamed.Len())
			}
			if tc.wantError && got.Text != first || !tc.wantError && len(got.Text) != limit {
				t.Fatal("unexpected output boundary")
			}
		})
	}
	if _, err := ReadEvents(strings.NewReader(strings.Repeat("a", (1<<20)+1)), nil); err == nil {
		t.Fatal("oversized event accepted")
	}
}

func TestCleanupUsesOnlyConfirmedContainerID(t *testing.T) {
	id := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name     string
		cid      string
		writeCID bool
		failure  bool
		wantCall bool
	}{
		{name: "confirmed", cid: id, writeCID: true, wantCall: true},
		{name: "daemon failure", cid: id, writeCID: true, failure: true, wantCall: true},
		{name: "missing CID", failure: true},
		{name: "invalid CID", cid: "unverified-container", writeCID: true, failure: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			cidfile, called := filepath.Join(root, "cid"), filepath.Join(root, "called")
			if tc.writeCID {
				if err := os.WriteFile(cidfile, []byte(tc.cid), 0600); err != nil {
					t.Fatal(err)
				}
			}
			script := "#!/bin/sh\nprintf '%s' \"$*\" > \"$CALLED\"\n"
			if tc.failure {
				script += "exit 1\n"
			}
			if err := os.WriteFile(filepath.Join(root, "docker"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
			err := cleanupPilotContainer(fixture(), "cockpit-copy-test", cidfile, []string{"CALLED=" + called})
			if (err != nil) != tc.failure {
				t.Fatalf("cleanup error: %v", err)
			}
			if err != nil && !strings.Contains(err.Error(), "cockpit-copy-test") {
				t.Fatal("cleanup uncertainty omitted")
			}
			got, readErr := os.ReadFile(called)
			if tc.wantCall {
				want := "--host unix:///var/run/docker.sock rm -f " + id
				if readErr != nil || string(got) != want {
					t.Fatalf("cleanup args=%q err=%v", got, readErr)
				}
			} else if !os.IsNotExist(readErr) {
				t.Fatal("Docker invoked without verified identity")
			}
		})
	}
}

func TestRunRejectsInvalidRepositoryAndConfig(t *testing.T) {
	root := t.TempDir()
	c := fixture()
	c.Repo = root
	if _, err := Run(context.Background(), c, "cockpit-copy-test", "Analyze", nil); err == nil {
		t.Fatal("non-repository accepted")
	}
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git: %s: %v", out, err)
	}
	if _, err := Run(context.Background(), c, "cockpit-copy-test", "Analyze", nil); err == nil {
		t.Fatal("repository without HEAD accepted")
	}
	c.Image = "unpinned:latest"
	if _, err := Run(context.Background(), c, "cockpit-copy-test", "Analyze", nil); err == nil {
		t.Fatal("invalid config accepted")
	}
}
