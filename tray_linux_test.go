//go:build linux

package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/godbus/dbus/v5"
	linzoneapp "github.com/patyhank/linzone-hub/internal/app"
)

func TestFormatTrayBattery(t *testing.T) {
	t.Setenv("LC_ALL", "pl_PL.UTF-8")
	plStrs := detectTrayStrings()
	title, desc, menu := formatTrayBattery(linzoneapp.BatterySnapshot{}, plStrs)
	if title == "" || desc == "" || menu == "" {
		t.Fatalf("expected non-empty disconnected strings")
	}

	snap := linzoneapp.BatterySnapshot{
		Connected: true,
		Model:     "INZONE Buds",
		IsBuds:    true,
		Battery: linzoneapp.BatteryState{
			Left:  &linzoneapp.BatteryCell{Percent: 89, Status: 0},
			Right: &linzoneapp.BatteryCell{Percent: 90, Status: 1},
			Case:  &linzoneapp.BatteryCell{Percent: 57, Status: 255},
		},
	}
	title, desc, menu = formatTrayBattery(snap, plStrs)
	wantTitle := "INZONE Buds — L 89% · P 90%⚡ · Etui 57%"
	if title != wantTitle {
		t.Fatalf("title = %q, want %q", title, wantTitle)
	}
	wantDesc := "Lewa: 89%  |  Prawa: 90% ⚡  |  Etui: 57%"
	if desc != wantDesc {
		t.Fatalf("desc = %q, want %q", desc, wantDesc)
	}
	if menu != "INZONE Buds: L 89% · P 90%⚡ · Etui 57%" {
		t.Fatalf("unexpected menu line: %q", menu)
	}

	t.Setenv("LC_ALL", "en_US.UTF-8")
	enTitle, enDesc, _ := formatTrayBattery(snap, detectTrayStrings())
	if enTitle != "INZONE Buds — L 89% · R 90%⚡ · Case 57%" {
		t.Fatalf("enTitle = %q", enTitle)
	}
	if enDesc != "Left: 89%  |  Right: 90% ⚡  |  Case: 57%" {
		t.Fatalf("enDesc = %q", enDesc)
	}
}

func TestPngBytesToSNIAndPropPointer(t *testing.T) {
	px, err := pngBytesToSNI(appIcon)
	if err != nil {
		t.Fatalf("pngBytesToSNI: %v", err)
	}
	if px.W <= 0 || px.H <= 0 || len(px.Pix) != int(px.W*px.H*4) {
		t.Fatalf("invalid ARGB icon dimensions: %dx%d len=%d", px.W, px.H, len(px.Pix))
	}

	// Verify dbus.Store (used internally by godbus prop.SetMust) accepts pointer-backed ToolTip updates.
	titleVal := "initial"
	tipVal := sniToolTip{V1: []sniPX{}, V2: "initial", V3: "initial"}
	if err := dbus.Store([]any{"updated"}, &titleVal); err != nil {
		t.Fatalf("dbus.Store Title: %v", err)
	}
	if err := dbus.Store([]any{sniToolTip{V1: []sniPX{}, V2: "updated", V3: "desc"}}, &tipVal); err != nil {
		t.Fatalf("dbus.Store ToolTip: %v", err)
	}
	if titleVal != "updated" || tipVal.V2 != "updated" || tipVal.V3 != "desc" {
		t.Fatalf("pointer props not updated: title=%q tip=%+v", titleVal, tipVal)
	}
}

func TestTrayDBusAndLiveBattery(t *testing.T) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("no D-Bus session bus")
	}

	svc := linzoneapp.NewService()
	snap := svc.GetBatterySnapshot(0)
	t.Logf("live battery snapshot: %+v", snap)

	strs := detectTrayStrings()
	tr := &linuxTray{
		service:     svc,
		strings:     strs,
		title:       "LINZONE Hub",
		statusLabel: strs.readingStatus,
		tooltip:     sniToolTip{V1: []sniPX{}, V2: "LINZONE Hub", V3: "init"},
		menuRev:     1,
		refreshCh:   make(chan struct{}, 1),
		stopCh:      make(chan struct{}),
	}
	if px, err := pngBytesToSNI(appIcon); err == nil {
		tr.iconPix = []sniPX{px}
	}
	if err := tr.initDBus(); err != nil {
		t.Fatalf("initDBus: %v", err)
	}
	defer tr.Stop()

	tr.refreshNow()

	busName := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
	obj := tr.conn.Object(busName, sniItemPath)
	var gotTip sniToolTip
	if err := obj.Call("org.freedesktop.DBus.Properties.Get", 0, sniItemIface, "ToolTip").Store(&gotTip); err != nil {
		t.Fatalf("Properties.Get ToolTip: %v", err)
	}
	wantTitle, wantDesc, _ := formatTrayBattery(snap, strs)
	if gotTip.V2 != wantTitle || gotTip.V3 != wantDesc {
		t.Fatalf("DBus ToolTip = (%q, %q), want (%q, %q)", gotTip.V2, gotTip.V3, wantTitle, wantDesc)
	}
	t.Logf("verified DBus ToolTip: title=%q desc=%q", gotTip.V2, gotTip.V3)
}
