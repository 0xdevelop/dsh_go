package dg_ability_dsh

import (
	"context"
	"embed"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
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
	if manager.dgRuntimeProcessAlive(&DGRuntime{ownedPID: os.Getpid()}) {
		t.Fatal("unrelated live PID accepted as a DSH runtime")
	}
	commandName, commandArguments, embedded, err := manager.dgEmbeddedRuntimeCommand()
	if err != nil {
		t.Fatal(err)
	}
	if !embedded {
		t.Skip("build.sh has not generated the embedded DSH runtime archive")
	}

	workspace := t.TempDir()
	t.Chdir(workspace)
	t.Setenv("DSH_HOME", t.TempDir())
	t.Setenv("DSH_TELEMETRY_DISABLED", "1")
	commandArguments = append(commandArguments, "web", "--host", "127.0.0.1", "--port", "0", "--no-open")
	command := exec.Command(commandName, commandArguments...)
	dgPrepareCommand(command)
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	command.Stderr = os.Stderr
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	ready := make(chan string, 1)
	go func() {
		dgScanRuntimeOutput("embedded-test", stdout, ready)
		_ = command.Wait()
		close(done)
	}()
	defer func() {
		select {
		case <-done:
			return
		default:
		}
		dgRequestCommandStop(command)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			dgForceCommandStop(command)
			<-done
		}
	}()

	var target string
	select {
	case target = <-ready:
	case <-done:
		t.Fatal("embedded DSH runtime exited before readiness")
	case <-time.After(45 * time.Second):
		t.Fatal("embedded DSH runtime did not become ready")
	}

	requestContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, target, nil)
	if err != nil {
		t.Fatal("invalid embedded DSH launch URL")
	}
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("embedded DSH token exchange failed: %T", err)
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
	if runtime.GOOS == "windows" {
		return // Windows 不接管遗留进程。
	}

	endpoint, err := url.Parse(target)
	if err != nil {
		t.Fatal("invalid DSH address")
	}
	manager.cfg.RuntimePort, err = strconv.Atoi(endpoint.Port())
	if err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(manager.dataRoot, "dsh.lock")
	legacy := strconv.Itoa(command.Process.Pid) + "\n" + target + "\n"
	if err = os.WriteFile(lockPath, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	if err = DGStart(&manager.cfg); err != nil {
		t.Fatal(err)
	}
	defer DGStop()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("legacy runtime was adopted as shared")
	}
	owner, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(owner)), "\n")
	if len(lines) != 3 || lines[2] != "default" || lines[1] == target || !strings.HasPrefix(lines[1], endpoint.Scheme+"://"+endpoint.Host+"/") {
		t.Fatal("new default DSH did not replace the legacy address on the same port")
	}
}

func TestDGRuntimeReadinessOutput(t *testing.T) {
	const entry = "http://127.0.0.1:12345/?token=dg-redaction-fixture"
	ready := make(chan string, 2)
	dgScanRuntimeOutput("readiness-test", strings.NewReader("dsh web: "+entry+"\ndsh web: "+entry+"\n"), ready)
	if len(ready) != 1 || <-ready != entry {
		t.Fatal("expected exactly one complete DSH entry URL")
	}
	dgScanRuntimeOutput("readiness-test", strings.NewReader(strings.Repeat("x", 1024*1024+1)), ready)
	select {
	case _, ok := <-ready:
		if ok {
			t.Fatal("invalid output reported ready")
		}
	default:
		t.Fatal("invalid output left readiness pending")
	}
}

func TestDGRuntimeMissingArchive(t *testing.T) {
	assets := dgRuntimeAssets
	dgRuntimeAssets = embed.FS{}
	defer func() { dgRuntimeAssets = assets }()
	manager := &DGManager{}
	if _, _, err := manager.dgRuntimeCommand(); err == nil || !strings.Contains(err.Error(), "build_prepare.sh") {
		t.Fatal("missing archive did not request a rebuild")
	}
	manager.cfg.RuntimeCommand = "explicit-dsh"
	if command, _, err := manager.dgRuntimeCommand(); err != nil || command != manager.cfg.RuntimeCommand {
		t.Fatal("explicit runtime command not honored")
	}
}
