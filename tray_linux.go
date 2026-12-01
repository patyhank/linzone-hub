//go:build linux

package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/png"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
	linzoneapp "github.com/patyhank/linzone-hub/internal/app"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	sniItemPath      = dbus.ObjectPath("/StatusNotifierItem")
	sniMenuPath      = dbus.ObjectPath("/StatusNotifierMenu")
	sniItemIface     = "org.kde.StatusNotifierItem"
	sniMenuIface     = "com.canonical.dbusmenu"
	sniWatcherName   = "org.kde.StatusNotifierWatcher"
	sniWatcherPath   = dbus.ObjectPath("/StatusNotifierWatcher")
	trayPollInterval = 25 * time.Second
)

const (
	menuIDRoot       int32 = 0
	menuIDStatus     int32 = 1
	menuIDToggle     int32 = 2
	menuIDRefresh    int32 = 3
	menuIDSeparator1 int32 = 4
	menuIDSeparator2 int32 = 5
	menuIDQuit       int32 = 6
)

type sniPX struct {
	W   int32
	H   int32
	Pix []byte
}

type sniToolTip struct {
	V0 string
	V1 []sniPX
	V2 string
	V3 string
}

type dbusMenuLayout struct {
	V0 int32
	V1 map[string]dbus.Variant
	V2 []dbus.Variant
}

type dbusMenuGroupProp struct {
	V0 int32
	V1 map[string]dbus.Variant
}

type dbusMenuEvent struct {
	V0 int32
	V1 string
	V2 dbus.Variant
	V3 uint32
}

type linuxTray struct {
	app     *application.App
	window  *application.WebviewWindow
	service *linzoneapp.Service
	onQuit  func()

	conn      *dbus.Conn
	props     *prop.Properties
	menuProps *prop.Properties
	iconPix   []sniPX

	mu          sync.RWMutex
	title       string
	tooltip     sniToolTip
	statusLabel string
	menuRev     uint32

	refreshCh chan struct{}
	stopOnce  sync.Once
	stopCh    chan struct{}
	stopped   atomic.Bool
}

func startTray(app *application.App, window *application.WebviewWindow, service *linzoneapp.Service, iconPNG []byte, onQuit func()) *linuxTray {
	t := &linuxTray{
		app:         app,
		window:      window,
		service:     service,
		onQuit:      onQuit,
		title:       "LINZONE Hub",
		statusLabel: "Bateria: odczytywanie...",
		tooltip: sniToolTip{
			V1: []sniPX{},
			V2: "LINZONE Hub",
			V3: "Odczytywanie stanu baterii...",
		},
		menuRev:   1,
		refreshCh: make(chan struct{}, 1),
		stopCh:    make(chan struct{}),
	}

	if px, err := pngBytesToSNI(iconPNG); err == nil {
		t.iconPix = []sniPX{px}
	} else {
		t.iconPix = []sniPX{}
	}

	if err := t.initDBus(); err != nil {
		log.Printf("tray init failed: %v", err)
		return t
	}

	go t.pollLoop()
	return t
}

func (t *linuxTray) Stop() {
	t.stopOnce.Do(func() {
		t.stopped.Store(true)
		close(t.stopCh)
		if t.conn != nil {
			_ = t.conn.Close()
		}
	})
}

func (t *linuxTray) TriggerRefresh() {
	select {
	case t.refreshCh <- struct{}{}:
	default:
	}
}

