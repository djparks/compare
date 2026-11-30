// Package frontend embeds the built web frontend (frontend/dist) so the
// gocompare binary carries its own UI.
//
// dist is produced by "npm run build" (make frontend, or wails build, does
// this). The repository keeps an empty dist/.gitkeep so Go code compiles and
// tests run without Node installed; Built reports whether a real build is
// present.
package frontend

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Assets returns the built frontend, rooted at dist.
func Assets() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // can't happen: "dist" is a valid, embedded path
	}
	return sub
}

// Built reports whether the frontend has been built into dist.
func Built() bool {
	_, err := fs.Stat(Assets(), "index.html")
	return err == nil
}
