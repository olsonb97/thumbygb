package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"

	"github.com/olsonb97/thumbygb/companion/internal/device"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

// Only public UI files are served by the webview.
//
//go:embed frontend/dist
var frontend embed.FS

//go:embed firmware.bin
var firmware []byte

//go:embed wails.json
var config []byte

//go:embed build/appicon.png
var icon []byte

func title() string {
	var project struct {
		Info struct{ ProductName, ProductVersion string }
	}
	if err := json.Unmarshal(config, &project); err != nil || project.Info.ProductVersion == "" {
		log.Fatal("Missing Wails product version")
	}
	return project.Info.ProductName + " " + project.Info.ProductVersion
}

func main() {
	assets, err := fs.Sub(frontend, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	app := &App{client: device.New()}
	err = wails.Run(&options.App{
		Title: title(), Width: 716, Height: 598, MinWidth: 575, MinHeight: 505,
		BackgroundColour:   options.NewRGB(240, 244, 246),
		AssetServer:        &assetserver.Options{Assets: assets},
		OnStartup:          func(ctx context.Context) { app.ctx = ctx },
		OnBeforeClose:      app.beforeClose,
		Bind:               []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "da8e52b5-94b5-4000-a090-4e1e4d3160c3"},
		Linux:              &linux.Options{Icon: icon, ProgramName: "thumbygb", WebviewGpuPolicy: linux.WebviewGpuPolicyNever},
		DragAndDrop:        &options.DragAndDrop{DisableWebViewDrop: true},
	})
	if err != nil {
		log.Fatal(err)
	}
}