func (t *linuxTray) initDBus() error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	t.conn = conn

	if err := conn.Export(t, sniItemPath, sniItemIface); err != nil {
		return err
	}
	if err := conn.Export(t, sniMenuPath, sniMenuIface); err != nil {
		return err
	}

	t.mu.RLock()
	titleCopy := t.title
	tooltipCopy := t.tooltip
	menuRevCopy := t.menuRev
	t.mu.RUnlock()

	itemPropsSpec := map[string]map[string]*prop.Prop{
		sniItemIface: {
			"Category":      {Value: "ApplicationStatus", Writable: false, Emit: prop.EmitTrue},
			"Id":            {Value: "linzone-hub", Writable: false, Emit: prop.EmitTrue},
			"Title":         {Value: &titleCopy, Writable: true, Emit: prop.EmitTrue},
			"Status":        {Value: "Active", Writable: false, Emit: prop.EmitTrue},
			"IconName":      {Value: "", Writable: false, Emit: prop.EmitTrue},
			"IconThemePath": {Value: "", Writable: false, Emit: prop.EmitTrue},
			"IconPixmap":    {Value: t.iconPix, Writable: false, Emit: prop.EmitTrue},
			"ItemIsMenu":    {Value: false, Writable: false, Emit: prop.EmitTrue},
			"Menu":          {Value: sniMenuPath, Writable: false, Emit: prop.EmitTrue},
			"ToolTip":       {Value: &tooltipCopy, Writable: true, Emit: prop.EmitTrue},
		},
	}
	props, err := prop.Export(conn, sniItemPath, itemPropsSpec)
	if err != nil {
		return err
	}
	t.props = props

	menuPropsSpec := map[string]map[string]*prop.Prop{
		sniMenuIface: {
			"Version":       {Value: &menuRevCopy, Writable: true, Emit: prop.EmitTrue},
			"TextDirection": {Value: "ltr", Writable: false, Emit: prop.EmitTrue},
			"Status":        {Value: "normal", Writable: false, Emit: prop.EmitTrue},
			"IconThemePath": {Value: []string{}, Writable: false, Emit: prop.EmitTrue},
		},
	}
	menuProps, err := prop.Export(conn, sniMenuPath, menuPropsSpec)
	if err != nil {
		return err
	}
	t.menuProps = menuProps

	itemIntrospect := &introspect.Node{
		Name: string(sniItemPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name: sniItemIface,
				Methods: []introspect.Method{
					{Name: "Activate", Args: []introspect.Arg{{Name: "x", Type: "i", Direction: "in"}, {Name: "y", Type: "i", Direction: "in"}}},
					{Name: "SecondaryActivate", Args: []introspect.Arg{{Name: "x", Type: "i", Direction: "in"}, {Name: "y", Type: "i", Direction: "in"}}},
					{Name: "ContextMenu", Args: []introspect.Arg{{Name: "x", Type: "i", Direction: "in"}, {Name: "y", Type: "i", Direction: "in"}}},
					{Name: "Scroll", Args: []introspect.Arg{{Name: "delta", Type: "i", Direction: "in"}, {Name: "orientation", Type: "s", Direction: "in"}}},
				},
				Signals: []introspect.Signal{
					{Name: "NewTitle"},
					{Name: "NewToolTip"},
					{Name: "NewIcon"},
					{Name: "NewStatus", Args: []introspect.Arg{{Name: "status", Type: "s"}}},
				},
				Properties: []introspect.Property{
					{Name: "Category", Type: "s", Access: "read"},
					{Name: "Id", Type: "s", Access: "read"},
					{Name: "Title", Type: "s", Access: "read"},
					{Name: "Status", Type: "s", Access: "read"},
					{Name: "IconName", Type: "s", Access: "read"},
					{Name: "IconThemePath", Type: "s", Access: "read"},
					{Name: "IconPixmap", Type: "a(iiay)", Access: "read"},
					{Name: "ItemIsMenu", Type: "b", Access: "read"},
					{Name: "Menu", Type: "o", Access: "read"},
					{Name: "ToolTip", Type: "(sa(iiay)ss)", Access: "read"},
				},
			},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(itemIntrospect), sniItemPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}

	menuIntrospect := &introspect.Node{
		Name: string(sniMenuPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name: sniMenuIface,
				Methods: []introspect.Method{
					{Name: "GetLayout", Args: []introspect.Arg{
						{Name: "parentId", Type: "i", Direction: "in"},
						{Name: "recursionDepth", Type: "i", Direction: "in"},
						{Name: "propertyNames", Type: "as", Direction: "in"},
						{Name: "revision", Type: "u", Direction: "out"},
						{Name: "layout", Type: "(ia{sv}av)", Direction: "out"},
					}},
					{Name: "GetGroupProperties", Args: []introspect.Arg{
						{Name: "ids", Type: "ai", Direction: "in"},
						{Name: "propertyNames", Type: "as", Direction: "in"},
						{Name: "properties", Type: "a(ia{sv})", Direction: "out"},
					}},
					{Name: "GetProperty", Args: []introspect.Arg{
						{Name: "id", Type: "i", Direction: "in"},
						{Name: "name", Type: "s", Direction: "in"},
						{Name: "value", Type: "v", Direction: "out"},
					}},
					{Name: "Event", Args: []introspect.Arg{
						{Name: "id", Type: "i", Direction: "in"},
						{Name: "eventId", Type: "s", Direction: "in"},
						{Name: "data", Type: "v", Direction: "in"},
						{Name: "timestamp", Type: "u", Direction: "in"},
					}},
					{Name: "EventGroup", Args: []introspect.Arg{
						{Name: "events", Type: "a(isvu)", Direction: "in"},
						{Name: "idErrors", Type: "ai", Direction: "out"},
					}},
					{Name: "AboutToShow", Args: []introspect.Arg{
						{Name: "id", Type: "i", Direction: "in"},
						{Name: "needUpdate", Type: "b", Direction: "out"},
					}},
					{Name: "AboutToShowGroup", Args: []introspect.Arg{
						{Name: "ids", Type: "ai", Direction: "in"},
						{Name: "updatesNeeded", Type: "ai", Direction: "out"},
						{Name: "idErrors", Type: "ai", Direction: "out"},
					}},
				},
				Signals: []introspect.Signal{
					{Name: "LayoutUpdated", Args: []introspect.Arg{{Name: "revision", Type: "u"}, {Name: "parent", Type: "i"}}},
					{Name: "ItemsPropertiesUpdated", Args: []introspect.Arg{{Name: "updatedProps", Type: "a(ia{sv})"}, {Name: "removedProps", Type: "a(ias)"}}},
				},
				Properties: []introspect.Property{
					{Name: "Version", Type: "u", Access: "read"},
					{Name: "TextDirection", Type: "s", Access: "read"},
					{Name: "Status", Type: "s", Access: "read"},
					{Name: "IconThemePath", Type: "as", Access: "read"},
				},
			},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(menuIntrospect), sniMenuPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}

	busName := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
	_, _ = conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	t.registerWatcher()
	go t.watchWatcher()
	return nil
}

