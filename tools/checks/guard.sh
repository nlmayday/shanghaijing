#!/usr/bin/env bash
# 公开仓库保护（P0-D02；AGENTS.md §9）：设计文档与美术原图不进 git，内网地址、口令、令牌不进 git。
#
#   guard.sh staged    提交前检查：暂存区里新增或修改的文件（tools/hooks/pre-commit 调用）
#   guard.sh tracked   持续集成：当前跟踪的全部文件，加上全部历史里出现过的路径
#
# 检查程序是 server/cmd/shj-check；环境变量 SHJ_CHECK 可指定一个已构建的二进制。
set -euo pipefail

mode="${1:-}"
repo="$(git rev-parse --show-toplevel)"
cd "${repo}"

tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

check="${SHJ_CHECK:-}"
if [[ -z "${check}" ]]; then
  check="${tmp}/shj-check"
  go -C "${repo}/server" build -o "${check}" ./cmd/shj-check
fi

case "${mode}" in
  staged)
    git diff --cached --name-only --diff-filter=ACMR > "${tmp}/paths"
    cp "${tmp}/paths" "${tmp}/files"
    ;;
  tracked)
    git ls-files > "${tmp}/files"
    { cat "${tmp}/files"; git log --all --name-only --format=; } | sort -u > "${tmp}/paths"
    ;;
  *)
    echo "usage: guard.sh staged|tracked" >&2
    exit 2
    ;;
esac

status=0
"${check}" guard -paths "${tmp}/paths" || status=1
"${check}" secrets -files "${tmp}/files" || status=1
if [[ "${status}" -ne 0 ]]; then
  echo "公开仓库检查未通过：设计文档、美术原图、内网地址和口令不能进 git（AGENTS.md §9）。" >&2
fi
exit "${status}"
