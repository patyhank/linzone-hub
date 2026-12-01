//go:build !linux

package main

import (
	linzoneapp "github.com/patyhank/linzone-hub/internal/app"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type noopTray struct{}

func startTray(_ *application.App, _ *application.WebviewWindow, _ *linzoneapp.Service, _ []byte, _ func()) *noopTray {
	return &noopTray{}
}

func (n *noopTray) Stop() {}
