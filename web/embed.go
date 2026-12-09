package web

import "embed"

// Files contains the static files served by the application.
//
//go:embed *.html assets
var Files embed.FS
