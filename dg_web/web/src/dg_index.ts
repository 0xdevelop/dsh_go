type DGTenant = { tenant_id: string; name: string; personal: boolean };
type DGWorkspace = { workspace_id: string; tenant_id: string; name: string };
type DGContext = {
  user: { user_id: string; user_name: string; nick_name: string };
  tenants: DGTenant[];
  personal_tenant: DGTenant;
  personal_workspace: DGWorkspace;
  manager: { runtime_count: number };
};

const dgByID = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const dgLogin = dgByID<HTMLElement>("dg-login");
const dgConsole = dgByID<HTMLElement>("dg-console");
const dgMessage = dgByID<HTMLElement>("dg-message");
const dgTenant = dgByID<HTMLSelectElement>("dg-tenant");
const dgWorkspace = dgByID<HTMLSelectElement>("dg-workspace");
let dgContext: DGContext | undefined;

async function dgRequest<T>(name: string, args: Record<string, unknown> = {}): Promise<T> {
  const token = sessionStorage.getItem("dg_manager_token");
  if (token) args = { jwt_token: token, ...args };
  const response = await fetch("/", {
    credentials: "omit",
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ jsonrpc: "2.0", id: crypto.randomUUID(), method: "tools/call", params: { name, arguments: args } }),
  });
  const wire = await response.json();
  if (!response.ok || wire.error) throw new Error(wire.error?.message ?? `请求失败 ${response.status}`);
  const content = wire.result?.content?.find((item: { type: string }) => item.type === "text");
  if (!content) throw new Error("服务未返回调用结果");
  const value = JSON.parse(content.text);
  if (wire.result.isError) throw new Error(value.error_msg ?? "调用失败");
  return value as T;
}

function dgSetMessage(message = "") { dgMessage.textContent = message; }

async function dgLoadContext() {
  try {
    dgContext = await dgRequest<DGContext>("dsh.context.get");
    dgLogin.hidden = true;
    dgConsole.hidden = false;
    dgByID<HTMLElement>("dg-logout").hidden = false;
    dgByID<HTMLElement>("dg-user").textContent = dgContext.user.nick_name || dgContext.user.user_name;
    dgByID<HTMLElement>("dg-status").textContent = `${dgContext.tenants.length} 个租户，${dgContext.manager.runtime_count} 个运行实例`;
    dgTenant.replaceChildren(...dgContext.tenants.map((tenant) => new Option(tenant.name, tenant.tenant_id)));
    dgTenant.value = dgContext.personal_tenant.tenant_id;
    await dgLoadWorkspaces();
  } catch {
    dgLogin.hidden = false;
    dgConsole.hidden = true;
    dgByID<HTMLElement>("dg-logout").hidden = true;
  }
}

async function dgLoadWorkspaces() {
  const dgSelectedTenant = dgTenant.value;
  if (!dgSelectedTenant) return;
  const dgWorkspaces = await dgRequest<DGWorkspace[]>("dsh.workspace.list", { tenant_id: dgSelectedTenant });
  dgWorkspace.replaceChildren(...dgWorkspaces.map((workspace) => new Option(workspace.name, workspace.workspace_id)));
  if (dgContext && dgSelectedTenant === dgContext.personal_tenant.tenant_id) dgWorkspace.value = dgContext.personal_workspace.workspace_id;
}

dgByID<HTMLFormElement>("dg-login-form").addEventListener("submit", async (event) => {
  event.preventDefault(); dgSetMessage();
  try {
    const login = await dgRequest<{ jwt_token: string }>("auth.login.email", { login_method:"password", email:dgByID<HTMLInputElement>("dg-email").value, password:dgByID<HTMLInputElement>("dg-password").value });
    sessionStorage.setItem("dg_manager_token", login.jwt_token);
    dgByID<HTMLInputElement>("dg-password").value = "";
    await dgLoadContext();
  } catch (error) { dgSetMessage(error instanceof Error ? error.message : String(error)); }
});

dgTenant.addEventListener("change", () => dgLoadWorkspaces().catch((error) => dgSetMessage(String(error))));

dgByID<HTMLButtonElement>("dg-open").addEventListener("click", async () => {
  dgSetMessage("正在启动原版 DeepSeek Harness…");
  try {
    const dgResult = await dgRequest<{ open_url:string; runtime: { runtime_id: string } }>("dsh.runtime.start", { tenant_id:dgTenant.value, workspace_id:dgWorkspace.value });
    sessionStorage.setItem("dg_runtime_id", dgResult.runtime.runtime_id);
    const dgURL = new URL(dgResult.open_url);
    dgURL.hostname = window.location.hostname;
    window.location.assign(dgURL.href);
  } catch (error) { dgSetMessage(error instanceof Error ? error.message : String(error)); }
});

dgByID<HTMLButtonElement>("dg-stop").addEventListener("click", async () => {
  try { await dgRequest("dsh.runtime.stop", { runtime_id: sessionStorage.getItem("dg_runtime_id") ?? "" }); sessionStorage.removeItem("dg_runtime_id"); dgSetMessage("当前 DSH 已停止"); await dgLoadContext(); }
  catch (error) { dgSetMessage(error instanceof Error ? error.message : String(error)); }
});

dgByID<HTMLButtonElement>("dg-logout").addEventListener("click", async () => {
  try { await dgRequest("auth.logout"); sessionStorage.removeItem("dg_manager_token"); sessionStorage.removeItem("dg_runtime_id"); window.location.assign("/"); }
  catch (error) { dgSetMessage(error instanceof Error ? error.message : String(error)); }
});

dgByID<HTMLFormElement>("dg-tenant-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  try { await dgRequest("dsh.tenant.create", { name:dgByID<HTMLInputElement>("dg-tenant-name").value }); await dgLoadContext(); }
  catch (error) { dgSetMessage(error instanceof Error ? error.message : String(error)); }
});

dgByID<HTMLFormElement>("dg-workspace-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  try {
    await dgRequest("dsh.workspace.create", { tenant_id:dgTenant.value, name:dgByID<HTMLInputElement>("dg-workspace-name").value, relative_path:dgByID<HTMLInputElement>("dg-workspace-path").value });
    await dgLoadWorkspaces();
  } catch (error) { dgSetMessage(error instanceof Error ? error.message : String(error)); }
});

dgByID<HTMLFormElement>("dg-member-form").addEventListener("submit", async (event) => {
  event.preventDefault(); dgSetMessage();
  const dgUserID = dgByID<HTMLInputElement>("dg-member-user-id");
  try {
    await dgRequest("dsh.member.set", {
      tenant_id: dgTenant.value, user_id: dgUserID.value, role: dgByID<HTMLSelectElement>("dg-member-role").value,
    });
    dgUserID.value = "";
    dgSetMessage("成员权限已更新");
  } catch (error) { dgSetMessage(error instanceof Error ? error.message : String(error)); }
});

void dgLoadContext();
