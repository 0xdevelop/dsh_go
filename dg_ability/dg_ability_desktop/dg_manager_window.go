//go:build darwin || windows || (linux && desktop)

package dg_ability_desktop

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth/dg_api_auth_session"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_executer"
	"github.com/0xdevelop/fltk2go/fltk_bridge"
	"github.com/0xdevelop/fltk2go/uikit/button"
	"github.com/0xdevelop/fltk2go/uikit/dialog"
	"github.com/0xdevelop/fltk2go/uikit/dropdown"
	"github.com/0xdevelop/fltk2go/uikit/label"
	"github.com/0xdevelop/fltk2go/uikit/textfield"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	dgManagerTitle = "DeepSeek Harness Manager"
	dgTeamTitle    = "团队空间"
	dgManagerPad   = 20
	dgInk          = uint(0x1C243000)
	dgMuted        = uint(0x3D4A5900)
	dgPrimary      = uint(0x1B4F8A00)
	dgOnPrimary    = uint(0xFFFFFF00)
	dgSecondary    = uint(0xE7EEF600)
	dgDanger       = uint(0x9F123900)
	dgDangerFace   = uint(0xF8E8E800)
	dgCanvas       = uint(0xF4F6F800)
)

const (
	dgButtonPrimary = iota
	dgButtonSecondary
	dgButtonDanger
)

// dgFlow 按控件自上而下累计位置。窗口初始尺寸是这条流水走完后的外沿。
type dgFlow struct {
	x, y, w int
}

func newDGFlow(contentW int) dgFlow {
	return dgFlow{x: dgManagerPad, y: dgManagerPad, w: contentW}
}

func (f *dgFlow) next(h, spaceAfter int) (x, y, w, height int) {
	x, y, w, height = f.x, f.y, f.w, h
	f.y += h + spaceAfter
	return
}

func (f *dgFlow) windowSize() (int, int) {
	return f.w + dgManagerPad*2, f.y + dgManagerPad
}

func (f *dgFlow) label(h, spaceAfter int, text string) *label.UILabel {
	x, y, w, height := f.next(h, spaceAfter)
	return newDGManagerLabel(x, y, w, height, text)
}

type dgNamedID struct {
	ID   string
	Name string
}

type dgManagerResult struct {
	message     string
	token       string
	clearToken  bool
	userText    string
	statusText  string
	tenants     []dgNamedID
	tenantID    string
	workspaces  []dgNamedID
	workspace   string
	runtimeID   string
	setRuntime  bool
	openURL     string
	team        bool
	accountLine string
	usageLine   string
}

type dgManagerWindow struct {
	loginWin    *fltk_bridge.Window
	consoleWin  *fltk_bridge.Window
	teamWin     *fltk_bridge.Window
	email       *textfield.UITextField
	password    *textfield.UISecretTextField
	loginText   *label.UILabel
	userText    *label.UILabel
	statusText  *label.UILabel
	accountText *label.UILabel
	usageText   *label.UILabel
	spaceList   *label.UILabel
	tenant      *dropdown.UIDropdown
	workspace   *dropdown.UIDropdown
	role        *dropdown.UIDropdown
	tenantName  *textfield.UITextField
	spaceName   *textfield.UITextField
	spacePath   *textfield.UITextField
	memberID    *textfield.UITextField
	consoleMsg  *label.UILabel
	teamMsg     *label.UILabel
	token       string
	runtimeID   string
	tenantIDs   []string
	spaceIDs    []string
	roleIDs     []string
	filling     bool
}

var dgManager *dgManagerWindow

func dgOpenManager() {
	dgPostMain(dgManagerShow)
}

func dgManagerShow() {
	if dgManager == nil {
		dgManager = newDGManagerWindow()
	}
	if dgManager.token != "" {
		dgManager.present(dgManager.consoleWin)
		return
	}
	dgManager.present(dgManager.loginWin)
}

func (m *dgManagerWindow) present(win *fltk_bridge.Window) {
	other := m.consoleWin
	if win == m.consoleWin {
		other = m.loginWin
	}
	if other != nil && other.IsShown() {
		other.Hide()
	}
	if win == m.loginWin && m.teamWin != nil && m.teamWin.IsShown() {
		m.teamWin.Hide()
	}
	m.place(win, dgManagerTitle)
}

