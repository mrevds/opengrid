// Package frontend embeds the compiled Vite web assets for Wails.
package frontend

import "embed"

// Assets holds the built web UI (frontend/dist).
//
//go:embed all:dist
var Assets embed.FS
