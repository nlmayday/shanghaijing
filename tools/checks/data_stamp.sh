#!/usr/bin/env bash
# P1-D22：测试缓存的外部输入戳。
#
# Go 测试缓存只跟踪模块根（server/）以内被读取的文件和被 os.Getenv 读取的环境变量；
# 测试读 server/ 以外的文件（data/config、data/schema、data/maps、proto、web 里的两份
# 公用数据）不进缓存键，改了这些文件缓存仍会命中，测试被误判通过。
# 本脚本对这些文件的内容取哈希，Makefile 把它作为 -ldflags -X 传给 go test：
# 内容变了 → 链接参数变了 → 测试二进制的构建标识变了 → 缓存失效。
#
# 用法：data_stamp.sh [-C 根目录]；环境变量 SHJ_STAMP_PATHS（空格分隔）可替换路径表（脚本测试用）。
# 新增“测试读 server/ 以外的文件”时，把路径加到下面的表里；cache_safety.sh 会扫描测试源码核对。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
if [ "${1:-}" = "-C" ]; then
	root="$(cd "$2" && pwd)"
fi

default_paths="data proto .env.example web/src/net/reconnect-policy.json web/src/i18n/locales/zh-CN.ts tools/range/supervise.sh"
paths="${SHJ_STAMP_PATHS:-${default_paths}}"

cd "${root}"
# shellcheck disable=SC2086
find ${paths} -type f -print0 | LC_ALL=C sort -z | xargs -0 shasum -a 256 | shasum -a 256 | cut -c1-16
