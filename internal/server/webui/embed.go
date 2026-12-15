package webui

import (
	"embed"
	"errors"
	"io/fs"
)

//go:embed all:dist
var embedded embed.FS

// placeholder is served when the SPA was not built into dist/ (make web): a
// page saying so, instead of a server that refuses to start.
//
//go:embed placeholder
var placeholder embed.FS

// distFS returns the embedded build rooted at dist/, or the placeholder when
// the build has no index.html.
func distFS() (fs.FS, error) {
	fsys, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil, err
	}
	if _, err := fs.Stat(fsys, indexFile); errors.Is(err, fs.ErrNotExist) {
		return fs.Sub(placeholder, "placeholder")
	}
	return fsys, nil
}
