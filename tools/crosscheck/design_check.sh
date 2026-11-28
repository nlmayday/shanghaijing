#!/usr/bin/env bash
# make design-check（P0-D13，P0-G09）：
#   1. 调用 tools/equipment_growth_validator.py --json（不修改该脚本），失败时原样显示它的报告；
#   2. 三方交叉核对：该脚本从设计文档表格算出的值、A 与 B 线 testdata 期望值、shj-sim crossvalues
#      从正式配置算出的值；差异清单不为空时退出码非零。报表写到 reports/。
# 设计文档目录不存在时提示先执行 make design-link 并以非零码退出（持续集成由 make ci 跳过本目标）。
set -euo pipefail

root="${SHJ_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}"
cd "${root}"

if [ ! -d design ]; then
	echo "design-check：设计文档目录 design/ 不存在。在 git worktree 里先执行 make design-link（持续集成里 make ci 跳过本目标）。" >&2
	exit 2
fi

# 校验脚本只在开发机上：本目录没有时取 design/ 链接所在的主检出目录里的同名文件。
validator="tools/equipment_growth_validator.py"
if [ ! -f "${validator}" ]; then
	main="$(cd "$(dirname "$(python3 -I -c 'import os,sys; print(os.path.realpath(sys.argv[1]))' design)")" && pwd)"
	validator="${main}/tools/equipment_growth_validator.py"
fi
if [ ! -f "${validator}" ]; then
	echo "design-check：找不到 tools/equipment_growth_validator.py（本目录与主检出目录都没有）。" >&2
	exit 2
fi

reports="${root}/reports"
mkdir -p "${reports}"

set +e
python3 -I "${validator}" --json >"${reports}/design-validator.json"
code=$?
set -e
if [ "${code}" -ne 0 ]; then
	cat "${reports}/design-validator.json"
	echo "design-check：设计文档校验脚本未通过（退出码 ${code}），报告如上。" >&2
	exit 1
fi
echo "设计文档校验脚本：通过（${reports}/design-validator.json）"

python3 -I tools/crosscheck/collect_design.py --validator "${validator}" >"${reports}/crosscheck-design.json"
python3 -I tools/crosscheck/collect_expect.py --rules server/internal/rules >"${reports}/crosscheck-expect.json"
go -C server run ./cmd/shj-sim crossvalues -config "${root}/data/config" -out /dev/null -json "${reports}/crosscheck-config.json"
python3 -I tools/crosscheck/crosscheck.py "${reports}/crosscheck-design.json" "${reports}/crosscheck-expect.json" \
	"${reports}/crosscheck-config.json" --out "${reports}/design-check.md"