func (m *dgManagerWindow) place(win *fltk_bridge.Window, title string) {
	wasShown := win.IsShown()
	x, y, _, _ := dgPlaceOnScreen(win.W(), win.H())
	win.SetPosition(x, y)
	win.Show()
	dgBringForward()
	if dgOrderFront(title) || !wasShown {
		return
	}
	win.Hide()
	win.Show()
	dgBringForward()
	dgOrderFront(title)
}

func newDGManagerWindow() *dgManagerWindow {
	m := &dgManagerWindow{}
	m.loginWin = dgNewLoginWindow(m)
	m.consoleWin = dgNewSessionWindow(m)
	m.teamWin = dgNewTeamWindow(m)
	return m
}

func dgLockWindow(win *fltk_bridge.Window, flow dgFlow) {
	w, h := flow.windowSize()
	win.Resize(win.X(), win.Y(), w, h)
	win.SetSizeRange(w, h, 0, 0, 0, 0, false)
	win.Resizable(win)
}

func dgNewLoginWindow(m *dgManagerWindow) *fltk_bridge.Window {
	const contentW = 360
	flow := newDGFlow(contentW)
	win := dgNewSurface(dgManagerTitle)
	title := flow.label(24, 16, "登录管理服务")
	title.ApplyStyle(dgManagerTitleStyle())
	flow.label(16, 4, "邮箱")
	ex, ey, ew, eh := flow.next(36, 12)
	m.email = textfield.NewUITextField(ex, ey, ew, eh, "")
	flow.label(16, 4, "密码")
	px, py, pw, ph := flow.next(36, 16)
	m.password = textfield.NewUISecretTextField(px, py, pw, ph, "")
	_, by, bw, bh := flow.next(36, 8)
	dgManagerButton("登录", flow.x, by, bw, bh, dgButtonPrimary, m.onLogin)
	m.loginText = flow.label(32, 0, "")
	win.End()
	dgLockWindow(win, flow)
	return win
}

func dgNewSessionWindow(m *dgManagerWindow) *fltk_bridge.Window {
	const contentW = 440
	flow := newDGFlow(contentW)
	win := dgNewSurface(dgManagerTitle)
	flow.label(16, 2, "账户")
	m.userText = flow.label(24, 2, "")
	m.userText.ApplyStyle(dgManagerTitleStyle())
	m.statusText = flow.label(18, 16, "")
	_, tenantY, _, tenantH := flow.next(36, 8)
	newDGManagerLabel(flow.x, tenantY, 64, tenantH, "租户")
	m.tenant = dropdown.NewUIDropdown(nil)
	m.tenant.Raw().Resize(flow.x+72, tenantY, contentW-72, tenantH)
	m.tenant.OnSelectionChanged(func(index int, _ string) { m.onTenant(index) })
	_, spaceY, _, spaceH := flow.next(36, 16)
	newDGManagerLabel(flow.x, spaceY, 64, spaceH, "工作区")
	m.workspace = dropdown.NewUIDropdown(nil)
	m.workspace.Raw().Resize(flow.x+72, spaceY, contentW-72, spaceH)
	_, by, _, bh := flow.next(36, 12)
	dgManagerButton("启动并打开原版 DSH", flow.x, by, contentW-144, bh, dgButtonPrimary, m.onOpenHarness)
	dgManagerButton("停止当前 DSH", flow.x+contentW-136, by, 136, bh, dgButtonSecondary, m.onStopHarness)
	_, teamY, teamW, teamH := flow.next(36, 8)
	dgManagerButton("管理团队空间", flow.x, teamY, teamW, teamH, dgButtonSecondary, m.onOpenTeam)
	m.consoleMsg = flow.label(36, 16, "")
	_, outY, _, outH := flow.next(32, 0)
	dgManagerButton("退出登录", flow.x+contentW-120, outY, 120, outH, dgButtonDanger, m.onLogout)
	win.End()
	dgLockWindow(win, flow)
	return win
}

