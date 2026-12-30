#!/bin/bash
set -e

project_root=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
cd "${project_root}"

# 锁随文件描述符关闭而释放，第二次构建不得清理正在使用的目录。
exec 9<build_prepare.sh
if [[ "$(uname -s)" == Darwin ]]; then
    lockf -t 0 9
elif ! flock -n 9; then
    echo "cannot acquire build_prepare.sh lock" >&2
    exit 1
fi

if [[ -L tmp ]]; then
    echo "refusing to clean a symlinked tmp directory" >&2
    exit 1
fi
mkdir -p tmp

dg_clean_build_cache() {
    rm -rf -- tmp/{deepseek-harness,dg_dsh_runtime,dsh-runtime-stage,dg-node-official,dg-app-cast} \
        tmp/{corepack,pnpm-home,pnpm-store,pnpm-tmp,xdg-cache} \
        tmp/{dg,frontend,test-ui}-bun-{tmp,cache}
    rm -f -- tmp/dg_dsh_runtime.[0-9]*.tar{,.gz}
}

# 只清旧脚本在本项目创建的 Go 缓存。
if [[ -d tmp/go-mod-cache && ! -L tmp/go-mod-cache ]]; then
    GOMODCACHE="${project_root}/tmp/go-mod-cache" go clean -modcache
fi
rm -rf -- tmp/go-cache tmp/go-tmp
mkdir -p tmp/go-tmp

(
    dg_clean_build_cache
    trap dg_clean_build_cache EXIT
    bash "${project_root}/build_embeds.sh"
    bash "${project_root}/build_deepseek-harness.sh"
    bash "${project_root}/gen_frontend.sh"
)
