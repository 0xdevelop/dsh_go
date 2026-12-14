package dg_ability_dsh

import (
	"bufio"
	"context"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/0xdevelop/dsh_go/dg_config"
)

func TestDGEmbeddedRuntimeWeb(t *testing.T) {
	manager, err := dgNewManager(&dg_config.DGDshConfig{
		Enabled:       true,
		ListenAddress: "127.0.0.1",
		Port:          17006,
		DataRoot:      t.TempDir(),
		WorkspaceRoot: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	commandName, commandArguments, embedded, err := manager.dgEmbeddedRuntimeCommand()
	if err != nil {
		t.Fatal(err)
	}
	if !embedded {
		t.Skip("build.sh has not generated the embedded DSH runtime archive")
	}

	workspace := t.TempDir()
	commandArguments = append(commandArguments, "web", "--host", "127.0.0.1", "--port", "0", "--no-open")
	command := exec.Command(commandName, commandArguments...)
	command.Dir = workspace
	command.Env = append(os.Environ(), "DSH_HOME="+t.TempDir(), "DSH_TELEMETRY_DISABLED=1")
	dgPrepareCommand(command)
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	command.Stderr = os.Stderr
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- command.Wait()
		close(done)
	}()
	defer func() {
		dgRequestCommandStop(command)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			dgForceCommandStop(command)
			<-done
		}
	}()

	ready := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if target := dgReadyURL(scanner.Text()); target != "" {
				ready <- target
				return
			}
		}
	}()

	var target string
	select {
	case target = <-ready:
	case waitErr := <-done:
		t.Fatalf("embedded DSH runtime exited before readiness: %v", waitErr)
	case <-time.After(45 * time.Second):
		t.Fatal("embedded DSH runtime did not become ready")
	}

	requestContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("embedded DSH web returned %s, want 303", response.Status)
	}
	if response.Header.Get("Location") == "" {
		t.Fatal("embedded DSH web token exchange returned no Location")
	}
	if response.Header.Get("Set-Cookie") == "" {
		t.Fatal("embedded DSH web token exchange set no cookie")
	}
}
