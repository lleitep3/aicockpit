package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/lleitep3/aicockpit/internal/config"
	"github.com/lleitep3/aicockpit/internal/personalagent"
	"github.com/spf13/cobra"
)

func NewAgentCommand() *cobra.Command {
	var workspace string
	var port int
	var desktop, noOpen, watch bool
	var source string
	command := &cobra.Command{
		Use:     "agent",
		Aliases: []string{"agente"},
		Short:   "Start the local Cockpit Personal Agent interface",
		Long: `Start the local Cockpit agent interface. The service binds only to 127.0.0.1.
Conversations are stored under ~/.cockpit/conversations. The workspace defaults
to ~/.cockpit/workspace; pass --workspace to select another directory.
The default browser opens automatically. Use --no-open for headless servers.
Pass --desktop to open the existing Electron desktop window, or --watch
for the local development supervisor (from an authorized source checkout).`,
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, args []string) error {
			if port < 0 || port > 65535 {
				return fmt.Errorf("port must be between 0 and 65535")
			}
			if desktop && watch {
				return errors.New("--desktop and --watch are separate launch modes")
			}
			if watch {
				return runAgentWatch(command.Context(), source, port, workspace, noOpen)
			}
			if desktop {
				desktopSource := source
				if !command.Flags().Changed("source") {
					desktopSource = ""
				}
				return runAgentDesktop(command.Context(), desktopSource, port, workspace)
			}
			workspace = resolveAgentWorkspace(workspace)
			return runAgentServer(command.Context(), command, workspace, port)
		},
	}
	command.Flags().StringVar(&workspace, "workspace", "", "Workspace directory available to the agent (default: ~/.cockpit/workspace)")
	command.Flags().IntVar(&port, "port", 8090, "Loopback TCP port (0 selects an available port)")
	command.Flags().BoolVar(&desktop, "desktop", false, "Open the Cockpit Personal Agent inside the Electron desktop shell")
	command.Flags().BoolVar(&noOpen, "no-open", false, "Do not open a browser")
	command.Flags().BoolVar(&watch, "watch", false, "Build, test and reload the authorized MVP branch locally")
	command.Flags().StringVar(&source, "source", ".", "Source checkout for --watch or --desktop")
	return command
}

func runAgentDesktop(ctx context.Context, source string, port int, workspace string) error {
	desktopDir, err := resolvePersonalAgentDesktopDir(source)
	if err != nil {
		return err
	}
	electronBin := filepath.Join(desktopDir, "node_modules", ".bin", "electron")
	if _, err := os.Stat(electronBin); err != nil {
		return fmt.Errorf("Electron binary not found at %s (run npm ci in %s or set COCKPIT_PERSONAL_AGENT_DESKTOP_DIR)", electronBin, desktopDir)
	}
	cmd := exec.CommandContext(ctx, "npm", "start")
	cmd.Dir = desktopDir
	cmd.Env = append(os.Environ(), "COCKPIT_AGENT_PORT="+strconv.Itoa(port), "COCKPIT_AGENT_WORKSPACE="+resolveAgentWorkspace(workspace))
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	return cmd.Run()
}

func runAgentWatch(ctx context.Context, source string, port int, workspace string, noOpen bool) error {
	if port == 0 {
		return errors.New("--watch requires a fixed port")
	}
	root, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	script := filepath.Join(root, "scripts", "agent-dev.py")
	if _, err := os.Stat(script); err != nil {
		return fmt.Errorf("development supervisor not found in %s; use --source with the MVP checkout", root)
	}
	args := []string{script, "--source", root, "--port", strconv.Itoa(port)}
	if workspace != "" {
		args = append(args, "--workspace", workspace)
	}
	if noOpen {
		args = append(args, "--no-open")
	}
	cmd := exec.CommandContext(ctx, "python3", args...)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	return cmd.Run()
}

func personalAgentDesktopDir() string {
	if configured := os.Getenv("COCKPIT_PERSONAL_AGENT_DESKTOP_DIR"); configured != "" {
		return configured
	}
	return filepath.Join("internal", "personalagent", "desktop")
}

// An explicit checkout takes precedence over the environment override. Without
// --source, preserve the desktop directory configuration from main.
func resolvePersonalAgentDesktopDir(source string) (string, error) {
	if source == "" {
		return filepath.Abs(personalAgentDesktopDir())
	}
	return filepath.Abs(filepath.Join(source, "internal", "personalagent", "desktop"))
}

func resolveAgentWorkspace(workspace string) string {
	if workspace != "" {
		return workspace
	}
	return filepath.Join(config.GetCockpitDir(), "workspace")
}

func runAgentServer(parent context.Context, command *cobra.Command, workspace string, port int) error {
	noOpen, _ := command.Flags().GetBool("no-open")
	if port != 0 && !noOpen && existingAgent(port) {
		address := "http://127.0.0.1:" + strconv.Itoa(port)
		_, _ = fmt.Fprintf(command.OutOrStdout(), "Open: %s\n", address)
		return launchAgentBrowser(address)
	}
	// Bind first: an occupied port must not trigger recovery on shared conversations.
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return fmt.Errorf("listen on loopback: %w", err)
	}
	defer listener.Close()
	store, err := personalagent.NewStore(filepath.Join(config.GetCockpitDir(), "conversations"))
	if err != nil {
		return err
	}
	service, err := personalagent.NewService(store, personalagent.NewProviderRegistry(), workspace)
	if err != nil {
		return err
	}
	token, err := personalagent.NewID("session_")
	if err != nil {
		return err
	}
	host := listener.Addr().String()
	server := &http.Server{
		Handler:           personalagent.NewHTTPHandler(service, token, host),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan struct{})
	var shutdownErr error
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		httpCtx, cancelHTTP := context.WithTimeout(context.Background(), 5*time.Second)
		httpErr := server.Shutdown(httpCtx)
		cancelHTTP()
		serviceCtx, cancelService := context.WithTimeout(context.Background(), 8*time.Second)
		serviceErr := service.Shutdown(serviceCtx)
		cancelService()
		shutdownErr = errors.Join(httpErr, serviceErr)
	}()
	_, _ = fmt.Fprintf(command.OutOrStdout(), "Cockpit Personal Agent\nWorkspace: %s\nOpen: http://%s\nPress Ctrl+C to stop.\n", service.Workspace(), host)
	if !noOpen {
		go func() {
			if err := launchAgentBrowser("http://" + host); err != nil {
				_, _ = fmt.Fprintf(command.ErrOrStderr(), "Browser launch unavailable: %v\n", err)
			}
		}()
	}
	serveErr := server.Serve(listener)
	if !errors.Is(serveErr, http.ErrServerClosed) {
		stop()
	}
	<-shutdownDone
	if shutdownErr != nil {
		return fmt.Errorf("shutdown local agent: %w", shutdownErr)
	}
	if errors.Is(serveErr, http.ErrServerClosed) {
		return nil
	}
	return serveErr
}
