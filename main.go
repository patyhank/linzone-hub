package main

import (
	"embed"
	"flag"
	"log"
	"sync/atomic"

	linzoneapp "github.com/patyhank/linzone-hub/internal/app"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed frontend/public/inzone-assets/resources/app_notify_icon.png
var appIcon []byte

func main() {
	startInTray := flag.Bool("tray", false, "Start minimized in the system tray")
	flag.Parse()

	service := linzoneapp.NewService()
	var quitting atomic.Bool

	app := application.New(application.Options{
		Name:        "LINZONE Hub",
		Description: "Linux GUI controller for Sony INZONE headsets",
		Icon:        appIcon,
		Services: []application.Service{
			application.NewService(service),
			application.NewService(notifications.New()),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Linux: application.LinuxOptions{
			DisableQuitOnLastWindowClosed: true,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "LINZONE Hub",
		Width:            1180,
		Height:           760,
		MinWidth:         920,
		MinHeight:        640,
		Hidden:           *startInTray,
		BackgroundColour: application.NewRGB(9, 12, 19),
		URL:              "/",
		Linux: application.LinuxWindow{
			Icon: appIcon,
		},
	})

	hideToTray := func(event *application.WindowEvent) {
		if quitting.Load() {
			return
		}
		mainWindow.Hide()
		event.Cancel()
	}
	mainWindow.RegisterHook(events.Linux.WindowDeleteEvent, hideToTray)
	mainWindow.RegisterHook(events.Common.WindowClosing, hideToTray)

	var tray interface{ Stop() }
	tray = startTray(app, mainWindow, service, appIcon, func() {
		quitting.Store(true)
		if tray != nil {
			tray.Stop()
		}
		app.Quit()
	})
	defer func() {
		if tray != nil {
			tray.Stop()
		}
	}()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