func dgNewTeamWindow(m *dgManagerWindow) *fltk_bridge.Window {
	const contentW = 440
	flow := newDGFlow(contentW)
	win := dgNewSurface(dgTeamTitle)
	title := flow.label(24, 12, "团队空间")
	title.ApplyStyle(dgManagerTitleStyle())
	flow.label(16, 4, "团队租户名称")
	_, nameY, _, nameH := flow.next(36, 16)
	m.tenantName = textfield.NewUITextField(flow.x, nameY, contentW-116, nameH, "")
	dgManagerButton("创建租户", flow.x+contentW-108, nameY, 108, nameH, dgButtonSecondary, m.onCreateTenant)
	_, labelY, _, _ := flow.next(16, 4)
	newDGManagerLabel(flow.x, labelY, 200, 16, "工作区名称")
	newDGManagerLabel(flow.x+176, labelY, 140, 16, "相对路径")
	_, pathY, _, pathH := flow.next(36, 16)
	m.spaceName = textfield.NewUITextField(flow.x, pathY, 168, pathH, "")
	m.spacePath = textfield.NewUITextField(flow.x+176, pathY, 140, pathH, "")
	dgManagerButton("创建工作区", flow.x+contentW-108, pathY, 108, pathH, dgButtonSecondary, m.onCreateWorkspace)
	flow.label(16, 4, "用户 ID")
	_, memberY, _, memberH := flow.next(36, 12)
	m.memberID = textfield.NewUITextField(flow.x, memberY, 148, memberH, "")
	m.role = dropdown.NewUIDropdown(nil)
	m.role.Raw().Resize(flow.x+156, memberY, 112, memberH)
	m.roleIDs = []string{"member", "viewer", "admin"}
	m.role.SetOptions([]string{"成员", "只读", "管理员"})
	dgManagerButton("添加或更新成员", flow.x+contentW-164, memberY, 164, memberH, dgButtonSecondary, m.onSetMember)
	m.teamMsg = flow.label(36, 0, "")
	win.End()
	dgLockWindow(win, flow)
	return win
}

func dgNewSurface(title string) *fltk_bridge.Window {
	win := fltk_bridge.NewWindow(dgManagerPad*2, dgManagerPad*2, title)
	win.SetColor(fltk_bridge.Color(dgCanvas))
	win.SetCallback(func() { win.Hide() })
	win.Begin()
	return win
}

func dgManagerButton(title string, x, y, w, h int, kind int, fn func()) {
	item := button.NewUIButton(nil, title)
	item.Raw().Resize(x, y, w, h)
	switch kind {
	case dgButtonPrimary:
		item.SetBackgroundColor(dgPrimary)
		item.SetTitleColor(dgOnPrimary)
	case dgButtonDanger:
		item.SetBackgroundColor(dgDangerFace)
		item.SetTitleColor(dgDanger)
	default:
		item.SetBackgroundColor(dgSecondary)
		item.SetTitleColor(dgPrimary)
	}
	item.OnTouchUpInside(fn)
}

func newDGManagerLabel(x, y, w, h int, text string) *label.UILabel {
	item := label.NewUILabel(nil, text)
	item.Raw().Resize(x, y, w, h)
	item.ApplyStyle(dgManagerBodyStyle())
	return item
}

func dgManagerBodyStyle() label.LabelStyle {
	style := label.DefaultLabelStyle()
	style.Align = fltk_bridge.ALIGN_LEFT | fltk_bridge.ALIGN_INSIDE | fltk_bridge.ALIGN_WRAP
	style.FontSize = 14
	style.TextColor = dgMuted
	style.BgColor = dgCanvas
	style.BoxType = fltk_bridge.FLAT_BOX
	return style
}

func dgManagerTitleStyle() label.LabelStyle {
	style := dgManagerBodyStyle()
	style.FontSize = 18
	style.TextColor = dgInk
	return style
}

func (m *dgManagerWindow) onLogin() {
	email := strings.TrimSpace(m.email.Text())
	password := m.password.Text()
	m.loginText.SetText("正在登录…")
	m.run(func() dgManagerResult {
		raw, err := dgManagerCall("", dg_api_auth_session.MethodLoginEmail, map[string]interface{}{
			"login_method": "password",
			"email":        email,
			"password":     password,
		})
		if err != nil {
			return dgManagerResult{message: err.Error()}
		}
		var login struct {
			Token string `json:"jwt_token"`
		}
		if err = json.Unmarshal(raw, &login); err != nil || login.Token == "" {
			return dgManagerResult{message: "登录结果没有令牌"}
		}
		return dgLoadSession(login.Token, "")
	})
}

