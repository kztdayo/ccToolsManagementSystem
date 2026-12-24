// 物品管理システム: lending records for a facility's tools.
package main

import (
	"embed"
	"log"

	"cctools/internal/photo"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := &App{}
	// The screens load the tool pictures from the photo folder. If the data
	// folder cannot be found, startup says so and no picture is served.
	var photos photo.Folder
	if dir, err := dataDir(); err == nil {
		photos = photoFolder(dir)
	}
	err := wails.Run(&options.App{
		Title:       "物品管理システム",
		Width:       1280,
		Height:      800,
		MinWidth:    900,
		MinHeight:   600,
		AssetServer: &assetserver.Options{Assets: assets, Middleware: photos.Middleware},
		OnStartup:   app.startup,
		OnDomReady:  app.domReady,
		OnShutdown:  app.shutdown,
		Bind:        []any{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
