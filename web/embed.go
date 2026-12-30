// Package web holds the built panel.
package web

import "embed"

// Files is the output of the build, below dist.
//
//go:embed all:dist
var Files embed.FS
