#!/usr/bin/env bash
# 在开发机上执行迁移（deploy.sh 的 migrate 步骤经 ssh 标准输入送来，在部署目录里运行）。
#
#   SHJ_MIGRATE_WAIT_S=<秒> migrate_wait.sh <compose 项目名>
#
# 迁移容器后台运行（compose run -d），再轮询容器状态等它退出，不依赖附着流：colima 下 compose run 的
# 附着流曾在容器退出后一直不返回，部署卡死二十多分钟（2026-12-15）。等待上限来自 deploy/deploy.conf。
# 只有容器在上限内退出且退出码为 0 才算成功；超时、退出码非 0、取不到退出码一律按失败返回 1，
# 由 deploy.sh 判定不切换版本。无论成败，都把容器日志打到输出里，再删掉容器。
# 开发机的 bash 是 macOS 自带的 3.2，不用新语法。
set -uo pipefail

project="${1:-}"
wait_s="${SHJ_MIGRATE_WAIT_S:-}"
poll_s="${SHJ_MIGRATE_POLL_S:-1}"

if [[ ! "${project}" =~ ^[a-z0-9][a-z0-9_-]*$ ]]; then
  echo "[migrate] compose 项目名不受支持：${project}" >&2
  exit 2
fi
if [[ ! "${wait_s}" =~ ^[1-9][0-9]*$ ]]; then
  echo "[migrate] SHJ_MIGRATE_WAIT_S 必须是正整数秒（见 deploy/deploy.conf），现在是「${wait_s}」" >&2
  exit 2
fi
if [[ ! "${poll_s}" =~ ^[0-9]+$ ]]; then
  echo "[migrate] SHJ_MIGRATE_POLL_S 必须是非负整数秒" >&2
  exit 2
fi

name="${project}-migrate"
docker rm -f "${name}" >/dev/null 2>&1 || true

if ! docker compose run -d --no-deps --name "${name}" gameserver migrate >/dev/null; then
  echo "[migrate] 没能启动迁移容器" >&2
  docker rm -f "${name}" >/dev/null 2>&1 || true
  exit 1
fi

status=""
deadline=$((SECONDS + wait_s))
while :; do
  status="$(docker inspect -f '{{.State.Status}}' "${name}" 2>/dev/null || true)"
  if [[ "${status}" == exited || "${status}" == dead ]]; then break; fi
  if ((SECONDS >= deadline)); then break; fi
  sleep "${poll_s}"
done

code=""
if [[ "${status}" == exited || "${status}" == dead ]]; then
  code="$(docker inspect -f '{{.State.ExitCode}}' "${name}" 2>/dev/null || true)"
fi

echo "[migrate] 迁移容器日志："
docker logs "${name}" 2>&1 || echo "[migrate] 取不到容器日志"
docker rm -f "${name}" >/dev/null 2>&1 || true

if [[ "${status}" != exited && "${status}" != dead ]]; then
  echo "[migrate] 迁移容器 ${wait_s} 秒内没有退出（超时，状态「${status}」），按失败处理" >&2
  exit 1
fi
if [[ ! "${code}" =~ ^[0-9]+$ ]]; then
  echo "[migrate] 取不到迁移容器的退出码，按失败处理" >&2
  exit 1
fi
if [[ "${code}" != 0 ]]; then
  echo "[migrate] 迁移退出码 ${code}，按失败处理" >&2
  exit 1
fi
echo "[migrate] 迁移完成"
