//go:build linux && desktop

package dg_ability_desktop

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	dgStatusNotifierInterface = "org.kde.StatusNotifierItem"
	dgDBusMenuInterface       = "com.canonical.dbusmenu"
	dgStatusNotifierPath      = dbus.ObjectPath("/StatusNotifierItem")
	dgDBusMenuPath            = dbus.ObjectPath("/MenuBar")
)

var dgLinuxTray struct {
	sync.Mutex
	connection *dbus.Conn
	properties *prop.Properties
	menu       *dgLinuxMenu
}

type dgStatusNotifier struct {
	callback func(int)
}

func (notifier *dgStatusNotifier) Activate(_, _ int32) *dbus.Error {
	if notifier.callback != nil {
		go notifier.callback(1)
	}
	return nil
}

func (notifier *dgStatusNotifier) SecondaryActivate(x, y int32) *dbus.Error {
	return notifier.Activate(x, y)
}

func (*dgStatusNotifier) ContextMenu(_, _ int32) *dbus.Error   { return nil }
func (*dgStatusNotifier) Scroll(_ int32, _ string) *dbus.Error { return nil }

type dgMenuLayout struct {
	ID         int32
	Properties map[string]dbus.Variant
	Children   []dbus.Variant
}

type dgMenuPropertyGroup struct {
	ID         int32
	Properties map[string]dbus.Variant
}

type dgLinuxMenu struct {
	mu         sync.RWMutex
	callback   func(int)
	running    bool
	revision   uint32
	connection *dbus.Conn
}

func (menu *dgLinuxMenu) GetLayout(parentID int32, _ int32, _ []string) (uint32, dgMenuLayout, *dbus.Error) {
	menu.mu.RLock()
	defer menu.mu.RUnlock()
	layout, ok := menu.dgLayout(parentID)
	if !ok {
		return menu.revision, dgMenuLayout{}, dbus.NewError("com.canonical.dbusmenu.Error.Failed", []interface{}{"unknown menu id"})
	}
	return menu.revision, layout, nil
}

func (menu *dgLinuxMenu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	menu.mu.RLock()
	defer menu.mu.RUnlock()
	layout, ok := menu.dgLayout(id)
	if !ok {
		return dbus.Variant{}, dbus.NewError("com.canonical.dbusmenu.Error.Failed", []interface{}{"unknown menu id"})
	}
	value, ok := layout.Properties[name]
	if !ok {
		return dbus.Variant{}, dbus.NewError("com.canonical.dbusmenu.Error.Failed", []interface{}{"unknown property"})
	}
	return value, nil
}

func (menu *dgLinuxMenu) GetGroupProperties(ids []int32, names []string) ([]dgMenuPropertyGroup, *dbus.Error) {
	menu.mu.RLock()
	defer menu.mu.RUnlock()
	result := make([]dgMenuPropertyGroup, 0, len(ids))
	for _, id := range ids {
		layout, ok := menu.dgLayout(id)
		if !ok {
			continue
		}
		if len(names) > 0 {
			filtered := make(map[string]dbus.Variant, len(names))
			for _, name := range names {
				if value, exists := layout.Properties[name]; exists {
					filtered[name] = value
				}
			}
			layout.Properties = filtered
		}
		result = append(result, dgMenuPropertyGroup{ID: layout.ID, Properties: layout.Properties})
	}
	return result, nil
}

func (menu *dgLinuxMenu) Event(id int32, eventID string, _ dbus.Variant, _ uint32) *dbus.Error {
	if eventID == "clicked" && id >= 1 && id <= 4 && menu.callback != nil {
		go menu.callback(int(id))
	}
	return nil
}

func (menu *dgLinuxMenu) EventGroup(events []struct {
	ID        int32
	EventID   string
	Data      dbus.Variant
	Timestamp uint32
}) ([]int32, *dbus.Error) {
	for _, event := range events {
		_ = menu.Event(event.ID, event.EventID, event.Data, event.Timestamp)
	}
	return nil, nil
}

func (*dgLinuxMenu) AboutToShow(_ int32) (bool, *dbus.Error) { return false, nil }

func (*dgLinuxMenu) AboutToShowGroup(_ []int32) ([]int32, []int32, *dbus.Error) {
	return nil, nil, nil
}

func (menu *dgLinuxMenu) dgLayout(id int32) (dgMenuLayout, bool) {
	properties := func(label string) map[string]dbus.Variant {
		return map[string]dbus.Variant{
			"label":   dbus.MakeVariant(label),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		}
	}
	toggleLabel := "Start Service"
	if menu.running {
		toggleLabel = "Stop Service"
	}
	items := []dgMenuLayout{
		{ID: 1, Properties: properties("Open Harness Manager")},
		{ID: 2, Properties: properties(toggleLabel)},
		{ID: 3, Properties: properties("Open Logs")},
		{ID: 4, Properties: properties("Quit")},
	}
	if id == 0 {
		children := make([]dbus.Variant, 0, len(items))
		for _, item := range items {
			children = append(children, dbus.MakeVariant(item))
		}
		return dgMenuLayout{ID: 0, Properties: map[string]dbus.Variant{"children-display": dbus.MakeVariant("submenu")}, Children: children}, true
	}
	for _, item := range items {
		if item.ID == id {
			return item, true
		}
	}
	return dgMenuLayout{}, false
}

