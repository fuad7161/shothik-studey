// Package web embeds templates, static assets and the frontend prototype into the binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:prototype all:static all:templates
var files embed.FS

// Prototype is the static, frontend-only demo (web/prototype), served at /demo/.
func Prototype() fs.FS { sub, _ := fs.Sub(files, "prototype"); return sub }

// Static holds production assets (htmx, alpine, css, js), served under /static/.
func Static() fs.FS { sub, _ := fs.Sub(files, "static"); return sub }

// Templates holds the html/template files (admin/*.html).
func Templates() fs.FS { sub, _ := fs.Sub(files, "templates"); return sub }
