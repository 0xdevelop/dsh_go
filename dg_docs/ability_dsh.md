<!-- TOC -->
- [1. DSH 域定位与边界](#1-dsh-域定位与边界)
- [2. 业务流转](#2-业务流转)
- [3. 方法契约](#3-方法契约)
- [4. 数据与并发纪律](#4-数据与并发纪律)
- [5. 验收边界](#5-验收边界)
- [6. 实现进度](#6-实现进度)
<!-- /TOC -->

# 1. DSH 域定位与边界

`ability_dsh` 管理租户、成员、工作区与 DeepSeek Harness 子进程，由 `ability` 父包加载注册方法。所有业务调用经既有 `APIExecuter` 与统一门禁，方法只读取 context 中的身份，返回 value/error。

有图形界面时，管理界面是 `ability_desktop` 的 FLTK 窗口，进程内调用 `APIExecuter`，JWT 只留在该窗口内存。无图形界面时，`dg_web` 承接管理页面，复用既有 JSON-RPC Handler 的 `POST /`，JWT 保存在当前页面 origin 的 sessionStorage，随 `arguments.jwt_token` 显式传递。两种入口都不签发管理 Cookie，不接管原版 DSH 的认证或访问入口。

管理端默认端口由 `dg_config.generateDefaultConfig()` 的 `aport + 5` 得出。原版 DSH 直接监听自己的端口；默认不传 `--port`，沿用上游配置（当前 `3080`）。`runtime_port` 仅用于显式覆盖，零值保留上游配置。没有 Go 反向代理或跳回管理端的门禁。

服务启动复用已有进程封装启动原版 DSH，使用当前工作目录和上游原有环境，不要求登录管理端或创建个人工作区。管理端已有工作区实例操作仍经统一门禁，实例页面使用原版进程自己的地址；管理端退出登录不停止原版进程。

上游源码不入仓。构建时按 `build_deepseek-harness.sh` 固定的 `dsh-v0.4.0-rc.1` 克隆到 `tmp/deepseek-harness`，编完即删；Go 层只管理内嵌运行时的生命周期，不复制上游 Agent 业务实现。该版本把 `<DSH_HOME>/storages/workspace.json` 和 `schedule.json` 升到版本 3。若之后可能退回旧版，首次启动前先复制这两份文件。

# 2. 业务流转

```mermaid
sequenceDiagram
    participant UI as 管理页面
    participant Web as dg_web
    participant API as JSON-RPC / APIExecuter
    participant DSH as ability_dsh
    participant DB as SQLite
    participant Runtime as DSH 子进程
    UI->>Web: POST / tools/call
    Web->>API: 原有协议 Handler（arguments 显式携带 JWT）
    API->>API: 注册表查找、统一准入门禁
    API->>DSH: Execute(context 身份, arguments)
    DSH->>DB: 租户 / 成员 / 工作区操作
    DSH->>Runtime: 按用户和工作区启动 / 停止
    DSH-->>API: value / error
    API-->>UI: CallToolResult
    UI->>Runtime: 直接打开原版地址，不经过管理端认证
```

# 3. 方法契约

以下 JSON 为 `params.arguments` 业务部分；JWT 由统一注册表注入 schema，完整入参权威见生成的 `api_methods.md`。

## 3.1. dsh.context.get

获取当前用户的租户、个人工作区与服务状态。

```json
{}
```

- 个人租户、所有者成员、默认工作区使用同一事务创建或复用。
- 必须具有统一门禁传入的真实用户身份。

## 3.2. dsh.tenant.create

创建租户，并将当前用户设为所有者。

```json
{"name":"team"}
```

- 租户和所有者成员在同一事务写入。

## 3.3. dsh.member.set

设置已有用户在租户中的角色。

```json
{"tenant_id":"tenant-id","user_id":"user-id","role":"member"}
```

- 操作者至少为 admin；角色仅限 admin/member/viewer。
- 禁止修改个人租户成员、覆盖租户所有者角色。

## 3.4. dsh.workspace.list

列出当前用户有权限查看的租户工作区。

```json
{"tenant_id":"tenant-id"}
```

- 至少需要 viewer 权限；禁止跨租户读取。

## 3.5. dsh.workspace.create

在租户目录内创建工作区。

```json
{"tenant_id":"tenant-id","name":"project","relative_path":"project"}
```

- 至少需要 admin 权限；拒绝绝对路径、目录穿越和越界符号链接。

## 3.6. dsh.runtime.start

校验工作区权限后，复用服务启动的原版实例；没有存活实例时才启动工作区实例。已有工作区实例仅允许同一用户在同一租户、同一工作区复用，不另起第二个进程。

```json
{"tenant_id":"tenant-id","workspace_id":"workspace-id"}
```

- 至少需要 member 权限；工作区必须属于所选租户。
- 就绪后返回 runtime 和 open_url；启动失败、超时或取消时清理子进程。

## 3.7. dsh.runtime.get

读取当前用户有权限管理的运行时及其原版地址。

```json
{"runtime_id":"runtime-id"}
```

- 读取和停止工作区实例均须匹配所属用户，并复查当前租户角色至少为 member；不能仅凭 runtime_id 获得访问权。服务启动的默认实例不绑定管理账户，管理端读取和停止仍要求调用者在至少一个租户中具备 member 或更高权限。

## 3.8. dsh.runtime.stop

停止当前用户的运行时并等待进程退出。

```json
{"runtime_id":"runtime-id"}
```

- 禁止停止其他用户的运行时；正常停止超时后终止进程组。

# 4. 数据与并发纪律

- 租户、成员、工作区通过 `dg_storage.GormDB(ctx)` 访问，表结构由 model 和 AutoMigrate 管理。
- 运行时列表只表达当前存活子进程，不冒充可恢复异步任务；DSH 方法当前均为同步方法。
- 用户身份只从 `AuthenticatedUser(ctx)` 读取；业务参数和业务存储不接触 JWT。
- 运行时包在项目 tmp 中生成并完整校验后替换正式产物，禁止复用截断包。

# 5. 验收边界

- 统一入口登录、创建租户/工作区、成员授权、越权拒绝、退出 Session 撤销必须核对真实 SQLite 状态。
- 必须启动真实内嵌 DSH，验证无管理登录态仍可直接访问；管理登录、退出不影响原版访问；停止服务后确认子进程与监听均关闭。
- 页面操作需要单独浏览器验收；模型推理、真实邮件送达、跨平台桌面操作不由 HTTP/SQLite 检查代替。
- 所有测试数据和缓存位于 tmp，测试服务与子进程必须结束。

# 6. 实现进度

- [x] ✅ ACCEPTED — DSH 方法统一注册，旧业务 HTTP 入口移除，既有执行器保持不变；真实统一调用链与旧入口拒绝已验证。
- [x] ✅ ACCEPTED — 真实 HTTP / SQLite / DSH 启停链路与越权、显式无效 JWT、门禁关闭无身份、重复工作区失败路径已验证；Chrome 完成登录、创建租户/工作区、刷新读取、启动、停止和退出，进程无残留。
- [x] ✅ ACCEPTED — 内嵌运行时包完整性修复，打包改为临时生成、校验后替换；重新生成的包已用于真实 DSH 启动。
- [x] ✅ ACCEPTED — DSH 代理与管理 Cookie 门禁已移除。真实进程确认默认管理端为 aport + 5，原版未传 --port 并监听 3080；egolite 验证无管理登录态直达原版、管理登录退出不影响原版；SQLite 会话撤销和进程回收通过。
- [ ] ⬜ TODO — 使用有效模型配置验收真实 Agent 任务执行。
- [ ] ⬜ TODO — 三平台桌面托盘与发布包验收。

- [ ] ⬜ TODO — 原版 PWA 安装与离线行为尚未验收；原代理 Cookie 门禁已移除。
