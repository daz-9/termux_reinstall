package bus

import (
	"context"
	"fmt"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

// Handlers groups the subsystem implementations exposed over the singular D-Bus socket.
// Each field is exported on ObjectPath under its corresponding Iface* interface name.
type Handlers struct {
	System        any
	Rish          any
	Android       any
	Wifi          any
	Notifications any
	Weather       any
	Wayland       any
	X11           any
	Audio         any
	Brightness    any
	Bluetooth     any
	Clipboard     any
	Power         any
	Ui            any
}

// Server owns the single D-Bus connection, claims BusName, exports all interfaces,
// and emits streaming signals to subscribers (e.g., Quickshell).
type Server struct {
	conn *dbus.Conn
}

// Start connects to the singular D-Bus socket, claims BusName, and exports all interfaces.
func Start(ctx context.Context, addr string, h Handlers) (*Server, error) {
	conn, err := Connect(addr)
	if err != nil {
		return nil, fmt.Errorf("connect dbus: %w", err)
	}

	reply, err := conn.RequestName(BusName, dbus.NameFlagDoNotQueue)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("request bus name %s: %w", BusName, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		_ = conn.Close()
		return nil, fmt.Errorf("bus name %s is already owned", BusName)
	}

	exports := []struct {
		iface string
		impl  any
	}{
		{IfaceSystem, h.System},
		{IfaceRish, h.Rish},
		{IfaceAndroid, h.Android},
		{IfaceWifi, h.Wifi},
		{IfaceNotifications, h.Notifications},
		{IfaceWeather, h.Weather},
		{IfaceWayland, h.Wayland},
		{IfaceX11, h.X11},
		{IfaceAudio, h.Audio},
		{IfaceBrightness, h.Brightness},
		{IfaceBluetooth, h.Bluetooth},
		{IfaceClipboard, h.Clipboard},
		{IfacePower, h.Power},
		{IfaceUi, h.Ui},
	}

	ifaces := make([]introspect.Interface, 0, len(exports)+1)
	for _, ex := range exports {
		if ex.impl == nil {
			continue
		}
		if err := conn.Export(ex.impl, ObjectPath, ex.iface); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("export %s: %w", ex.iface, err)
		}
		ifaces = append(ifaces, introspect.Interface{
			Name:    ex.iface,
			Methods: introspect.Methods(ex.impl),
		})
	}
	ifaces = append(ifaces, introspect.IntrospectData)

	node := &introspect.Node{
		Name:       string(ObjectPath),
		Interfaces: ifaces,
	}
	if err := conn.Export(introspect.NewIntrospectable(node), ObjectPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("export introspectable: %w", err)
	}

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	return &Server{conn: conn}, nil
}

// Emit broadcasts a D-Bus signal from ObjectPath on the given interface.
func (s *Server) Emit(iface, signalName string, values ...any) error {
	return s.conn.Emit(ObjectPath, iface+"."+signalName, values...)
}

// Close closes the underlying D-Bus connection.
func (s *Server) Close() error {
	return s.conn.Close()
}
