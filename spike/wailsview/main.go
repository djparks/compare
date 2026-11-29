// Command wailsview is the Phase 0.5 spike: render Go-computed aligned rows
// in two CodeMirror panes with filler rows and synced scrolling.
//
// Usage: wails dev            (generated sample)
//
//	wails build && ./build/bin/gocompare-spike left.txt right.txt
package main

import (
	"embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := &App{args: os.Args[1:]}
	err := wails.Run(&options.App{
		Title:       "gocompare spike",
		Width:       1400,
		Height:      900,
		AssetServer: &assetserver.Options{Assets: assets},
		OnStartup:   app.startup,
		Bind:        []any{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
