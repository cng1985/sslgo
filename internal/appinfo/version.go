package appinfo

// Version 是发布版本。构建脚本可用 -ldflags -X sslplatform/internal/appinfo.Version=... 覆盖。
var Version = "1.0.0"

// Commit 和 BuildTime 由发布脚本在链接时写入。
var Commit = "unknown"
var BuildTime = "unknown"