func (t *linuxTray) registerWatcher() {
	if t.conn == nil || t.stopped.Load() {
		return
	}
	obj := t.conn.Object(sniWatcherName, sniWatcherPath)
	_ = obj.Call(sniWatcherName+".RegisterStatusNotifierItem", 0, string(sniItemPath)).Err
}

func (t *linuxTray) watchWatcher() {
	if t.conn == nil {
		return
	}
	_ = t.conn.AddMatchSignal(
		dbus.WithMatchObjectPath("/org/freedesktop/DBus"),
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, sniWatcherName),
	)
	sc := make(chan *dbus.Signal, 8)
	t.conn.Signal(sc)
	for {
		select {
		case sig := <-sc:
			if sig == nil {
				return
			}
			if sig.Name == "org.freedesktop.DBus.NameOwnerChanged" && len(sig.Body) >= 3 {
				if newOwner, ok := sig.Body[2].(string); ok && newOwner != "" {
					t.registerWatcher()
				}
			}
		case <-t.stopCh:
			return
		}
	}
}

func (t *linuxTray) pollLoop() {
	t.refreshNow()
	ticker := time.NewTicker(trayPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			t.refreshNow()
		case <-t.refreshCh:
			t.refreshNow()
		case <-t.stopCh:
			return
		}
	}
}

func (t *linuxTray) refreshNow() {
	if t.stopped.Load() {
		return
	}
	snap := t.service.GetBatterySnapshot(0)
	title, desc, menuLine := formatTrayBattery(snap)

	t.mu.Lock()
	changed := t.title != title || t.tooltip.V2 != title || t.tooltip.V3 != desc || t.statusLabel != menuLine
	t.title = title
	t.tooltip = sniToolTip{V1: []sniPX{}, V2: title, V3: desc}
	t.statusLabel = menuLine
	if changed {
		t.menuRev++
	}
	rev := t.menuRev
	t.mu.Unlock()

	if !changed || t.conn == nil || t.props == nil {
		return
	}

	t.props.SetMust(sniItemIface, "Title", title)
	t.props.SetMust(sniItemIface, "ToolTip", sniToolTip{V1: []sniPX{}, V2: title, V3: desc})
	_ = t.conn.Emit(sniItemPath, sniItemIface+".NewTitle")
	_ = t.conn.Emit(sniItemPath, sniItemIface+".NewToolTip")

	if t.menuProps != nil {
		t.menuProps.SetMust(sniMenuIface, "Version", rev)
		_ = t.conn.Emit(sniMenuPath, sniMenuIface+".ItemsPropertiesUpdated",
			[]dbusMenuGroupProp{{
				V0: menuIDStatus,
				V1: map[string]dbus.Variant{"label": dbus.MakeVariant(menuLine)},
			}},
			[]struct {
				V0 int32
				V1 []string
			}{},
		)
		_ = t.conn.Emit(sniMenuPath, sniMenuIface+".LayoutUpdated", rev, menuIDRoot)
	}
}

