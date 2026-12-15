// Package static embeds the compiled frontend assets.
package static

import "embed"

// Dist holds the Vite build (frontend/vite.config.ts writes it here; run
// `task generate` to fill it locally). The committed .gitkeep keeps the
// embed compiling before a build.
//
//go:embed all:dist
var Dist embed.FS
