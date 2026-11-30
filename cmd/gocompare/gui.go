package main

import (
	"fmt"
	"io"

	"runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"compare/frontend"
	"compare/internal/settings"
	"compare/internal/ui"
)

// runGUI opens the desktop app. paths holds zero, one or two paths from the
// command line; session, when not "", names a saved session to open.
func runGUI(paths []string, session string, stderr io.Writer) int {
	if !frontend.Built() && !generatingBindings {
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
	app.SetSession(session)
	if _, err := store.Settings(); err != nil {
		app.SetWarning(fmt.Sprintf("Your settings file couldn't be read, so defaults are in use: %v", err))
	}

	err = wails.Run(&options.App{
		Title:         "gocompare",
		Width:         1400,
		Height:        900,
		MinWidth:      720,
		MinHeight:     420,
		AssetServer:   &assetserver.Options{Assets: frontend.Assets()},
		OnStartup:     ui.OnStartup(app),
		OnBeforeClose: ui.OnBeforeClose(app),
		OnShutdown:    ui.OnShutdown(app),
		Menu:          appMenu(),
		Bind:          []any{app},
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

// appMenu is the native menu. On macOS the Edit menu is what makes ⌘C, ⌘V,
// ⌘X and ⌘A reach the web view, so text copy and paste work in the panes.
// Other platforms get no menu bar; their shortcuts work without one.
func appMenu() *menu.Menu {
	if runtime.GOOS != "darwin" {
		return nil
	}
	m := menu.NewMenu()
	m.Append(menu.AppMenu())
	m.Append(menu.EditMenu())
	m.Append(menu.WindowMenu())
	return m
}
