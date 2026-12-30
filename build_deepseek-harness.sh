#!/bin/bash
set -e

project_root=$(cd "$(dirname "$0")" && pwd)
cd "${project_root}"

dg_tmp="${project_root}/tmp"
dg_upstream="${dg_tmp}/deepseek-harness"
dg_runtime_dir="${dg_tmp}/dg_dsh_runtime"
dg_archive="${project_root}/dg_ability/dg_ability_dsh/dg_runtime/dist/dg_dsh_runtime.tar.gz"
dg_upstream_url="https://github.com/deepseek-ai/deepseek-harness.git"
dg_upstream_ref="dsh-v0.4.0-rc.1"

mkdir -p \
    "${dg_tmp}/corepack" \
    "${dg_tmp}/pnpm-home" \
    "${dg_tmp}/pnpm-store" \
    "${dg_tmp}/pnpm-tmp" \
    "${dg_tmp}/xdg-cache" \
    "${dg_tmp}/dg-bun-tmp" \
    "${dg_tmp}/dg-bun-cache"

rm -rf "${dg_upstream}"
git clone --depth 1 --branch "${dg_upstream_ref}" "${dg_upstream_url}" "${dg_upstream}"

(
    cd "${dg_upstream}"
    COREPACK_HOME="${dg_tmp}/corepack" \
    PNPM_HOME="${dg_tmp}/pnpm-home" \
    XDG_CACHE_HOME="${dg_tmp}/xdg-cache" \
    TMPDIR="${dg_tmp}/pnpm-tmp" \
    COREPACK_ENABLE_DOWNLOAD_PROMPT=0 \
    CI=true \
    corepack pnpm install --frozen-lockfile --store-dir "${dg_tmp}/pnpm-store"

    COREPACK_HOME="${dg_tmp}/corepack" \
    PNPM_HOME="${dg_tmp}/pnpm-home" \
    XDG_CACHE_HOME="${dg_tmp}/xdg-cache" \
    TMPDIR="${dg_tmp}/pnpm-tmp" \
    COREPACK_ENABLE_DOWNLOAD_PROMPT=0 \
    CI=true \
    corepack pnpm run build
)

# 上游源码构建不编译窗口捕获 helper。这里直接跑它的 node 脚本，不经过包管理器。
dg_build_windows_app_cast() {
    local app_cast="${dg_upstream}/packages/computer-use/app-cast"
    local arch out vswhere vs vcvars out_win
    case "$(uname -m)" in
        x86_64|amd64) arch=x64 ;;
        *) echo "unsupported Windows arch $(uname -m)" >&2; exit 1 ;;
    esac
    out="${dg_tmp}/dg-app-cast/win32-${arch}"
    rm -rf "${dg_tmp}/dg-app-cast"
    mkdir -p "${out}"
    vswhere="/c/Program Files (x86)/Microsoft Visual Studio/Installer/vswhere.exe"
    if [[ ! -x "${vswhere}" ]]; then
        echo "Visual Studio installer vswhere.exe is missing" >&2
        exit 1
    fi
    vs=$("${vswhere}" -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath | tr -d '\r')
    if [[ -z "${vs}" ]]; then
        echo "MSVC x64 tools are missing" >&2
        exit 1
    fi
    vcvars="${vs}\\VC\\Auxiliary\\Build\\vcvars64.bat"
    out_win=$(cygpath -w "${out}")
    (
        cd "${app_cast}"
        MSYS2_ARG_CONV_EXCL='*' cmd.exe /d /c "call \"${vcvars}\" && node native\\build.mjs --arch ${arch} --output-directory \"${out_win}\""
    )
    if [[ ! -f "${out}/dsh-app-cast-helper.exe" || ! -f "${out}/dsh-app-cast-helper.json" || ! -f "${out}/dsh-app-cast-helper.LICENSE" ]]; then
        echo "Computer Use helper is missing app-cast outputs under ${out}" >&2
        exit 1
    fi
}

case "$(uname -s)" in
    MINGW*|MSYS*|CYGWIN*) dg_build_windows_app_cast ;;
esac

rm -rf "${dg_runtime_dir}"
TMPDIR="${dg_tmp}/dg-bun-tmp" \
BUN_INSTALL_CACHE_DIR="${dg_tmp}/dg-bun-cache" \
XDG_CACHE_HOME="${dg_tmp}/xdg-cache" \
bun run "${project_root}/scripts/dg_prepare_runtime.ts" \
    --upstream "${dg_upstream}" \
    --runtime "${dg_runtime_dir}" \
    --output "${dg_archive}"
rm -rf "${dg_runtime_dir}"
