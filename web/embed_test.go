package web

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestFrontendFS(t *testing.T) {
	for _, built := range []bool{false, true} {
		files := fstest.MapFS{
			"dist-dev/index.html": {Data: []byte("setup")},
		}
		want := "setup"
		if built {
			files["dist/index.html"] = &fstest.MapFile{Data: []byte("console")}
			want = "console"
		}
		root, err := frontendFS(files)
		if err != nil {
			t.Fatal(err)
		}
		data, err := fs.ReadFile(root, "index.html")
		if err != nil || string(data) != want {
			t.Fatalf("built=%t, expected %s, got %q, err=%v", built, want, data, err)
		}
	}
}