func (m *dgManagerWindow) onTenant(index int) {
	if m.filling || index < 0 || index >= len(m.tenantIDs) {
		return
	}
	token := m.token
	tenantID := m.tenantIDs[index]
	m.run(func() dgManagerResult {
		result := dgManagerResult{token: token, tenantID: tenantID}
		workspaces, err := dgWorkspaceList(token, tenantID)
		if err != nil {
			result.message = err.Error()
			return result
		}
		result.workspaces = workspaces
		if len(workspaces) > 0 {
			result.workspace = workspaces[0].ID
		}
		return result
	})
}

func (m *dgManagerWindow) onOpenHarness() {
	token, tenantID, workspaceID := m.token, m.selectedID(m.tenantIDs, m.tenant), m.selectedID(m.spaceIDs, m.workspace)
	if tenantID == "" || workspaceID == "" {
		m.consoleMsg.SetText("先选择租户和工作区")
		return
	}
	m.consoleMsg.SetText("正在启动原版 DeepSeek Harness…")
	m.run(func() dgManagerResult {
		raw, err := dgManagerCall(token, "dsh.runtime.start", map[string]interface{}{
			"tenant_id": tenantID, "workspace_id": workspaceID,
		})
		if err != nil {
			return dgManagerResult{message: err.Error()}
		}
		var started struct {
			OpenURL string `json:"open_url"`
			Runtime struct {
				RuntimeID string `json:"runtime_id"`
			} `json:"runtime"`
		}
		if err = json.Unmarshal(raw, &started); err != nil || started.OpenURL == "" {
			return dgManagerResult{message: "运行时没有返回页面地址"}
		}
		return dgManagerResult{message: "原版 DSH 已打开", runtimeID: started.Runtime.RuntimeID, setRuntime: true, openURL: started.OpenURL}
	})
}

func (m *dgManagerWindow) onOpenTeam() {
	m.place(m.teamWin, dgTeamTitle)
}

func (m *dgManagerWindow) onStopHarness() {
	token, runtimeID := m.token, m.runtimeID
	if runtimeID == "" {
		m.consoleMsg.SetText("当前没有已打开的 DSH")
		return
	}
	if dialog.TitledChoice("停止当前 DSH", "会停掉这一个原版 DeepSeek Harness 进程。", "取消", "停止") != 1 {
		return
	}
	m.consoleMsg.SetText("正在停止…")
	m.run(func() dgManagerResult {
		if _, err := dgManagerCall(token, "dsh.runtime.stop", map[string]interface{}{"runtime_id": runtimeID}); err != nil {
			return dgManagerResult{message: err.Error()}
		}
		return dgManagerResult{message: "当前 DSH 已停止", setRuntime: true}
	})
}

func (m *dgManagerWindow) onLogout() {
	if dialog.TitledChoice("退出登录", "退出后回到登录窗口。原版进程不会因此停止。", "取消", "退出") != 1 {
		return
	}
	token := m.token
	m.loginText.SetText("")
	m.run(func() dgManagerResult {
		if _, err := dgManagerCall(token, dg_api_auth_session.MethodLogout, map[string]interface{}{}); err != nil {
			return dgManagerResult{message: err.Error()}
		}
		return dgManagerResult{clearToken: true, message: "已退出登录"}
	})
}

func (m *dgManagerWindow) onCreateTenant() {
	token, name := m.token, strings.TrimSpace(m.tenantName.Text())
	if name == "" {
		m.teamMsg.SetText("先填写团队租户名称")
		return
	}
	m.teamMsg.SetText("正在创建租户…")
	m.run(func() dgManagerResult {
		if _, err := dgManagerCall(token, "dsh.tenant.create", map[string]interface{}{"name": name}); err != nil {
			return dgManagerResult{message: err.Error(), team: true}
		}
		result := dgLoadSession(token, "")
		result.team = true
		if result.token == "" {
			return result
		}
		result.message = "租户已创建"
		return result
	})
}

