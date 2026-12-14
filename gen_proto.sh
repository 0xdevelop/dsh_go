#!/usr/bin/env bash
# 生成 protobuf Go 代码；protoc 与 Go 工具安装目录须在 PATH 中。
set -euo pipefail

MODULE="github.com/0xdevelop/dsh_go"

echo ">>> 同步工具链版本 (从 go.mod)"
go install google.golang.org/protobuf/cmd/protoc-gen-go
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc

# gen_domain 生成指定域的 protobuf 和 gRPC 代码。
gen_domain() {
  local label="$1"
  local proto_dir="$2"
  shift 2
  local proto_files=("$@")

  if [ ${#proto_files[@]} -eq 0 ]; then
    echo "!! [${label}] gen_domain 需要至少 1 个 .proto 文件名"
    exit 1
  fi

  local proto_paths=()
  for p in "${proto_files[@]}"; do
    if [ ! -f "${proto_dir}/${p}" ]; then
      echo "!! [${label}] proto 源不存在: ${proto_dir}/${p}"
      exit 1
    fi
    proto_paths+=("${proto_dir}/${p}")
  done

  echo ">>> 生成 ${label} (${#proto_files[@]} files)"
  protoc \
    --go_out=. --go_opt=module="${MODULE}" \
    --go-grpc_out=. --go-grpc_opt=module="${MODULE}" \
    -I "${proto_dir}" \
    "${proto_paths[@]}"
  echo ">>> ${label} 完成"
}

# sync_external_proto 复制外部 proto 并更新 go_package。
sync_external_proto() {
  local src="$1"
  local dst="$2"
  local pkg="$3"

  if [ ! -f "$src" ]; then
    return 1
  fi

  mkdir -p "$(dirname "$dst")"
  cp "$src" "$dst"
  awk -v pkg="$pkg" '/^option go_package/ {
    print "option go_package = \"" pkg "\";"
    next
  } { print }' "$dst" > "${dst}.tmp" && mv "${dst}.tmp" "$dst"
}


gen_domain api_grpc \
  "dg_api/dg_api_grpc/dg_proto" \
  dg_api.proto

echo ">>> 全部完成。当前输出："
find dg_api/dg_api_grpc/dg_protobuf -name "*.pb.go" -type f | sort
