#!/usr/bin/env bash
# 资源包上传对象存储（P2-D16，docs/architecture/assets.md §5）。deploy.sh 的 packs 步骤调用，也可单独执行。
#
#   publish_packs.sh [--dry-run] [资源包目录]     目录默认 web/public/packs（make assets 的产物）
#
# 顺序由 tools/placeholder 的 plan 给出：先全部图片，再帧表与其余数据，再皮肤清单，最后 manifest.json，
# 保证清单生效时它引用的文件都已在桶里。带内容哈希的文件永久缓存，清单与不带哈希的文件 no-cache。
# 旧文件不删：旧客户端还可能在用。
#
# 目标与密钥只走环境变量（示例见 .env.example，不进 git）：
#   SHJ_PACKS_S3_URI               上传目标，S3 兼容地址，例如 s3://<桶>/shj/packs；不设置 = 不上传，资源包随站点同域部署
#   SHJ_PACKS_S3_ENDPOINT          S3 兼容服务的接入地址（如 OSS 的 S3 兼容端点），https://…；AWS S3 可不设
#   SHJ_PACKS_REGION               区域，可不设
#   SHJ_PACKS_ACCESS_KEY_ID        访问密钥 ID
#   SHJ_PACKS_SECRET_ACCESS_KEY    访问密钥
# 上传用 aws CLI（aws s3 cp）；密钥只经环境变量传给它，不上命令行。--dry-run 只列出上传顺序，不需要 aws 与密钥。
set -euo pipefail

dry_run=0
dir=""
for arg in "$@"; do
  case "${arg}" in
    --dry-run) dry_run=1 ;;
    -*) echo "[packs] 未知参数：${arg}" >&2; exit 2 ;;
    *) dir="${arg}" ;;
  esac
done

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dir="${dir:-${root}/web/public/packs}"
uri="${SHJ_PACKS_S3_URI:-}"
endpoint="${SHJ_PACKS_S3_ENDPOINT:-}"
region="${SHJ_PACKS_REGION:-}"

require_plain() {
  if [[ ! "$2" =~ $3 ]]; then echo "[packs] $1 的值不受支持" >&2; exit 2; fi
}
if [[ -n "${uri}" ]]; then require_plain SHJ_PACKS_S3_URI "${uri}" '^s3://[a-z0-9][a-z0-9.-]*[a-z0-9](/[A-Za-z0-9._-]+)*/?$'; fi
if [[ -n "${endpoint}" ]]; then require_plain SHJ_PACKS_S3_ENDPOINT "${endpoint}" '^https://[A-Za-z0-9.-]+(:[0-9]+)?/?$'; fi
if [[ -n "${region}" ]]; then require_plain SHJ_PACKS_REGION "${region}" '^[a-z0-9-]+$'; fi

if [[ -z "${uri}" && "${dry_run}" == 0 ]]; then
  echo "[packs] 未配置对象存储（SHJ_PACKS_S3_URI）：不上传，资源包随站点同域部署（packs/）"
  exit 0
fi
if [[ ! -f "${dir}/manifest.json" ]]; then
  echo "[packs] ${dir} 没有 manifest.json：先执行 make assets" >&2
  exit 1
fi

plan="$(node "${root}/tools/placeholder/src/cli.ts" plan --out "${dir}")"
uri="${uri%/}"

if ((dry_run)); then
  echo "target ${uri:-未配置（SHJ_PACKS_S3_URI），实际部署时不上传、同域部署}"
  while IFS=$'\t' read -r file cache type; do
    [[ -z "${file}" ]] && continue
    echo "upload ${file} cache=${cache} type=${type}"
  done <<<"${plan}"
  exit 0
fi

if ! command -v aws >/dev/null 2>&1; then
  echo "[packs] 配置了 SHJ_PACKS_S3_URI 但本机没有 aws CLI：没有上传任何文件" >&2
  exit 1
fi
if [[ -z "${SHJ_PACKS_ACCESS_KEY_ID:-}" || -z "${SHJ_PACKS_SECRET_ACCESS_KEY:-}" ]]; then
  echo "[packs] 缺 SHJ_PACKS_ACCESS_KEY_ID 或 SHJ_PACKS_SECRET_ACCESS_KEY：没有上传任何文件" >&2
  exit 1
fi
extra=()
if [[ -n "${endpoint}" ]]; then extra+=(--endpoint-url "${endpoint}"); fi
if [[ -n "${region}" ]]; then extra+=(--region "${region}"); fi

count=0
while IFS=$'\t' read -r file cache type; do
  [[ -z "${file}" ]] && continue
  AWS_ACCESS_KEY_ID="${SHJ_PACKS_ACCESS_KEY_ID}" AWS_SECRET_ACCESS_KEY="${SHJ_PACKS_SECRET_ACCESS_KEY}" \
    aws s3 cp --only-show-errors ${extra[@]+"${extra[@]}"} --cache-control "${cache}" --content-type "${type}" \
    "${dir}/${file}" "${uri}/${file}"
  count=$((count + 1))
done <<<"${plan}"
echo "[packs] 已上传 ${count} 个文件到对象存储（manifest.json 最后）"