func (m *dgManagerWindow) onCreateWorkspace() {
	token := m.token
	tenantID := m.selectedID(m.tenantIDs, m.tenant)
	name := strings.TrimSpace(m.spaceName.Text())
	path := strings.TrimSpace(m.spacePath.Text())
	if tenantID == "" || name == "" {
		m.teamMsg.SetText("先选择租户并填写工作区名称")
		return
	}
	m.teamMsg.SetText("正在创建工作区…")
	m.run(func() dgManagerResult {
		if _, err := dgManagerCall(token, "dsh.workspace.create", map[string]interface{}{
			"tenant_id": tenantID, "name": name, "relative_path": path,
		}); err != nil {
			return dgManagerResult{message: err.Error(), team: true}
		}
		workspaces, err := dgWorkspaceList(token, tenantID)
		if err != nil {
			return dgManagerResult{message: err.Error(), team: true}
		}
		return dgManagerResult{message: "工作区已创建", workspaces: workspaces, tenantID: tenantID, team: true}
	})
}

func (m *dgManagerWindow) onSetMember() {
	token := m.token
	tenantID := m.selectedID(m.tenantIDs, m.tenant)
	userID := strings.TrimSpace(m.memberID.Text())
	role := "member"
	if index := m.role.SelectedIndex(); index >= 0 && index < len(m.roleIDs) {
		role = m.roleIDs[index]
	}
	if tenantID == "" || userID == "" {
		m.teamMsg.SetText("先选择租户并填写用户 ID")
		return
	}
	m.teamMsg.SetText("正在更新成员…")
	m.run(func() dgManagerResult {
		if _, err := dgManagerCall(token, "dsh.member.set", map[string]interface{}{
			"tenant_id": tenantID, "user_id": userID, "role": role,
		}); err != nil {
			return dgManagerResult{message: err.Error(), team: true}
		}
		return dgManagerResult{message: "成员权限已更新", team: true}
	})
}

func (m *dgManagerWindow) run(work func() dgManagerResult) {
	m.setBusy(true)
	go func() {
		result := work()
		dgPostMain(func() {
			m.setBusy(false)
			m.apply(result)
		})
	}()
}

func (m *dgManagerWindow) setBusy(busy bool) {
	for _, win := range []*fltk_bridge.Window{m.loginWin, m.consoleWin, m.teamWin} {
		if win == nil {
			continue
		}
		if busy {
			win.Deactivate()
			continue
		}
		win.Activate()
	}
}

func (m *dgManagerWindow) apply(result dgManagerResult) {
	if result.clearToken {
		m.token = ""
		m.runtimeID = ""
		m.password.SetText("")
		m.present(m.loginWin)
		m.loginText.SetText(result.message)
		return
	}
	if result.token != "" {
		entered := m.token == ""
		m.token = result.token
		m.password.SetText("")
		if entered {
			m.present(m.consoleWin)
		}
	}
	if result.setRuntime {
		m.runtimeID = result.runtimeID
	}
	if result.openURL != "" {
		if err := dgHarnessOpen(result.openURL); err != nil {
			result.message = err.Error()
		}
	}
	if result.userText != "" {
		m.userText.SetText(result.userText)
	}
	if result.statusText != "" {
		m.statusText.SetText(result.statusText)
	}
	m.filling = true
	if result.tenants != nil {
		m.tenantIDs = dgFillDropdown(m.tenant, result.tenants, result.tenantID)
	}
	if result.workspaces != nil {
		m.spaceIDs = dgFillDropdown(m.workspace, result.workspaces, result.workspace)
	}
	m.filling = false
	switch {
	case result.team:
		m.teamMsg.SetText(result.message)
	case m.token != "":
		m.consoleMsg.SetText(result.message)
	case result.message != "":
		m.loginText.SetText(result.message)
	}
}

func (m *dgManagerWindow) selectedID(ids []string, menu *dropdown.UIDropdown) string {
	index := menu.SelectedIndex()
	if index < 0 || index >= len(ids) {
		return ""
	}
	return ids[index]
}

func dgFillDropdown(menu *dropdown.UIDropdown, items []dgNamedID, selected string) []string {
	names := make([]string, len(items))
	ids := make([]string, len(items))
	index := 0
	for i, item := range items {
		names[i] = dgMenuLabel(item.Name)
		ids[i] = item.ID
		if item.ID == selected {
			index = i
		}
	}
	menu.SetOptions(names)
	if len(items) > 0 {
		menu.SetSelectedIndex(index)
	}
	return ids
}

