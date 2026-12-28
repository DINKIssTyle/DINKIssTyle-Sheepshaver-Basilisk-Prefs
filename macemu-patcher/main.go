package main

import (
	"embed"
	"log"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
	"github.com/DINKIssTyle/macemu-patcher/internal/services"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[model.LogEvent]("app:log")
	application.RegisterEvent[model.BuildResult]("build:done")
}

func main() {
	patcherSvc := services.NewPatcherService()

	app := application.New(application.Options{
		Name:        "macemu Patcher & Builder",
		Description: "Cross-platform active patcher and builder for Basilisk II & SheepShaver",
		Services: []application.Service{
			application.NewService(patcherSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	patcherSvc.SetApp(app)

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "macemu Patcher & Builder",
		Width:     940,
		Height:    640,
		MinWidth:  940,
		MinHeight: 640,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 48,
			Backdrop:                application.MacBackdropNormal,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(29, 29, 29),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
