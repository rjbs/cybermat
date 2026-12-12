// Package web holds the browser client, embedded for serving.
package web

import "embed"

//go:embed index.html *.js games/*.js
var Files embed.FS
