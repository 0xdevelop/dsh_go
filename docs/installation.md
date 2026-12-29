# 下载安装与命令行安装

从 [GitHub Releases](https://github.com/0xdevelop/dsh_go/releases/latest) 选择正式版。下表适用于包含这些文件的版本。构建会生成安装文件和清单，软件源收录由各渠道维护者完成。首次分发前先核对页面上的实际资产。

| 平台 | 点击下载 | 命令行安装 | 运行方式 |
| --- | --- | --- | --- |
| Ubuntu 服务 amd64、arm64 | 对应架构的 `.deb` | APT 本地包，或已收录的 APT 源 | systemd 无桌面服务，程序在 `/dsh_go` |
| Linux 桌面 amd64、arm64 | 解压 `dsh_go_linux_<架构>_desktop_release_*.zip` | 在图形会话中进入解压目录运行 `./dsh_go/dsh_go` | 带窗口的桌面程序 |
| macOS Apple Silicon | 打开 `dsh_go_release_*_darwin_arm64.dmg`，把应用拖到“应用程序” | Homebrew Cask 安装同一份 DMG | 带窗口的桌面程序 |
| Windows x64 | 解压 `dsh_go_release_*_windows_amd64.zip` | WinGet 按清单安装 ZIP 内的 `dsh_go/dsh_go.exe` | 带窗口的桌面程序 |

Linux 服务 ZIP 仍可用 `install_dsh_go.sh` 手动安装。同一安装目录只选一种管理方式。APT 安装后不要再用 ZIP 脚本或 `update`、`rollback` 接管。

管理端默认端口是 `17006`，前端页面是 `17007`。原版 DSH 仍使用自己的端口，默认 `3080`。

## 命令

```bash
dsh_go help
dsh_go version
dsh_go seed --config /dsh_go/conf/config.yaml
```

`update` 和 `rollback` 只用于 Linux 上手动安装的 ZIP 服务包。macOS 用 Homebrew，Windows 用 WinGet，Ubuntu 软件包用 APT。

```bash
sudo /dsh_go/dsh_go update
sudo /dsh_go/dsh_go rollback
```

无终端时加 `-y`。升级前会按 Release 附件的 SHA-256 核对下载内容，并在同目录留下 `dsh_go.bak_<时间>`。

## Ubuntu

已有 ZIP 手动安装时，先备份 `/dsh_go/conf` 和数据，再停用并迁出旧程序及其 systemd 单元。未收录到软件源时，下载当前架构的正式版 DEB。

```bash
repo=https://github.com/0xdevelop/dsh_go
latest=$(curl -fsSL -o /dev/null -w '%{url_effective}' "$repo/releases/latest") &&
tag=${latest##*/} &&
deb="dsh-go_${tag#v}_$(dpkg --print-architecture).deb" &&
curl -fL "$repo/releases/download/$tag/$deb" -o "$deb"
```

在只放有本次下载包的目录中核对来源与文件名，再安装。

```bash
sudo apt install ./dsh-go_*_"$(dpkg --print-architecture)".deb
```

首次安装不会自动启动服务。先检查 `/dsh_go/conf/config.yaml`。确认配置后启动。

```bash
sudo systemctl enable --now dsh_go.service
systemctl status dsh_go.service
dsh_go version
```

升级时安装新版 DEB。配置由 dpkg 作为 conffile 管理，升级后只重启已经运行的服务。卸载用 `sudo apt remove dsh-go`，清除配置用 `sudo apt purge dsh-go`。卸载前备份数据。

### 通过 apt-hub 分发

项目负责发布两份正式版 DEB。已有 [apt-hub](https://github.com/0xdevelop/apt-hub) 可索引上游资产并签署 APT 仓库元数据。收录前请使用本地 DEB。

维护者在两个 DEB 已经出现在公开的 latest Release 后，在 apt-hub 仓库执行。

```bash
bash scripts/add_package.sh --id dsh-go --repository 0xdevelop/dsh_go \
  --package dsh-go --description 'dsh_go 无桌面服务' \
  --source-url https://github.com/0xdevelop/dsh_go --license BSD-3-Clause \
  --arch 'amd64=^dsh-go_[0-9]+\.[0-9]+\.[0-9]+_amd64\.deb$' \
  --arch 'arm64=^dsh-go_[0-9]+\.[0-9]+\.[0-9]+_arm64\.deb$'
```

待维护者完成源发布后，按 [apt-hub 的加源说明](https://github.com/0xdevelop/apt-hub#apt-hub-add-source)安装。确认 `apt-cache policy dsh-go` 的候选版本与来源，再安装或升级。

```bash
sudo apt update
apt-cache policy dsh-go
sudo apt install dsh-go
```

## macOS

当前正式包只有 Apple Silicon。已有发布方 tap 时，使用发布方提供的完整名称执行 `brew install --cask <组织>/<tap>/dsh-go`。未发布 tap 时，可用正式版附带的 `dsh-go.rb` 在本机建立 tap。Cask 是可执行的 Ruby 文件，先核对来源、下载地址和 SHA-256。

```bash
curl -fL https://github.com/0xdevelop/dsh_go/releases/latest/download/dsh-go.rb -o dsh-go.rb && cat dsh-go.rb
```

以下命令在下载目录执行。只在没有 `local/packages` 时创建一次。

```bash
brew tap | grep -qx local/packages || HOMEBREW_DEVELOPER=1 brew tap-new --no-git local/packages
cp dsh-go.rb "$(brew --repository local/packages)/Casks/"
brew trust --cask local/packages/dsh-go
brew install --cask local/packages/dsh-go
```

本地 tap 升级前先用新版 Cask 替换同名文件，再运行 `brew upgrade --cask local/packages/dsh-go`。卸载用 `brew uninstall --cask local/packages/dsh-go`。

## Windows

已收录后可用 `winget install --exact --id 0xdevelop.dsh-go`。收录前，从 Release 下载 `0xdevelop.dsh-go.yaml`，核对安装地址和 SHA-256。清单引用 ZIP 内的 `dsh_go/dsh_go.exe`。

```powershell
Invoke-WebRequest 'https://github.com/0xdevelop/dsh_go/releases/latest/download/0xdevelop.dsh-go.yaml' -OutFile .\0xdevelop.dsh-go.yaml
Get-Content .\0xdevelop.dsh-go.yaml
```

本地安装清单受系统策略控制。若管理员允许使用并且尚未启用，可在管理员 PowerShell 中执行 `winget settings --enable LocalManifestFiles`。在普通 PowerShell 的下载目录执行：

```powershell
winget validate --manifest .\0xdevelop.dsh-go.yaml
winget install --manifest .\0xdevelop.dsh-go.yaml
```

升级前退出程序，备份配置与数据，下载新版清单，运行 `winget upgrade --manifest .\0xdevelop.dsh-go.yaml`。卸载用 `winget uninstall --exact --id 0xdevelop.dsh-go`。

## 从 DSH 0.3 升到 0.4

本版本内嵌 DeepSeek Harness `dsh-v0.4.0-rc.1`。首次启动会把 `<DSH_HOME>/storages/workspace.json` 和 `schedule.json` 升到版本 3。更早的 DSH 读到改写后的文件会拒绝启动。若之后可能退回旧版，先停止服务，再复制这两份文件。回退时先停止应用，再恢复副本。

## 签名与来源

- APT 可以安装本地 DEB。使用软件源时仍须验证仓库的签名索引。
- macOS 可以生成未使用 Developer ID 的 DMG 和自有 Cask。Gatekeeper 仍可能阻止打开。不要为此关闭系统安全保护。
- Windows 可以为未签名 EXE 生成 WinGet 清单。SmartScreen 或组织策略可能提示或拦截。

校验值用于确认下载内容与清单一致。无法确认发布来源时请停止安装。
