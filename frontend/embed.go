// Package frontend is the status page. The files are built into the binary.
package frontend

import "embed"

//go:embed index.html app.js style.css
var Files embed.FS
