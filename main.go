package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	svc := NewMigratorService()

	err := wails.Run(&options.App{
		Title:  "DB Migrator",
		Width:  1280,
		Height: 800,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  svc.Startup,
		OnShutdown: svc.Shutdown,
		Bind: []interface{}{
			svc,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
