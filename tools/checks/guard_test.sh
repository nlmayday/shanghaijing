#!/usr/bin/env bash
# P0-D02 的脚本测试：在临时仓库里验证
#   1. 强行加入设计文档目录下的文件：提交前检查拒绝，持续集成的同一检查也拒绝
#   2. 形似内网地址、口令、令牌的内容被密钥扫描拒绝；.env.example 的空值不误报
#   3. 在 git worktree 里 make design-link：设计目录可读，重复执行不报错，链接不出现在 git status
#   4. 没有 SHJ_DESIGN_DIR 时 make design-link 明确提示并以非零码退出
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

export SHJ_CHECK="${tmp}/shj-check"
go -C "${root}/server" build -o "${SHJ_CHECK}" ./cmd/shj-check

fail=0
pass() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }

# 临时仓库：带上被测的脚本、Makefile 与 .gitignore，按 make hooks 的方式装钩子。
repo="${tmp}/repo"
mkdir -p "${repo}/tools/checks" "${repo}/tools/hooks"
cp "${root}/tools/checks/guard.sh" "${repo}/tools/checks/"
cp "${root}/tools/hooks/pre-commit" "${repo}/tools/hooks/"
cp "${root}/Makefile" "${root}/.gitignore" "${repo}/"
cd "${repo}"
git init -q -b main
git config user.email test@example.invalid
git config user.name test
git config commit.gpgsign false
git config core.hooksPath tools/hooks
git add -A && git commit -q -m init

# 1. 设计文档被强行加入
mkdir -p design/06_data
echo "设计原文" > design/06_data/04_config.md
git add -f design/06_data/04_config.md
if git commit -q -m "add design" 2>/dev/null; then bad "提交前检查放过了 design/ 下的文件"; else pass "提交前检查拒绝 design/ 下的文件"; fi
git commit -q --no-verify -m "bypass hook"
if tools/checks/guard.sh tracked >/dev/null 2>&1; then bad "持续集成检查放过了已提交的设计文档"; else pass "持续集成检查拒绝已提交的设计文档"; fi
git rm -q --cached design/06_data/04_config.md && git commit -q --no-verify -m "remove"
if tools/checks/guard.sh tracked >/dev/null 2>&1; then bad "持续集成检查没发现历史里的设计文档"; else pass "持续集成检查发现历史里出现过的设计文档"; fi

# 2. 密钥扫描（从新历史开始，避开上面那条设计文档历史）
rm -rf .git && git init -q -b main && git config user.email t@example.invalid && git config user.name t \
  && git config commit.gpgsign false && git config core.hooksPath tools/hooks
rm -rf design
printf '# 示例\nSHJ_DEV_HOST=\nSHJ_TEST_DATABASE_URL=\n' > .env.example
git add -A
if git commit -q -m "clean" 2>/dev/null; then pass ".env.example 的空值不误报"; else bad ".env.example 的空值被误报"; fi
ip="192"; ip="${ip}.168.7.9"
printf 'HOST=%s\n' "${ip}" > deploy.conf
git add deploy.conf
if git commit -q -m "leak" 2>/dev/null; then bad "内网地址没被拦下"; else pass "内网地址被拦下"; fi
git reset -q deploy.conf && rm deploy.conf
key="DB_PASS"; key="${key}WORD"
printf '%s=s3cretvalue123\n' "${key}" > app.env.sample
git add app.env.sample
if git commit -q -m "leak" 2>/dev/null; then bad "口令没被拦下"; else pass "口令被拦下"; fi
git reset -q app.env.sample && rm app.env.sample

# 5. 图片不进 git（用户 2026-12-16）：不在白名单的图片提交前拒绝、持续集成拒绝；白名单里的放行
mkdir -p web/shots tools/checks
printf 'fake' > web/shots/a.png
git add web/shots/a.png
if git commit -q -m "img" 2>/dev/null; then bad "提交前检查放过了不在白名单的图片"; else pass "提交前检查拒绝不在白名单的图片"; fi
git commit -q --no-verify -m "bypass hook"
if tools/checks/guard.sh tracked >/dev/null 2>&1; then bad "持续集成检查放过了已提交的图片"; else pass "持续集成检查拒绝已提交的图片"; fi
printf '# 白名单\nweb/shots/a.png\n' > tools/checks/image_allowlist.txt
git add tools/checks/image_allowlist.txt
if git commit -q -m "allow" 2>/dev/null && tools/checks/guard.sh tracked >/dev/null 2>&1; then pass "白名单里的图片放行"; else bad "白名单里的图片被拒"; fi
git rm -q web/shots/a.png && git commit -q --no-verify -m "rm img"

# 3、4. design-link
main_dir="${tmp}/main-design"
mkdir -p "${main_dir}/design/02_requirements" "${main_dir}/art/icons"
echo "readable" > "${main_dir}/design/02_requirements/00_master.md"
git worktree add -q "${tmp}/wt" -b wt
cd "${tmp}/wt"
if out="$(env -u SHJ_DESIGN_DIR make -s design-link 2>&1)"; then
  bad "没有 SHJ_DESIGN_DIR 时 design-link 返回 0"
elif [[ "${out}" == *SHJ_DESIGN_DIR* ]]; then
  pass "没有 SHJ_DESIGN_DIR 时 design-link 提示并以非零码退出"
else
  bad "没有 SHJ_DESIGN_DIR 时的提示没写变量名：${out}"
fi
if SHJ_DESIGN_DIR="${main_dir}" make -s design-link >/dev/null && [[ -r design/02_requirements/00_master.md ]]; then
  pass "design-link 后设计文档可读"
else
  bad "design-link 后设计文档不可读"
fi
if SHJ_DESIGN_DIR="${main_dir}" make -s design-link >/dev/null; then pass "重复执行 design-link 不报错"; else bad "重复执行 design-link 报错"; fi
if [[ -z "$(git status --porcelain)" ]]; then pass "链接不出现在 git status"; else bad "链接出现在 git status：$(git status --porcelain)"; fi

exit "${fail}"