func formatTrayBattery(snap linzoneapp.BatterySnapshot) (title string, desc string, menuLine string) {
	if !snap.Connected {
		return "LINZONE Hub — brak urządzenia", "Nie wykryto podłączonych słuchawek INZONE.", "Brak podłączonego urządzenia"
	}

	formatCell := func(label string, cell *linzoneapp.BatteryCell) string {
		if cell == nil {
			return label + ": N/A"
		}
		if cell.Status == 1 {
			return fmt.Sprintf("%s: %d%% ⚡", label, cell.Percent)
		}
		return fmt.Sprintf("%s: %d%%", label, cell.Percent)
	}

	if snap.IsBuds {
		shortLine := fmt.Sprintf("L %s · P %s · Etui %s",
			formatCompactCell(snap.Battery.Left),
			formatCompactCell(snap.Battery.Right),
			formatCompactCell(snap.Battery.Case),
		)
		detail := fmt.Sprintf("%s  |  %s  |  %s",
			formatCell("Lewa", snap.Battery.Left),
			formatCell("Prawa", snap.Battery.Right),
			formatCell("Etui", snap.Battery.Case),
		)
		if snap.Battery.Left == nil && snap.Battery.Right == nil && snap.Battery.Case == nil {
			detail = "Słuchawki uśpione lub poza zasięgiem dongla."
			shortLine = "brak odczytu (uśpione)"
		} else if snap.Cached {
			detail += "\n(ostatni znany odczyt z jądra)"
		}
		return fmt.Sprintf("%s — %s", snap.Model, shortLine), detail, fmt.Sprintf("%s: %s", snap.Model, shortLine)
	}

	if snap.Battery.Headset == nil {
		return fmt.Sprintf("%s — brak odczytu", snap.Model), "Brak odpowiedzi baterii z urządzenia.", fmt.Sprintf("%s: brak odczytu", snap.Model)
	}
	shortLine := formatCompactCell(snap.Battery.Headset)
	return fmt.Sprintf("%s — %s", snap.Model, shortLine), formatCell("Bateria", snap.Battery.Headset), fmt.Sprintf("%s: %s", snap.Model, shortLine)
}

func formatCompactCell(cell *linzoneapp.BatteryCell) string {
	if cell == nil {
		return "N/A"
	}
	if cell.Status == 1 {
		return fmt.Sprintf("%d%%⚡", cell.Percent)
	}
	return fmt.Sprintf("%d%%", cell.Percent)
}

func (t *linuxTray) toggleWindow() {
	if t.window == nil {
		return
	}
	application.InvokeAsync(func() {
		if t.window.IsVisible() {
			t.window.Hide()
			return
		}
		t.window.Show().Focus()
	})
}

func (t *linuxTray) Activate(_, _ int32) *dbus.Error {
	t.toggleWindow()
	return nil
}

func (t *linuxTray) SecondaryActivate(_, _ int32) *dbus.Error {
	t.toggleWindow()
	return nil
}

func (t *linuxTray) ContextMenu(_, _ int32) *dbus.Error {
	return nil
}

func (t *linuxTray) Scroll(_ int32, _ string) *dbus.Error {
	return nil
}

