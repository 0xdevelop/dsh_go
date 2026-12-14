#!/bin/bash
set -e

project_root=$(cd "$(dirname "$0")" && pwd)
cd "${project_root}"

dg_tmp="${project_root}/tmp"
dg_upstream="${dg_tmp}/deepseek-harness"
dg_runtime_dir="${dg_tmp}/dg_dsh_runtime"
dg_archive="${project_root}/dg_ability/dg_ability_dsh/dg_runtime/dist/dg_dsh_runtime.tar.gz"
dg_upstream_url="git@github.com:deepseek-ai/deepseek-harness.git"
dg_upstream_ref="dsh-v0.3.0-rc.2"

mkdir -p \
    "${dg_tmp}/corepack" \
    "${dg_tmp}/pnpm-home" \
    "${dg_tmp}/pnpm-store" \
    "${dg_tmp}/pnpm-tmp" \
    "${dg_tmp}/xdg-cache" \
    "${dg_tmp}/dg-bun-tmp" \
    "${dg_tmp}/dg-bun-cache"

if [[ "${DG_SKIP_UPSTREAM_BUILD:-0}" == "1" && -f "${dg_archive}" ]]; then
    gzip -t "${dg_archive}"
    tar -tzf "${dg_archive}" >/dev/null
    echo "reuse existing DG runtime archive"
    exit 0
fi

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

rm -rf "${dg_runtime_dir}"
TMPDIR="${dg_tmp}/dg-bun-tmp" \
BUN_INSTALL_CACHE_DIR="${dg_tmp}/dg-bun-cache" \
XDG_CACHE_HOME="${dg_tmp}/xdg-cache" \
bun run "${project_root}/scripts/dg_prepare_runtime.ts" \
    --upstream "${dg_upstream}" \
    --runtime "${dg_runtime_dir}" \
    --output "${dg_archive}"
rm -rf "${dg_runtime_dir}"
