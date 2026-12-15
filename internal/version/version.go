// Package version 保存构建版本号。
//
// 默认值只是占位符。Makefile 和发布 workflow 在链接期注入实际版本：
//
//	-ldflags "-X github.com/eomecon/sift/internal/version.Version=<版本>"
//
// 直接用 `go build` 或 `go install` 编译时没有这一步，版本保持占位值。
package version

// Version 是构建版本号，链接期注入。
var Version = "0.0.0-dev"
