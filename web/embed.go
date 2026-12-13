// Package web holds the browser client, embedded for serving.
package web

import "embed"

//go:embed index.html *.js games/*.js shots/*.webp shots/gallery/*.webp
var Files embed.FS
