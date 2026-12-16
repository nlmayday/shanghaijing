#!/usr/bin/env bash
# 资源包根地址与皮肤（P2-D16、P2-C21，docs/architecture/assets.md §5、§6）：按环境变量改写构建好的 index.html 的两行 meta，
# 客户端运行时读它们（web/src/assets/pack-config.ts），不用重新构建。deploy.sh 在把 web/dist 放进部署包后调用。
#
#   pack_meta.sh [--dry-run] <index.html>
#
#   SHJ_PACK_BASE_URL   资源包根地址，必须以 / 结尾：http(s)://… 或相对路径（如 packs/）；不设置 = 不改（默认同域 packs/）
#   SHJ_PACK_SKIN       皮肤名（字母、数字、- 和 _）；不设置 = 不改（默认不换皮）
# --dry-run 只列出将写入的值，不改文件。
set -euo pipefail

dry_run=0
page=""
for arg in "$@"; do
  case "${arg}" in
    --dry-run) dry_run=1 ;;
    -*) echo "[pack-meta] 未知参数：${arg}" >&2; exit 2 ;;
    *) page="${arg}" ;;
  esac
done
if [[ -z "${page}" || ! -f "${page}" ]]; then
  echo "[pack-meta] 用法：pack_meta.sh [--dry-run] <index.html>" >&2
  exit 2
fi

base="${SHJ_PACK_BASE_URL:-}"
skin="${SHJ_PACK_SKIN:-}"
# 只允许 URL 里的普通字符（会写进 HTML 属性与 sed 替换），不允许 //、协议相对地址与 javascript: 之类。
if [[ -n "${base}" ]] && ! [[ "${base}" =~ ^https?://[A-Za-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9._~-]+)*/$ || "${base}" =~ ^([A-Za-z0-9._~-]+/)+$ ]]; then
  echo "[pack-meta] SHJ_PACK_BASE_URL 必须以 / 结尾，是 http(s) 地址或相对路径" >&2
  exit 2
fi
if [[ -n "${skin}" ]] && ! [[ "${skin}" =~ ^[A-Za-z0-9_-]+$ ]]; then
  echo "[pack-meta] SHJ_PACK_SKIN 只能用字母、数字、- 和 _" >&2
  exit 2
fi
if [[ -z "${base}" && -z "${skin}" ]]; then
  echo "[pack-meta] 未配置 SHJ_PACK_BASE_URL、SHJ_PACK_SKIN：index.html 不改（同域 packs/，不换皮）"
  exit 0
fi
for name in shj-pack-base shj-skin; do
  if ! grep -q "<meta name=\"${name}\" content=\"[^\"]*\" />" "${page}"; then
    echo "[pack-meta] ${page} 里没有 <meta name=\"${name}\" …>，没有改任何东西" >&2
    exit 1
  fi
done

if ((dry_run)); then
  if [[ -n "${base}" ]]; then echo "meta shj-pack-base ${base}"; fi
  if [[ -n "${skin}" ]]; then echo "meta shj-skin ${skin}"; fi
  exit 0
fi

next="$(mktemp "${page}.XXXXXX")"
expr=()
if [[ -n "${base}" ]]; then expr+=(-e "s|<meta name=\"shj-pack-base\" content=\"[^\"]*\" />|<meta name=\"shj-pack-base\" content=\"${base}\" />|"); fi
if [[ -n "${skin}" ]]; then expr+=(-e "s|<meta name=\"shj-skin\" content=\"[^\"]*\" />|<meta name=\"shj-skin\" content=\"${skin}\" />|"); fi
sed "${expr[@]}" "${page}" >"${next}"
# 写回原文件（保留它的权限，nginx 要能读），不 mv 临时文件。
cat "${next}" >"${page}"
rm -f "${next}"
echo "[pack-meta] index.html：资源包根地址 ${base:-（不改）}，皮肤 ${skin:-（不改）}"
