package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"time"
)

func agentBrowserCommand(platform, address string) (string, []string, error) {
	switch platform {
	case "linux":
		return "xdg-open", []string{address}, nil
	case "darwin":
		return "open", []string{address}, nil
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", address}, nil
	default:
		return "", nil, fmt.Errorf("unsupported browser platform: %s", platform)
	}
}

func launchAgentBrowser(address string) error {
	name, args, err := agentBrowserCommand(runtime.GOOS, address)
	if err != nil {
		return err
	}
	command := exec.Command(name, args...)
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }()
	return nil
}

func existingAgent(port int) bool {
	client := http.Client{Timeout: time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/healthz")
	if err != nil {
		return false
	}
	defer response.Body.Close()
	var status struct {
		Service string `json:"service"`
		Status  string `json:"status"`
	}
	return response.StatusCode == http.StatusOK && json.NewDecoder(response.Body).Decode(&status) == nil && status.Service == "cockpit-agent" && status.Status == "ok"
}