func (menu *dgLinuxMenu) dgSetRunning(running bool) {
	menu.mu.Lock()
	if menu.running == running {
		menu.mu.Unlock()
		return
	}
	menu.running = running
	menu.revision++
	revision := menu.revision
	menu.mu.Unlock()
	_ = menu.connection.Emit(dgDBusMenuPath, dgDBusMenuInterface+".LayoutUpdated", revision, int32(0))
}

func dgTrayStart(callback func(int), icon []byte) error {
	connection, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("connect desktop session bus: %w", err)
	}
	serviceName := fmt.Sprintf("org.kde.StatusNotifierItem.dsh_go_%d", os.Getpid())
	reply, err := connection.RequestName(serviceName, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		_ = connection.Close()
		if err != nil {
			return fmt.Errorf("register Linux tray service: %w", err)
		}
		return errors.New("Linux tray service name is already in use")
	}
	notifier := &dgStatusNotifier{callback: callback}
	menu := &dgLinuxMenu{callback: callback, connection: connection, revision: 1}
	if err = connection.Export(notifier, dgStatusNotifierPath, dgStatusNotifierInterface); err != nil {
		_ = connection.Close()
		return err
	}
	if err = connection.Export(menu, dgDBusMenuPath, dgDBusMenuInterface); err != nil {
		_ = connection.Close()
		return err
	}
	notifierProperties := map[string]*prop.Prop{
		"Category":   {Value: "ApplicationStatus", Emit: prop.EmitConst},
		"Id":         {Value: "dsh_go", Emit: prop.EmitConst},
		"Title":      {Value: "DeepSeek Harness Manager", Emit: prop.EmitTrue},
		"Status":     {Value: "Active", Emit: prop.EmitTrue},
		"WindowId":   {Value: uint32(0), Emit: prop.EmitConst},
		"ItemIsMenu": {Value: true, Emit: prop.EmitConst},
		"Menu":       {Value: dgDBusMenuPath, Emit: prop.EmitConst},
	}
	if statusIcon := dgStatusIcon(icon, 22); statusIcon != nil {
		packed := make([]byte, len(statusIcon.Pix))
		for index := 0; index < len(statusIcon.Pix); index += 4 {
			packed[index] = statusIcon.Pix[index+3]
			packed[index+1] = statusIcon.Pix[index]
			packed[index+2] = statusIcon.Pix[index+1]
			packed[index+3] = statusIcon.Pix[index+2]
		}
		notifierProperties["IconPixmap"] = &prop.Prop{Value: []struct {
			Width  int32
			Height int32
			Bytes  []byte
		}{{Width: 22, Height: 22, Bytes: packed}}, Emit: prop.EmitConst}
	}
	properties, err := prop.Export(connection, dgStatusNotifierPath, prop.Map{
		dgStatusNotifierInterface: notifierProperties,
	})
	if err != nil {
		_ = connection.Close()
		return err
	}
	if err = dgExportLinuxIntrospection(connection, notifier, menu, properties); err != nil {
		_ = connection.Close()
		return err
	}
	watcher := connection.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher")
	if call := watcher.Call("org.kde.StatusNotifierWatcher.RegisterStatusNotifierItem", 0, serviceName); call.Err != nil {
		_ = connection.Close()
		return fmt.Errorf("desktop has no StatusNotifier tray host: %w", call.Err)
	}
	dgLinuxTray.Lock()
	dgLinuxTray.connection = connection
	dgLinuxTray.properties = properties
	dgLinuxTray.menu = menu
	dgLinuxTray.Unlock()
	return nil
}

func dgExportLinuxIntrospection(connection *dbus.Conn, notifier *dgStatusNotifier, menu *dgLinuxMenu, properties *prop.Properties) error {
	statusNode := &introspect.Node{Name: string(dgStatusNotifierPath), Interfaces: []introspect.Interface{
		prop.IntrospectData,
		{Name: dgStatusNotifierInterface, Methods: introspect.Methods(notifier), Properties: properties.Introspection(dgStatusNotifierInterface)},
	}}
	if err := connection.Export(introspect.NewIntrospectable(statusNode), dgStatusNotifierPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}
	menuNode := &introspect.Node{Name: string(dgDBusMenuPath), Interfaces: []introspect.Interface{
		{Name: dgDBusMenuInterface, Methods: introspect.Methods(menu), Signals: []introspect.Signal{
			{Name: "LayoutUpdated", Args: []introspect.Arg{{Name: "revision", Type: "u"}, {Name: "parent", Type: "i"}}},
		}},
	}}
	return connection.Export(introspect.NewIntrospectable(menuNode), dgDBusMenuPath, "org.freedesktop.DBus.Introspectable")
}

func dgTraySetRunning(running bool) {
	dgLinuxTray.Lock()
	properties := dgLinuxTray.properties
	menu := dgLinuxTray.menu
	dgLinuxTray.Unlock()
	if menu != nil {
		menu.dgSetRunning(running)
	}
	if properties != nil {
		title := "DeepSeek Harness is stopped"
		if running {
			title = "DeepSeek Harness is running"
		}
		properties.SetMust(dgStatusNotifierInterface, "Title", title)
	}
}

func dgTrayStop() {
	dgLinuxTray.Lock()
	connection := dgLinuxTray.connection
	dgLinuxTray.connection = nil
	dgLinuxTray.properties = nil
	dgLinuxTray.menu = nil
	dgLinuxTray.Unlock()
	if connection != nil {
		_ = connection.Close()
	}
}
