// Package app is the desktop program: what the screens can call.
package app

import (
	"io/fs"

	"cctools/internal/photo"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

// Run opens the window, showing the screens in assets, until it is closed.
func Run(assets fs.FS) error {
	a := &App{}
	// The screens load the tool pictures from the photo folder. If the data
	// folder cannot be found, startup says so and no picture is served.
	var photos photo.Folder
	if dir, err := dataDir(); err == nil {
		photos = photoFolder(dir)
	}
	return wails.Run(&options.App{
		Title:       "物品管理システム",
		Width:       1280,
		Height:      800,
		MinWidth:    900,
		MinHeight:   600,
		AssetServer: &assetserver.Options{Assets: assets, Middleware: photos.Middleware},
		OnStartup:   a.startup,
		OnDomReady:  a.domReady,
		OnShutdown:  a.shutdown,
		Bind:        []any{a},
	})
}
