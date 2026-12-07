package bus

import (
	"context"
	"fmt"

	"github.com/godbus/dbus/v5"
)

// Client is a thin D-Bus caller used when `qs-native-go <subcmd>` is invoked as a CLI.
// It forwards requests over the singular D-Bus socket to the running daemon.
type Client struct {
	conn *dbus.Conn
	obj  dbus.BusObject
}

// Dial connects to the singular D-Bus socket and targets BusName / ObjectPath.
func Dial(addr string) (*Client, error) {
	conn, err := Connect(addr)
	if err != nil {
		return nil, fmt.Errorf("connect dbus: %w", err)
	}
	return &Client{
		conn: conn,
		obj:  conn.Object(BusName, ObjectPath),
	}, nil
}

// CallString invokes a D-Bus method returning a single JSON string.
func (c *Client) CallString(ctx context.Context, iface, method string, args ...any) (string, error) {
	var out string
	err := c.obj.CallWithContext(ctx, iface+"."+method, 0, args...).Store(&out)
	return out, err
}

// CallVoid invokes a D-Bus method with no return values.
func (c *Client) CallVoid(ctx context.Context, iface, method string, args ...any) error {
	return c.obj.CallWithContext(ctx, iface+"."+method, 0, args...).Err
}

// Subscribe listens for a D-Bus signal on the singular socket and invokes handler for each event.
//
// TODO(exercise): Implement signal match rules via conn.AddMatchSignal and stream
// payloads to stdout for CLI compatibility (`sys-diag`, `media-stream`, `wl-workspaces`).
func (c *Client) Subscribe(ctx context.Context, iface, signalName string, handler func(body []any)) error {
	_ = ctx
	_ = iface
	_ = signalName
	_ = handler
	return fmt.Errorf("bus.Client.Subscribe: %s", ErrNotImplemented.Error())
}

// Close closes the D-Bus connection.
func (c *Client) Close() error {
	return c.conn.Close()
}
