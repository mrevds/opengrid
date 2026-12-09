// Package frontend embeds the compiled Vite web assets for Wails.
package frontend

import "embed"

//go:embed all:dist
var Assets embed.FS
