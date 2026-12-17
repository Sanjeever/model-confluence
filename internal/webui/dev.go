//go:build !embedded_ui

package webui

import (
	"io/fs"
	"testing/fstest"
)

func assetsFS() fs.FS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<!doctype html>
<html lang="en">
<head><meta charset="UTF-8"><title>Model Confluence</title></head>
<body>
<p>The API is running. Run <code>pnpm dev:web</code> from the repository root to start the console.</p>
<p lang="zh-CN">后端已启动。在仓库根目录运行 <code>pnpm dev:web</code> 启动管理后台。</p>
</body>
</html>
`)},
	}
}
