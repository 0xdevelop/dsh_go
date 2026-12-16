package dg_web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/0xdevelop/dsh_go/dg_ability"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_dsh"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_dsh/dg_ability_dsh_model"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_user"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_user/dg_ability_user_model"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth/dg_api_auth_config"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth/dg_api_auth_model"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_error_code"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_executer"
	"github.com/0xdevelop/dsh_go/dg_config"
	"github.com/0xdevelop/dsh_go/dg_storage"
	"github.com/0xdevelop/dsh_go/dg_storage/dg_storage_config"
	"github.com/0xdevelop/dsh_go/dg_web"
	"gorm.io/gorm"
)

func TestManagerUnifiedFlow(t *testing.T) {
	root := t.TempDir()
	t.Setenv("DSH_HOME", filepath.Join(root, "original-dsh-home"))
	t.Setenv("DSH_TELEMETRY_DISABLED", "1")
	oldAuth := dg_api_auth_config.CurrentCfgAuth
	dg_api_auth_config.CurrentCfgAuth = &dg_api_auth_config.AuthConfig{Session: &dg_api_auth_config.SessionConfig{
		JWTSigningSecret: strings.Repeat("integration-only-", 3), Issuer: "dsh-flow", Audience: "dsh-flow", AccessTokenTTLSeconds: 3600, RefreshTokenTTLSeconds: 7200,
	}}
	defer func() { dg_api_auth_config.CurrentCfgAuth = oldAuth }()
	dg_config.GlobalConfig = &dg_config.FileConfig{StorageCfg: dg_storage_config.Default(filepath.Join(root, "flow.sqlite"))}
	if err := dg_storage.OpenStorage(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dg_storage.CloseStorage() }()
	if err := dg_storage.GormAutoMigrate(); err != nil {
		t.Fatal(err)
	}
	db, err := dg_storage.GormDB(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	password := "Flow-acceptance-2026!"
	initialUser := &dg_ability_user_model.InitialUser{UserName: "owner", Email: "owner@example.test", Password: password}
	invalidUser := *initialUser
	invalidUser.Password = "short"
	if created, err := dg_ability_user.Initialize(context.Background(), &invalidUser); err == nil || created {
		t.Fatalf("invalid initial password accepted: created=%t err=%v", created, err)
	}
	if created, err := dg_ability_user.Initialize(context.Background(), initialUser); err != nil || !created {
		t.Fatalf("initialize owner: created=%t err=%v", created, err)
	}
	initialUser.Password = "Must-not-replace-existing-password!"
	if created, err := dg_ability_user.Initialize(context.Background(), initialUser); err != nil || created {
		t.Fatalf("repeated initialization: created=%t err=%v", created, err)
	}
	var users []dg_ability_user_model.User
	if err := db.Find(&users).Error; err != nil || len(users) != 1 {
		t.Fatalf("initial user persistence: count=%d err=%v", len(users), err)
	}
	if users[0].BindEmail == nil || *users[0].BindEmail != "owner@example.test" ||
		users[0].EmailVerifiedAt == nil || !strings.HasPrefix(users[0].PasswordHash, "$argon2id$") {
		t.Fatal("initial user identity or password hash was not persisted")
	}
	var outsiderID string
	if err = db.Transaction(func(tx *gorm.DB) error {
		user, err := dg_ability_user.Create(tx, "outsider", "outsider@example.test", password, time.Now().UTC())
		if err != nil {
			return err
		}
		outsiderID = user.UserID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	dg_ability.LoadAbilityAPIMethods()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	runtimeListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		listener.Close()
		t.Fatal(err)
	}
	runtimePort := runtimeListener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	cfg := &dg_config.DGDshConfig{Enabled: true, ListenAddress: "127.0.0.1", Port: port, RuntimePort: runtimePort, DataRoot: filepath.Join(root, "data"), WorkspaceRoot: filepath.Join(root, "workspaces"), MaxRuntimes: 2}
	if err = dg_web.Start(cfg); err == nil {
		dg_web.Stop()
		runtimeListener.Close()
		t.Fatal("occupied runtime port was accepted")
	}
	runtimeListener.Close()
	if dg_ability_dsh.DGCurrentStatus().Running {
		t.Fatal("manager remained after listener failure")
	}
	if err = dg_web.Start(cfg); err != nil {
		t.Fatal(err)
	}
	defer dg_web.Stop()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	runtimeBase := fmt.Sprintf("http://127.0.0.1:%d", runtimePort)
	if dg_ability_dsh.DGLocalURL() != base+"/" {
		t.Fatal("manager URL does not point to root")
	}
	client := &http.Client{Timeout: 60 * time.Second}
	checkManager := func(address string) {
		t.Helper()
		response, err := client.Get(address)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 || response.Request.URL.String() != base+"/" || !bytes.Contains(body, []byte("dg-login-form")) {
			t.Fatalf("manager root not served: %s", address)
		}
	}
	checkDSH := func(address string) {
		t.Helper()
		response, err := dgGetDSHPage(address)
		if err != nil {
			t.Fatalf("independent DSH request failed: %T", err)
		}
		body, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil || response.StatusCode != 200 || response.Request.URL.Query().Get("token") != "" || !bytes.Contains(body, []byte("<html")) || bytes.Contains(body, []byte("dg-login-form")) {
			t.Fatalf("independent DSH unavailable: status=%d", response.StatusCode)
		}
	}
	checkManager(base + "/")
	ownerPath := filepath.Join(root, "data", "dsh.lock")
	ownerURL := dgReadOwnerURL(t, ownerPath)
	checkDSH(ownerURL)
	for _, asset := range []string{"dg_index.js", "dg_index.css"} {
		response, err := client.Get(base + "/" + asset)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != 200 || len(body) == 0 {
			t.Fatalf("manager asset not served: %s", asset)
		}
	}
	tokens := map[*http.Client]string{}
	request := func(t *testing.T, client *http.Client, name string, args map[string]interface{}, wantError bool) map[string]interface{} {
		t.Helper()
		if token := tokens[client]; token != "" && name != "auth.login.email" {
			if _, explicit := args["jwt_token"]; !explicit {
				args = maps.Clone(args)
				args["jwt_token"] = token
			}
		}
		body, _ := json.Marshal(map[string]interface{}{"jsonrpc": "2.0", "id": "flow", "method": "tools/call", "params": map[string]interface{}{"name": name, "arguments": args}})
		response, err := client.Post(base+"/", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if len(response.Cookies()) != 0 {
			t.Fatal("manager API must not issue shared cookies")
		}
		var wire struct {
			Error  json.RawMessage `json:"error"`
			Result struct {
				IsError *bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if err = json.NewDecoder(response.Body).Decode(&wire); err != nil {
			t.Fatal(err)
		}
		if len(wire.Error) > 0 {
			var protocol struct {
				Code int `json:"code"`
			}
			if err := json.Unmarshal(wire.Error, &protocol); err != nil {
				t.Fatalf("%s: invalid JSON-RPC error", name)
			}
			t.Fatalf("%s: HTTP %d, JSON-RPC code=%d", name, response.StatusCode, protocol.Code)
		}
		if response.StatusCode != 200 || wire.Result.IsError == nil || len(wire.Result.Content) != 1 {
			t.Fatalf("%s: HTTP %d, missing isError=%t, content count=%d", name, response.StatusCode, wire.Result.IsError == nil, len(wire.Result.Content))
		}
		if *wire.Result.IsError != wantError {
			var failure struct {
				Code int `json:"error_code"`
			}
			if *wire.Result.IsError {
				if err := json.Unmarshal([]byte(wire.Result.Content[0].Text), &failure); err != nil {
					t.Fatalf("%s: invalid business error", name)
				}
			}
			t.Fatalf("%s: isError=%t, expected %t, business code=%d", name, *wire.Result.IsError, wantError, failure.Code)
		}
		value := map[string]interface{}{}
		if err = json.Unmarshal([]byte(wire.Result.Content[0].Text), &value); err != nil {
			var list []interface{}
			if json.Unmarshal([]byte(wire.Result.Content[0].Text), &list) != nil {
				t.Fatal(err)
			}
			value["items"] = list
		}
		if token, ok := value["jwt_token"].(string); ok {
			tokens[client] = token
		}
		if wantError && strings.HasPrefix(name, "dsh.runtime.") && value["error_code"] != float64(dg_api_error_code.PermissionDenied) {
			t.Fatalf("%s: expected permission denied", name)
		}
		return value
	}
	call := func(client *http.Client, name string, args map[string]interface{}, wantError bool) map[string]interface{} {
		t.Helper()
		return request(t, client, name, args, wantError)
	}
	call(client, "dsh.context.get", map[string]interface{}{}, true)
	login := call(client, "auth.login.email", map[string]interface{}{"login_method": "password", "email": "owner@example.test", "password": password}, false)
	token := login["jwt_token"].(string)
	call(client, "dsh.context.get", map[string]interface{}{"jwt_token": "invalid-explicit-token"}, true)
	disabled := false
	dg_api_auth_config.CurrentCfgAuth.Enabled = &disabled
	call(client, "dsh.context.get", map[string]interface{}{}, true)
	dg_api_auth_config.CurrentCfgAuth.Enabled = nil

	ctx := call(client, "dsh.context.get", map[string]interface{}{}, false)
	personal := ctx["personal_tenant"].(map[string]interface{})["tenant_id"].(string)
	workspace := ctx["personal_workspace"].(map[string]interface{})["workspace_id"].(string)
	team := call(client, "dsh.tenant.create", map[string]interface{}{"name": "flow-team"}, false)["tenant_id"].(string)
	created := call(client, "dsh.workspace.create", map[string]interface{}{"tenant_id": team, "name": "project", "relative_path": "project"}, false)
	call(client, "dsh.workspace.create", map[string]interface{}{"tenant_id": team, "name": "project", "relative_path": "project"}, true)
	stored := dg_ability_dsh_model.DGWorkspace{}
	if err = db.Where("workspace_id = ?", created["workspace_id"]).Take(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Name != "project" || stored.TenantID != team {
		t.Fatal("workspace persistence mismatch")
	}
	call(client, "dsh.workspace.create", map[string]interface{}{"tenant_id": team, "name": "escape", "relative_path": "../outside"}, true)
	call(client, "dsh.member.set", map[string]interface{}{"tenant_id": personal, "user_id": outsiderID, "role": "member"}, true)
	outsider := &http.Client{Timeout: 60 * time.Second}
	call(outsider, "auth.login.email", map[string]interface{}{"login_method": "password", "email": "outsider@example.test", "password": password}, false)
	call(outsider, "dsh.workspace.list", map[string]interface{}{"tenant_id": team}, true)
	call(client, "dsh.member.set", map[string]interface{}{"tenant_id": team, "user_id": outsiderID, "role": "viewer"}, false)
	call(outsider, "dsh.workspace.list", map[string]interface{}{"tenant_id": team}, false)
	call(outsider, "dsh.runtime.start", map[string]interface{}{"tenant_id": team, "workspace_id": created["workspace_id"]}, true)
	result, err := dg_api_executer.APIExecuter(context.Background(), "tools/call", map[string]interface{}{"name": "dsh.workspace.list", "arguments": map[string]interface{}{"jwt_token": token, "tenant_id": team}}, "")
	if err != nil || result.IsError {
		t.Fatalf("direct unified executor: %v", err)
	}
	for _, path := range []string{"/dg/api/login", "/dg/api/runtimes/start", "/dg/health"} {
		response, err := client.Post(base+path, "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if len(body) != 0 {
			t.Fatalf("legacy route still responds: %s", path)
		}
	}
	run := call(client, "dsh.runtime.start", map[string]interface{}{"tenant_id": personal, "workspace_id": workspace}, false)
	runtimeID := run["runtime"].(map[string]interface{})["runtime_id"].(string)
	call(outsider, "dsh.runtime.get", map[string]interface{}{"runtime_id": runtimeID}, true)
	checkManager(base + "/")
	if run["open_url"] != ownerURL || run["open_url"] == runtimeBase+"/" || run["open_url"] == base+"/" {
		t.Fatal("workspace request did not reuse the independent DSH URL")
	}
	checkDSH(run["open_url"].(string))
	call(client, "dsh.runtime.stop", map[string]interface{}{"runtime_id": runtimeID}, false)
	if dg_ability_dsh.DGCurrentStatus().RuntimeCount != 0 {
		t.Fatal("stopping the original DSH left another runtime")
	}
	teamWorkspace := map[string]interface{}{"tenant_id": team, "workspace_id": created["workspace_id"]}
	setRole := func(role string) {
		call(client, "dsh.member.set", map[string]interface{}{"tenant_id": team, "user_id": outsiderID, "role": role}, false)
	}
	setRole("member")
	var starts [2]string
	if !t.Run("concurrent workspace start", func(t *testing.T) {
		for i := range starts {
			t.Run(strconv.Itoa(i), func(t *testing.T) {
				t.Parallel()
				private := request(t, outsider, "dsh.runtime.start", teamWorkspace, false)
				starts[i] = private["runtime"].(map[string]interface{})["runtime_id"].(string)
			})
		}
	}) {
		t.FailNow()
	}
	if starts[0] == "" || starts[0] != starts[1] || dg_ability_dsh.DGCurrentStatus().RuntimeCount != 1 {
		t.Fatal("concurrent starts did not share a single workspace runtime")
	}
	raw, err := os.ReadFile(ownerPath)
	if err != nil {
		t.Fatal(err)
	}
	if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err != nil || pid <= 1 {
		t.Fatal("workspace owner record must contain only a PID")
	}
	privateArgs := map[string]interface{}{"runtime_id": starts[0]}
	otherWorkspace := call(client, "dsh.workspace.create", map[string]interface{}{"tenant_id": team, "name": "other", "relative_path": "other"}, false)
	call(outsider, "dsh.runtime.start", map[string]interface{}{"tenant_id": team, "workspace_id": otherWorkspace["workspace_id"]}, true)
	call(client, "dsh.runtime.start", teamWorkspace, true)
	call(client, "dsh.runtime.get", privateArgs, true)
	call(client, "dsh.runtime.stop", privateArgs, true)
	call(outsider, "dsh.runtime.get", privateArgs, false)
	setRole("viewer")
	call(outsider, "dsh.runtime.get", privateArgs, true)
	call(outsider, "dsh.runtime.stop", privateArgs, true)
	setRole("member")
	call(outsider, "dsh.runtime.stop", privateArgs, false)

	// PID 已登记但尚未就绪时关闭；两个启动请求都不能拿到失效地址。
	startsDone := make(chan bool, 2)
	for range 2 {
		go func() {
			result, err := dg_api_executer.APIExecuter(t.Context(), "tools/call", map[string]any{
				"name": "dsh.runtime.start", "arguments": map[string]any{"jwt_token": token, "tenant_id": personal, "workspace_id": workspace},
			}, "")
			startsDone <- err == nil && result != nil && result.IsError
		}()
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		record, err := os.ReadFile(ownerPath)
		if err != nil {
			t.Fatal(err)
		}
		if pid, err := strconv.Atoi(strings.TrimSpace(string(record))); err == nil && pid > 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no starting DSH process observed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	dg_ability_dsh.DGStop()
	for range 2 {
		select {
		case rejected := <-startsDone:
			if !rejected {
				t.Fatal("runtime start was not rejected during shutdown")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("runtime start blocked after shutdown")
		}
	}
	if raw, err := os.ReadFile(ownerPath); err != nil || len(raw) != 0 {
		t.Fatal("shutdown left a runtime owner")
	}
	if err = dg_ability_dsh.DGStart(cfg); err != nil {
		t.Fatal(err)
	}
	call(client, "auth.logout", map[string]interface{}{}, false)
	call(client, "dsh.context.get", map[string]interface{}{}, true)
	checkDSH(dgReadOwnerURL(t, ownerPath))
	var revoked int64
	db.Model(&dg_api_auth_model.AuthSession{}).Where("revoked_at IS NOT NULL").Count(&revoked)
	if revoked != 1 {
		t.Fatalf("logout did not revoke persisted session: %d", revoked)
	}
	if gate := os.Getenv("DG_BROWSER_ACCEPTANCE_GATE"); gate != "" {
		t.Logf("Browser acceptance server: %s/ ; independent DSH %s/ ; fixture owner@example.test ; database %s", base, runtimeBase, filepath.Join(root, "flow.sqlite"))
		deadline := time.Now().Add(10 * time.Minute)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(gate); os.IsNotExist(err) {
				break
			}
			time.Sleep(time.Second)
		}
	}
	var activeOwnerSessions int64
	if err := db.Model(&dg_api_auth_model.AuthSession{}).Where("user_id = ? AND revoked_at IS NULL", users[0].UserID).Count(&activeOwnerSessions).Error; err != nil || activeOwnerSessions != 0 {
		t.Fatalf("owner logout persistence: active=%d err=%v", activeOwnerSessions, err)
	}
	t.Logf("owner sessions revoked; live DSH processes before cleanup: %d", dg_ability_dsh.DGCurrentStatus().RuntimeCount)
	dg_web.Stop()
	for _, closedPort := range []int{port, runtimePort} {
		connection, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", closedPort), time.Second)
		if err == nil {
			connection.Close()
			t.Fatalf("listener remained after stop: %d", closedPort)
		}
	}
}

func dgGetDSHPage(address string) (*http.Response, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return (&http.Client{Jar: jar}).Get(address)
}

func dgReadOwnerURL(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) < 2 || lines[1] == "" {
		t.Fatalf("runtime owner record has no address: %s", path)
	}
	return lines[1]
}
