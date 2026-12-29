package main

import (
	"errors"
	"strings"
)

// The local test range (make range, P1-D15) keeps everything in memory
// (persist/memstore). Red line: no asset produced there may ever reach a
// dev-host database. The guard has two halves:
//
//   - the build make build and make deploy produce has no range and no
//     in-memory storage: "range" and SHJ_STORAGE=memory stop the process at
//     startup (range_off.go), and it does not link persist/memstore;
//   - the shjrange build (make range) runs only "range": serve and migrate,
//     the commands that open PostgreSQL and Redis, are refused, and range
//     never reads SHJ_DATABASE_URL or SHJ_REDIS_URL (range_on.go).
const (
	// rangeBuildTag is the build tag of the range build.
	rangeBuildTag = "shjrange"
	// envStorage asks for a storage kind; only storageMemory is recognised,
	// and only to refuse it outside the range build.
	envStorage    = "SHJ_STORAGE"
	storageMemory = "memory"
)

var (
	errNoRangeBuild = errors.New("本构建不含本机试验场与内存存储（只在 -tags " + rangeBuildTag +
		" 的构建里，由 make range 构建；开发机与正式部署的构建不能打开内存存储）")
	errRangeOnly = errors.New("这是本机试验场构建（-tags " + rangeBuildTag +
		"）：只运行 range，不执行 serve、migrate，不连数据库与 Redis")
)

// guardStorage refuses in-memory storage in a build without the range.
func guardStorage(getenv func(string) string) error {
	if strings.EqualFold(strings.TrimSpace(getenv(envStorage)), storageMemory) && !rangeBuild {
		return errNoRangeBuild
	}
	return nil
}