func (t *linuxTray) menuItemsLocked() []dbusMenuLayout {
	return []dbusMenuLayout{
		{
			V0: menuIDStatus,
			V1: map[string]dbus.Variant{
				"label":   dbus.MakeVariant(t.statusLabel),
				"enabled": dbus.MakeVariant(false),
				"visible": dbus.MakeVariant(true),
			},
			V2: []dbus.Variant{},
		},
		{
			V0: menuIDSeparator1,
			V1: map[string]dbus.Variant{
				"type":    dbus.MakeVariant("separator"),
				"visible": dbus.MakeVariant(true),
			},
			V2: []dbus.Variant{},
		},
		{
			V0: menuIDToggle,
			V1: map[string]dbus.Variant{
				"label":   dbus.MakeVariant("Pokaż / Ukryj okno"),
				"enabled": dbus.MakeVariant(true),
				"visible": dbus.MakeVariant(true),
			},
			V2: []dbus.Variant{},
		},
		{
			V0: menuIDRefresh,
			V1: map[string]dbus.Variant{
				"label":   dbus.MakeVariant("Odśwież baterię"),
				"enabled": dbus.MakeVariant(true),
				"visible": dbus.MakeVariant(true),
			},
			V2: []dbus.Variant{},
		},
		{
			V0: menuIDSeparator2,
			V1: map[string]dbus.Variant{
				"type":    dbus.MakeVariant("separator"),
				"visible": dbus.MakeVariant(true),
			},
			V2: []dbus.Variant{},
		},
		{
			V0: menuIDQuit,
			V1: map[string]dbus.Variant{
				"label":   dbus.MakeVariant("Zakończ"),
				"enabled": dbus.MakeVariant(true),
				"visible": dbus.MakeVariant(true),
			},
			V2: []dbus.Variant{},
		},
	}
}

func (t *linuxTray) GetLayout(parentID int32, _ int32, _ []string) (uint32, dbusMenuLayout, *dbus.Error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if parentID != menuIDRoot {
		for _, item := range t.menuItemsLocked() {
			if item.V0 == parentID {
				return t.menuRev, item, nil
			}
		}
		return t.menuRev, dbusMenuLayout{V0: parentID, V1: map[string]dbus.Variant{}, V2: []dbus.Variant{}}, nil
	}

	items := t.menuItemsLocked()
	children := make([]dbus.Variant, 0, len(items))
	for i := range items {
		itemCopy := items[i]
		children = append(children, dbus.MakeVariant(&itemCopy))
	}
	return t.menuRev, dbusMenuLayout{
		V0: menuIDRoot,
		V1: map[string]dbus.Variant{"children-display": dbus.MakeVariant("submenu")},
		V2: children,
	}, nil
}

func (t *linuxTray) GetGroupProperties(ids []int32, _ []string) ([]dbusMenuGroupProp, *dbus.Error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	items := t.menuItemsLocked()
	byID := make(map[int32]map[string]dbus.Variant, len(items))
	for _, it := range items {
		byID[it.V0] = it.V1
	}
	out := make([]dbusMenuGroupProp, 0, len(ids))
	for _, id := range ids {
		if props, ok := byID[id]; ok {
			out = append(out, dbusMenuGroupProp{V0: id, V1: props})
		}
	}
	return out, nil
}

func (t *linuxTray) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	for _, it := range t.menuItemsLocked() {
		if it.V0 == id {
			if v, ok := it.V1[name]; ok {
				return v, nil
			}
		}
	}
	return dbus.Variant{}, nil
}

func (t *linuxTray) AboutToShow(id int32) (bool, *dbus.Error) {
	if id == menuIDRoot {
		t.TriggerRefresh()
	}
	return false, nil
}

func (t *linuxTray) AboutToShowGroup(_ []int32) ([]int32, []int32, *dbus.Error) {
	t.TriggerRefresh()
	return nil, nil, nil
}

func (t *linuxTray) handleMenuClick(id int32) {
	switch id {
	case menuIDToggle:
		t.toggleWindow()
	case menuIDRefresh:
		t.TriggerRefresh()
	case menuIDQuit:
		if t.onQuit != nil {
			t.onQuit()
		}
	}
}

func (t *linuxTray) Event(id int32, eventID string, _ dbus.Variant, _ uint32) *dbus.Error {
	if eventID == "clicked" {
		t.handleMenuClick(id)
	}
	return nil
}

func (t *linuxTray) EventGroup(events []dbusMenuEvent) ([]int32, *dbus.Error) {
	for _, ev := range events {
		if ev.V1 == "clicked" {
			t.handleMenuClick(ev.V0)
		}
	}
	return nil, nil
}

func pngBytesToSNI(data []byte) (sniPX, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return sniPX{}, err
	}
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	buf := make([]byte, w*h*4)
	off := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			buf[off+0] = byte(a >> 8)
			buf[off+1] = byte(r >> 8)
			buf[off+2] = byte(g >> 8)
			buf[off+3] = byte(bl >> 8)
			off += 4
		}
	}
	return sniPX{W: int32(w), H: int32(h), Pix: buf}, nil
}
