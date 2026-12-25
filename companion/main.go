package main

import (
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
//go:embed frontend/dist/index.html frontend/dist/style.css frontend/dist/app.js
var frontend embed.FS

//go:embed firmware/*.bin
var firmwareFiles embed.FS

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

func firmwareBundle() fs.FS {
	bundle, err := fs.Sub(firmwareFiles, "firmware")
	if err != nil {
		panic(err)
	}
	return bundle
}

func main() {
	if err := device.CheckFirmwareBundle(firmwareBundle()); err != nil {
		log.Fatal(err)
	}
	assets, err := fs.Sub(frontend, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	app := newApp()
	err = wails.Run(&options.App{
		Title: title(), Width: 716, Height: 650, MinWidth: 575, MinHeight: 540,
		BackgroundColour:   options.NewRGB(240, 244, 246),
		AssetServer:        &assetserver.Options{Assets: assets},
		OnStartup:          app.startup,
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
