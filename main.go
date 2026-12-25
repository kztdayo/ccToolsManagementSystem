// 物品管理システム: lending records for a facility's tools.
package main

import (
	"embed"
	"log"

	"cctools/internal/app"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := app.Run(assets); err != nil {
		log.Fatal(err)
	}
}
