package httpapi

import (
	"io/fs"
	"net/http"
	"path"
)

// noListing は、配布物の置き場所のうち、index.html のないディレクトリを、ないものとして扱う。
//
// http.FileServer は、既定で、そのようなディレクトリを指す要求に、ファイルの一覧を返す。
// 一覧を返さず、ない配布物と同じ応答(404)にするためである。
type noListing struct {
	files http.FileSystem
}

var _ http.FileSystem = noListing{}

// Open は、ファイルと、index.html のあるディレクトリを、そのまま開く。
func (n noListing) Open(name string) (http.File, error) {
	f, err := n.files.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !info.IsDir() {
		return f, nil
	}
	index, err := n.files.Open(path.Join(name, "index.html"))
	if err != nil {
		_ = f.Close()
		return nil, fs.ErrNotExist
	}
	_ = index.Close()
	return f, nil
}
