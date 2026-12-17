package web

import (
	"embed"
	"errors"
	"io/fs"
)

// dist-dev 始终随源码存在，使尚未生成 dist 的工作区也能直接编译。
// 静态服务只挂载选中的子目录。
//
//go:embed all:dist*
var Dist embed.FS

func frontendFS(files fs.FS) (fs.FS, error) {
	dir := "dist"
	if _, err := fs.Stat(files, "dist/index.html"); errors.Is(err, fs.ErrNotExist) {
		dir = "dist-dev"
	} else if err != nil {
		return nil, err
	}
	return fs.Sub(files, dir)
}
