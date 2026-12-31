package main

import (
	"context"
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed ui
var assets embed.FS

//go:embed packaging/icon.png
var icon []byte

const appTitle = "Bscrcpy · 安卓投屏"

func main() {
	prepareDesktop()
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	controller := &Controller{dir: filepath.Join(filepath.Dir(exe), "engine")}
	messages := windows.DefaultMessages()
	messages.MissingRequirements = "Bscrcpy · 需要 WebView2"
	messages.InstallationRequired = "显示投屏面板需要 Microsoft Edge WebView2。是否联网安装此运行时？"
	messages.UpdateRequired = "需要更新 Microsoft Edge WebView2 才能显示投屏面板。是否联网更新？"
	messages.FailedToInstall = "安装失败，请从微软官网下载 WebView2 运行时后重试。"
	err = wails.Run(&options.App{
		Title: appTitle, Width: 1024, Height: 750,
		MinWidth: 740, MinHeight: 560,
		BackgroundColour: options.NewRGB(246, 248, 252),
		AssetServer:      &assetserver.Options{Assets: assets},
		Linux:            &linux.Options{Icon: icon, ProgramName: "bscrcpy", WebviewGpuPolicy: linux.WebviewGpuPolicyNever},
		Windows:          &windows.Options{Messages: messages, DisablePinchZoom: true},
		Bind:             []interface{}{controller},
		OnShutdown:       func(context.Context) { controller.shutdown() },
	})
	if err != nil {
		log.Fatal(err)
	}
}
