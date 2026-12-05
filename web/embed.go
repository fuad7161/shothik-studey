// Package web embeds the static assets and the frontend prototype into the binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:prototype all:static
var files embed.FS

// Prototype is the static, frontend-only demo (web/prototype).
func Prototype() fs.FS { sub, _ := fs.Sub(files, "prototype"); return sub }

// Static holds production assets (htmx, alpine, css), served under /static/.
func Static() fs.FS { sub, _ := fs.Sub(files, "static"); return sub }
