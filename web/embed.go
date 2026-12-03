// Package web embeds the built frontend. Vite writes to dist/app; dist/.keep
// is committed so the embed pattern always matches and the Go code builds
// (and tests run) before the frontend has been built.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// App returns the built frontend, or nil if it hasn't been built.
func App() fs.FS {
	sub, err := fs.Sub(dist, "dist/app")
	if err != nil {
		return nil
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil
	}
	return sub
}
