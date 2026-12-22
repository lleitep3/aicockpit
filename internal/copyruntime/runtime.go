// Package copyruntime runs a single read-only analysis stage in Docker.
package copyruntime

import (
	"archive/tar"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const MaxSnapshotBytes = 100 << 20
const MaxSnapshotFiles = 20000

var digestImage = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/:-]*@sha256:[a-f0-9]{64}$`)
var safeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,79}$`)
var commitID = regexp.MustCompile(`^[a-f0-9]{40}([a-f0-9]{24})?$`)
var containerID = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Config struct {
	ProjectID string
	Repo      string
	Image     string
	Network   string
	Socket    string
	Key       string
	Model     string
}

func FromEnv() (Config, error) {
	if os.Getenv("COCKPIT_COPY_PILOT_ENABLED") != "1" {
		return Config{}, errors.New("piloto Docker não habilitado")
	}
	c := Config{ProjectID: os.Getenv("COCKPIT_COPY_PILOT_PROJECT"), Repo: os.Getenv("COCKPIT_COPY_PILOT_REPO"), Image: os.Getenv("COCKPIT_COPY_PILOT_IMAGE"), Network: os.Getenv("COCKPIT_COPY_PILOT_NETWORK"), Socket: os.Getenv("COCKPIT_COPY_PILOT_SOCKET"), Key: os.Getenv("COCKPIT_COPY_PILOT_KEY"), Model: os.Getenv("COCKPIT_COPY_PILOT_MODEL")}
	if c.Socket == "" {
		c.Socket = "/var/run/docker.sock"
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func (c Config) Validate() error {
	if !safeName.MatchString(c.ProjectID) || !filepath.IsAbs(c.Repo) || !filepath.IsAbs(c.Socket) || strings.ContainsAny(c.Repo+c.Socket, ",\r\n") {
		return errors.New("configuração inválida de projeto/repositório/socket do piloto")
	}
	if !digestImage.MatchString(c.Image) {
		return errors.New("imagem Docker do piloto deve estar fixada por digest sha256")
	}
	if !safeName.MatchString(c.Network) || c.Network == "host" || c.Network == "none" || c.Network == "bridge" || c.Network == "default" {
		return errors.New("configure uma rede Docker dedicada com política de saída")
	}
	if !safeName.MatchString(c.Model) || strings.TrimSpace(c.Key) == "" || strings.ContainsAny(c.Key, "\r\n") {
		return errors.New("configure modelo e credencial OpenAI dedicada ao piloto")
	}
	return nil
}

func AnalysisStage(id string) bool { return id == "inception" || id == "diagnosis" || id == "context" }

// A snapshot is a fresh directory owned by the runtime, containing only the
// explicitly selected Git commit. Never mount the host checkout or .git.
func ExtractSnapshot(reader io.Reader, root string) error {
	tr := tar.NewReader(reader)
	var total int64
	count := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue // Git archive records the commit in a global PAX header.
		}
		count++
		if count > MaxSnapshotFiles || h.Size < 0 || h.Size > MaxSnapshotBytes-total {
			return errors.New("snapshot excede limite")
		}
		name := filepath.FromSlash(h.Name)
		if !filepath.IsLocal(name) || filepath.Clean(name) == "." {
			return errors.New("caminho inseguro no snapshot")
		}
		for _, part := range strings.Split(filepath.Clean(name), string(filepath.Separator)) {
			if strings.EqualFold(part, ".git") {
				return errors.New("metadados Git não permitidos")
			}
		}
		path := filepath.Join(root, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			total += h.Size
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return err
			}
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
			if err != nil {
				return err
			}
			_, copyErr := io.CopyN(f, tr, h.Size)
			closeErr := f.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		default:
			return errors.New("snapshot contém link ou tipo de arquivo não permitido")
		}
	}
}

