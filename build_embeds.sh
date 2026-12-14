#!/bin/bash
set -e

project_root=$(cd "$(dirname "$0")" && pwd)
cd "${project_root}"

dg_tmp="${project_root}/tmp"
mkdir -p "${dg_tmp}/dg-bun-tmp" "${dg_tmp}/dg-bun-cache" "${dg_tmp}/xdg-cache"

(
    cd "${project_root}/dg_web/web"
    TMPDIR="${dg_tmp}/dg-bun-tmp" \
    BUN_INSTALL_CACHE_DIR="${dg_tmp}/dg-bun-cache" \
    XDG_CACHE_HOME="${dg_tmp}/xdg-cache" \
    bun run build
)
"${project_root}/gen_test_ui.sh"