func dgMenuLabel(value string) string {
	value = strings.ReplaceAll(value, "/", "／")
	return strings.ReplaceAll(value, "&", "＆")
}

func dgLoadSession(token, tenantID string) dgManagerResult {
	raw, err := dgManagerCall(token, "dsh.context.get", map[string]interface{}{})
	if err != nil {
		return dgManagerResult{message: err.Error()}
	}
	var body struct {
		User struct {
			UserName string `json:"user_name"`
			NickName string `json:"nick_name"`
		} `json:"user"`
		Tenants []struct {
			TenantID string `json:"tenant_id"`
			Name     string `json:"name"`
		} `json:"tenants"`
		PersonalTenant struct {
			TenantID string `json:"tenant_id"`
		} `json:"personal_tenant"`
		PersonalWorkspace struct {
			WorkspaceID string `json:"workspace_id"`
		} `json:"personal_workspace"`
		Manager struct {
			RuntimeCount int `json:"runtime_count"`
		} `json:"manager"`
	}
	if err = json.Unmarshal(raw, &body); err != nil {
		return dgManagerResult{message: "管理上下文无法读取"}
	}
	if tenantID == "" {
		tenantID = body.PersonalTenant.TenantID
	}
	tenants := make([]dgNamedID, len(body.Tenants))
	for i, tenant := range body.Tenants {
		tenants[i] = dgNamedID{ID: tenant.TenantID, Name: tenant.Name}
	}
	workspaces, err := dgWorkspaceList(token, tenantID)
	if err != nil {
		return dgManagerResult{message: err.Error(), token: token}
	}
	name := body.User.NickName
	if name == "" {
		name = body.User.UserName
	}
	workspaceID := ""
	if tenantID == body.PersonalTenant.TenantID {
		workspaceID = body.PersonalWorkspace.WorkspaceID
	} else if len(workspaces) > 0 {
		workspaceID = workspaces[0].ID
	}
	return dgManagerResult{
		token:      token,
		userText:   name,
		statusText: strconv.Itoa(len(tenants)) + " 个租户，" + strconv.Itoa(body.Manager.RuntimeCount) + " 个运行实例",
		tenants:    tenants,
		tenantID:   tenantID,
		workspaces: workspaces,
		workspace:  workspaceID,
	}
}

func dgWorkspaceList(token, tenantID string) ([]dgNamedID, error) {
	raw, err := dgManagerCall(token, "dsh.workspace.list", map[string]interface{}{"tenant_id": tenantID})
	if err != nil {
		return nil, err
	}
	var listed []struct {
		WorkspaceID string `json:"workspace_id"`
		Name        string `json:"name"`
	}
	if err = json.Unmarshal(raw, &listed); err != nil {
		return nil, errors.New("工作区列表无法读取")
	}
	items := make([]dgNamedID, len(listed))
	for i, item := range listed {
		items[i] = dgNamedID{ID: item.WorkspaceID, Name: item.Name}
	}
	return items, nil
}

func dgManagerCall(token, name string, args map[string]interface{}) (json.RawMessage, error) {
	callArgs := make(map[string]interface{}, len(args)+1)
	for key, value := range args {
		callArgs[key] = value
	}
	if token != "" {
		callArgs["jwt_token"] = token
	}
	result, err := dg_api_executer.APIExecuter(context.Background(), dg_api_executer.ToolsCallMethod, map[string]interface{}{
		"name":      name,
		"arguments": callArgs,
	}, "")
	if err != nil {
		return nil, err
	}
	text := ""
	for _, item := range result.Content {
		if textItem, ok := item.(*mcp.TextContent); ok {
			text = textItem.Text
			break
		}
	}
	if result.IsError {
		var body struct {
			ErrorMsg string `json:"error_msg"`
		}
		_ = json.Unmarshal([]byte(text), &body)
		if body.ErrorMsg == "" {
			body.ErrorMsg = "调用失败"
		}
		return nil, errors.New(body.ErrorMsg)
	}
	return json.RawMessage(text), nil
}
