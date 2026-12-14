#!/bin/bash
set -e

project_root=$(cd "$(dirname "$0")" && pwd)
cd "${project_root}"

bash "${project_root}/build_embeds.sh"
bash "${project_root}/build_deepseek-harness.sh"
bash "${project_root}/gen_frontend.sh"
rm -rf "${project_root}/tmp/deepseek-harness"
