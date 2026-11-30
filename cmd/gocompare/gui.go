package main

import (
	"fmt"
	"io"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"compare/frontend"
	"compare/internal/settings"
	"compare/internal/ui"
)

// runGUI opens the desktop app. paths holds zero, one or two paths from the
// command line.
func runGUI(paths []string, stderr io.Writer) int {
	if !frontend.Built() {
		fmt.Fprintln(stderr, "gocompare: this binary was built without the GUI frontend.\n"+
			"Build it with \"make gui\" (or run \"make gui-dev\"), or use \"gocompare diff\" for the command line.")
		return exitError
	}
	dir, err := settings.DefaultDir()
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	store := settings.Open(dir)
	app := ui.New(store, paths, version)
	if _, err := store.Settings(); err != nil {
		app.SetWarning(fmt.Sprintf("Your settings file couldn't be read, so defaults are in use: %v", err))
	}

	err = wails.Run(&options.App{
		Title:       "gocompare",
		Width:       1400,
		Height:      900,
		MinWidth:    720,
		MinHeight:   420,
		AssetServer: &assetserver.Options{Assets: frontend.Assets()},
		OnStartup:   ui.OnStartup(app),
		Bind:        []any{app},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop: true,
			// Without this, dropping a file onto the window would navigate
			// the web view to the file.
			DisableWebViewDrop: true,
		},
	})
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		fmt.Fprintln(stderr, "(GUI builds need Wails build tags: use \"make gui\" or \"make gui-dev\".)")
		return exitError
	}
	return exitSame
}