func DockerArgs(c Config, name, snapshot, cidfile string) []string {
	return []string{"--host", "unix://" + c.Socket, "run", "--rm", "--name", name, "--label", "cockpit.copy.pilot=" + name, "--cidfile", cidfile, "--pull=never", "--init", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=128", "--memory=1g", "--cpus=1", "--user=65532:65532", "--network", c.Network, "--tmpfs", "/tmp:rw,nosuid,nodev,size=128m,mode=1777", "--mount", "type=bind,source=" + snapshot + ",target=/workspace,readonly", "--workdir", "/workspace", "--env", "HOME=/tmp", "--env", "CODEX_HOME=/tmp/.codex", "--env", "OPENAI_API_KEY", "-i", "--entrypoint", "timeout", c.Image, "--signal=TERM", "--kill-after=5s", "600s", "codex", "--ask-for-approval", "never", "exec", "--json", "--sandbox", "read-only", "--skip-git-repo-check", "--model", c.Model, "-"}
}

type Result struct{ Text, ThreadID, Commit string }

// Parse only final assistant messages and thread/turn metadata; never persist
// raw command output, environment variables or arbitrary provider events.
func ReadEvents(r io.Reader, onText func(string)) (Result, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var result Result
	completed := false
	for scanner.Scan() {
		var event struct {
			Type     string `json:"type"`
			ThreadID string `json:"thread_id"`
			Item     struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"item"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return result, errors.New("evento Codex inválido")
		}
		switch event.Type {
		case "thread.started":
			result.ThreadID = event.ThreadID
		case "item.completed":
			if event.Item.Type == "agent_message" && event.Item.Text != "" {
				text := event.Item.Text
				if len(result.Text)+len(text) > 256<<10 {
					return result, errors.New("resposta do agente excede limite")
				}
				if result.Text != "" {
					text = "\n\n" + text
				}
				result.Text += text
				if onText != nil {
					onText(text)
				}
			}
		case "turn.completed":
			completed = true
		case "turn.failed", "error":
			return result, errors.New("Codex reportou falha de execução")
		}
	}
	if err := scanner.Err(); err != nil {
		return result, err
	}
	if !completed || strings.TrimSpace(result.Text) == "" {
		return result, errors.New("execução sem conclusão e entregável confirmados")
	}
	return result, nil
}

// Run executes one bounded analysis job. The dedicated key is not a Cockpit
// vault, AWS credential, or the user's global Codex home. A local operator
// must configure an egress-restricted network and a trusted pinned image.
func Run(parent context.Context, c Config, name, prompt string, onText func(string)) (Result, error) {
	if err := c.Validate(); err != nil {
		return Result{}, err
	}
	if !safeName.MatchString(name) || !strings.HasPrefix(name, "cockpit-copy-") {
		return Result{}, errors.New("identidade de container inválida")
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
	defer cancel()
	repo, err := filepath.EvalSymlinks(c.Repo)
	if err != nil {
		return Result{}, err
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0"}
	git := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...)
		cmd.Env = env
		return cmd
	}
	top, err := git("rev-parse", "--show-toplevel").Output()
	if err != nil || filepath.Clean(strings.TrimSpace(string(top))) != repo {
		return Result{}, errors.New("o piloto exige a raiz do repositório Git autorizado")
	}
	head, err := git("rev-parse", "--verify", "HEAD").Output()
	if err != nil {
		return Result{}, errors.New("repositório Git do piloto indisponível")
	}
	commit := strings.TrimSpace(string(head))
	if !commitID.MatchString(commit) {
		return Result{}, errors.New("commit Git inválido")
	}
	dir, err := os.MkdirTemp("", "cockpit-copy-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(dir)
	snapshot := filepath.Join(dir, "source")
	if err := os.Mkdir(snapshot, 0755); err != nil {
		return Result{}, err
	}
	archive := git("archive", "--format=tar", commit)
	pipe, err := archive.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	if err = archive.Start(); err != nil {
		return Result{}, err
	}
	extractErr := ExtractSnapshot(pipe, snapshot)
	if extractErr != nil {
		_ = pipe.Close()
		_ = archive.Process.Kill()
	}
	waitErr := archive.Wait()
	if extractErr != nil {
		return Result{}, extractErr
	}
	if waitErr != nil {
		return Result{}, errors.New("falha no snapshot Git")
	}
	cidfile := filepath.Join(dir, "container.id")
	cmd := exec.CommandContext(ctx, "docker", DockerArgs(c, name, snapshot, cidfile)...)
	cmd.Env = append(env, "OPENAI_API_KEY="+c.Key)
	cmd.Stdin = strings.NewReader(prompt)
	output, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	if err := cmd.Start(); err != nil {
		return Result{}, errors.New("Docker indisponível")
	}
	result, readErr := ReadEvents(output, onText)
	if readErr != nil {
		_ = output.Close()
		_ = cmd.Process.Kill()
	}
	waitErr = cmd.Wait()
	result.Commit = commit
	// Docker CLI cancellation does not guarantee container termination. Remove
	// only the exact ID created by this run, with a fresh cleanup deadline.
	var cleanupErr error
	if waitErr != nil || readErr != nil {
		cleanupErr = cleanupPilotContainer(c, name, cidfile, env)
	}
	if ctx.Err() != nil {
		return result, errors.Join(ctx.Err(), cleanupErr)
	}
	if readErr != nil {
		return result, errors.Join(readErr, cleanupErr)
	}
	if waitErr != nil {
		return result, errors.Join(fmt.Errorf("processo Docker/Codex falhou: %w", waitErr), cleanupErr)
	}
	return result, nil
}

// On an unsuccessful run a missing or invalid cidfile is not evidence of
// cleanup. Never attempt to remove a container by name or an unverified ID.
func cleanupPilotContainer(c Config, name, cidfile string, env []string) error {
	raw, err := os.ReadFile(cidfile)
	id := strings.TrimSpace(string(raw))
	if err != nil || !containerID.MatchString(id) {
		return errors.New("não foi possível confirmar a identidade ou remoção do container de piloto: " + name)
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	cleanup := exec.CommandContext(ctx, "docker", "--host", "unix://"+c.Socket, "rm", "-f", id)
	cleanup.Env = env
	if err := cleanup.Run(); err != nil {
		// --rm may have already removed it. Do not claim cleanup when
		// the daemon could not confirm removal.
		return errors.New("confirme a remoção do container de piloto: " + name)
	}
	return nil
}
