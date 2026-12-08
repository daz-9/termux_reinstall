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
func (c *Client) Subscribe(ctx context.Context, iface, signalName string, handler func(body []any)) error {
	if err := c.conn.AddMatchSignal(
		dbus.WithMatchObjectPath(ObjectPath),
		dbus.WithMatchInterface(iface),
		dbus.WithMatchMember(signalName),
	); err != nil {
		return fmt.Errorf("add match signal %s.%s: %w", iface, signalName, err)
	}

	ch := make(chan *dbus.Signal, 32)
	c.conn.Signal(ch)
	defer c.conn.RemoveSignal(ch)

	target := iface + "." + signalName
	for {
		select {
		case <-ctx.Done():
			return nil
		case sig, ok := <-ch:
			if !ok {
				return nil
			}
			if sig != nil && sig.Path == ObjectPath && sig.Name == target && handler != nil {
				handler(sig.Body)
			}
		}
	}
}

// SubscribeAll listens for all D-Bus signals emitted from ObjectPath on a single connection.
func (c *Client) SubscribeAll(ctx context.Context, handler func(name string, body []any)) error {
	if err := c.conn.AddMatchSignal(
		dbus.WithMatchObjectPath(ObjectPath),
	); err != nil {
		return fmt.Errorf("add match signal all: %w", err)
	}

	ch := make(chan *dbus.Signal, 64)
	c.conn.Signal(ch)
	defer c.conn.RemoveSignal(ch)

	for {
		select {
		case <-ctx.Done():
			return nil
		case sig, ok := <-ch:
			if !ok {
				return nil
			}
			if sig != nil && sig.Path == ObjectPath && handler != nil {
				handler(sig.Name, sig.Body)
			}
		}
	}
}

// Close closes the D-Bus connection.
func (c *Client) Close() error {
	return c.conn.Close()
}
