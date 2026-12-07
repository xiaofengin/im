// Package version 保存构建时注入的版本信息。
//
// 通过 -ldflags 注入，例如：
//
//	go build -ldflags "-X github.com/xiaofeng/im/server/pkg/version.Version=v1.0.0 \
//	  -X github.com/xiaofeng/im/server/pkg/version.Commit=$(git rev-parse --short HEAD) \
//	  -X github.com/xiaofeng/im/server/pkg/version.BuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
package version

import (
	"fmt"
	"runtime"
)

// 以下变量由构建脚本注入，默认值用于本地 go run / go build。
var (
	Version   = "dev"
	Commit    = "none"
	BuildTime = "unknown"
)

// Info 返回单行版本描述。
func Info() string {
	return fmt.Sprintf("version=%s commit=%s build_time=%s go=%s %s/%s",
		Version, Commit, BuildTime, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
