package bus

import (
	"os"

	"github.com/godbus/dbus/v5"
)

const (
	// BusName is the well-known D-Bus name claimed by the persistent Go daemon.
	BusName = "org.termux.QsNative"

	// ObjectPath is the root D-Bus object path exported on the singular socket.
	ObjectPath dbus.ObjectPath = "/org/termux/QsNative"

	// EnvSocketAddr overrides the D-Bus address when using a dedicated private socket
	// instead of DBUS_SESSION_BUS_ADDRESS.
	EnvSocketAddr = "QS_NATIVE_DBUS_ADDR"

	IfaceSystem        = "org.termux.QsNative.System"
	IfaceRish          = "org.termux.QsNative.Rish"
	IfaceAndroid       = "org.termux.QsNative.Android"
	IfaceWifi          = "org.termux.QsNative.Wifi"
	IfaceNotifications = "org.termux.QsNative.Notifications"
	IfaceWeather       = "org.termux.QsNative.Weather"
	IfaceWayland       = "org.termux.QsNative.Wayland"
	IfaceX11           = "org.termux.QsNative.X11"
	IfaceAudio         = "org.termux.QsNative.Audio"
	IfaceBrightness    = "org.termux.QsNative.Brightness"
	IfaceBluetooth     = "org.termux.QsNative.Bluetooth"
	IfaceClipboard     = "org.termux.QsNative.Clipboard"
	IfacePower         = "org.termux.QsNative.Power"
	IfaceUi            = "org.termux.QsNative.Ui"
)

// EmitFunc broadcasts a D-Bus signal from ObjectPath on a service's interface.
type EmitFunc func(signal string, values ...any) error

// ErrNotImplemented is returned by scaffolded D-Bus methods until you implement them.
var ErrNotImplemented = dbus.NewError("org.freedesktop.DBus.Error.NotSupported", []any{"not implemented yet"})

// NotImplemented returns a D-Bus error naming the unimplemented method/subcommand.
func NotImplemented(feature string) *dbus.Error {
	return dbus.NewError(
		"org.freedesktop.DBus.Error.NotSupported",
		[]any{feature + " is not implemented yet"},
	)
}

// ResolveAddress returns the explicit socket address if configured, or empty to use the session bus.
func ResolveAddress(override string) string {
	if override != "" {
		return override
	}
	return os.Getenv(EnvSocketAddr)
}

// Connect opens a connection to the singular D-Bus socket.
// If addr is empty, it connects to DBUS_SESSION_BUS_ADDRESS (started by dbus-launch).
func Connect(addr string) (*dbus.Conn, error) {
	resolved := ResolveAddress(addr)
	if resolved == "" {
		return dbus.ConnectSessionBus()
	}
	return dbus.Connect(resolved)
}
