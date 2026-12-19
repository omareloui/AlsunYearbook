// Package web holds the embedded static assets and the templ components.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var static embed.FS

// Static is the static asset tree, rooted at web/static.
var Static, _ = fs.Sub(static, "static")

// ReadStatic reads one static file.
func ReadStatic(name string) ([]byte, error) { return fs.ReadFile(Static, name) }
