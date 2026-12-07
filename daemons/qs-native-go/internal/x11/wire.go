package x11

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

type wireConn struct {
	mu   sync.Mutex
	conn net.Conn
	seq  uint16
	root uint32
}

func dialX11(sockPath string) (*wireConn, error) {
	conn, err := net.DialTimeout("unix", sockPath, 2*time.Second)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	// Little-endian X11 v11.0 setup without auth
	setup := []byte{'l', 0, 11, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	if _, err := conn.Write(setup); err != nil {
		_ = conn.Close()
		return nil, err
	}

	var hdr [8]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		_ = conn.Close()
		return nil, err
	}
	extraWords := int(binary.LittleEndian.Uint16(hdr[6:8]))
	body := make([]byte, extraWords*4)
	if _, err := io.ReadFull(conn, body); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if hdr[0] != 1 {
		_ = conn.Close()
		return nil, fmt.Errorf("x11 setup failed (status=%d)", hdr[0])
	}
	if len(body) < 32 {
		_ = conn.Close()
		return nil, fmt.Errorf("x11 setup body too short: %d", len(body))
	}

	vendorLen := int(binary.LittleEndian.Uint16(body[16:18]))
	numFormats := int(body[21])
	rootsOff := 32 + ((vendorLen + 3) &^ 3) + numFormats*8
	if rootsOff+4 > len(body) {
		_ = conn.Close()
		return nil, fmt.Errorf("x11 root window offset out of range")
	}
	root := binary.LittleEndian.Uint32(body[rootsOff : rootsOff+4])
	_ = conn.SetDeadline(time.Time{})

	return &wireConn{conn: conn, root: root}, nil
}

func (w *wireConn) close() {
	_ = w.conn.Close()
}

func (w *wireConn) writeReq(pkt []byte) (uint16, error) {
	w.seq++
	if w.seq == 0 {
		w.seq = 1
	}
	_, err := w.conn.Write(pkt)
	return w.seq, err
}

func (w *wireConn) readPacket() (byte, [32]byte, []byte, error) {
	var pkt [32]byte
	if _, err := io.ReadFull(w.conn, pkt[:]); err != nil {
		return 0, pkt, nil, err
	}
	if pkt[0] == 1 {
		extraWords := int(binary.LittleEndian.Uint32(pkt[4:8]))
		if extraWords > 0 && extraWords < 1<<20 {
			extra := make([]byte, extraWords*4)
			if _, err := io.ReadFull(w.conn, extra); err != nil {
				return 0, pkt, nil, err
			}
			return pkt[0], pkt, extra, nil
		}
	}
	return pkt[0], pkt, nil, nil
}

func (w *wireConn) roundTrip(pkt []byte) ([32]byte, []byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	_ = w.conn.SetDeadline(time.Now().Add(2 * time.Second))
	defer func() { _ = w.conn.SetDeadline(time.Time{}) }()

	seq, err := w.writeReq(pkt)
	if err != nil {
		return [32]byte{}, nil, err
	}
	for {
		kind, hdr, extra, err := w.readPacket()
		if err != nil {
			return [32]byte{}, nil, err
		}
		if kind == 1 && binary.LittleEndian.Uint16(hdr[2:4]) == seq {
			return hdr, extra, nil
		}
		if kind == 0 && binary.LittleEndian.Uint16(hdr[2:4]) == seq {
			return hdr, extra, fmt.Errorf("x11 error code=%d major=%d minor=%d", hdr[1], hdr[10], binary.LittleEndian.Uint16(hdr[8:10]))
		}
		// Ignore async events while waiting for a synchronous reply
	}
}

func (w *wireConn) sendVoid(pkt []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err := w.writeReq(pkt)
	return err
}

func buildQueryExtensionReq(name string) []byte {
	n := len(name)
	pad := (4 - (n % 4)) % 4
	words := 2 + (n+pad)/4
	pkt := make([]byte, words*4)
	pkt[0] = 98 // QueryExtension
	binary.LittleEndian.PutUint16(pkt[2:4], uint16(words))
	binary.LittleEndian.PutUint16(pkt[4:6], uint16(n))
	copy(pkt[8:], name)
	return pkt
}

func (w *wireConn) queryExtension(name string) (byte, bool, error) {
	hdr, _, err := w.roundTrip(buildQueryExtensionReq(name))
	if err != nil {
		return 0, false, err
	}
	return hdr[9], hdr[8] != 0, nil
}

func (w *wireConn) xfixesQueryVersion(major byte) error {
	pkt := make([]byte, 12)
	pkt[0] = major
	pkt[1] = 0 // XFixesQueryVersion
	binary.LittleEndian.PutUint16(pkt[2:4], 3)
	binary.LittleEndian.PutUint32(pkt[4:8], 5)
	binary.LittleEndian.PutUint32(pkt[8:12], 0)
	_, _, err := w.roundTrip(pkt)
	return err
}

func (w *wireConn) xfixesHideCursor(major byte, win uint32) error {
	pkt := make([]byte, 8)
	pkt[0] = major
	pkt[1] = 29 // XFixesHideCursor
	binary.LittleEndian.PutUint16(pkt[2:4], 2)
	binary.LittleEndian.PutUint32(pkt[4:8], win)
	return w.sendVoid(pkt)
}

func (w *wireConn) xfixesShowCursor(major byte, win uint32) error {
	pkt := make([]byte, 8)
	pkt[0] = major
	pkt[1] = 30 // XFixesShowCursor
	binary.LittleEndian.PutUint16(pkt[2:4], 2)
	binary.LittleEndian.PutUint32(pkt[4:8], win)
	return w.sendVoid(pkt)
}

func (w *wireConn) xiQueryVersion(major byte) error {
	pkt := make([]byte, 8)
	pkt[0] = major
	pkt[1] = 47 // XIQueryVersion
	binary.LittleEndian.PutUint16(pkt[2:4], 2)
	binary.LittleEndian.PutUint16(pkt[4:6], 2)
	binary.LittleEndian.PutUint16(pkt[6:8], 2)
	_, _, err := w.roundTrip(pkt)
	return err
}

func (w *wireConn) xiSelectRawButtonPress(major byte, win uint32) error {
	pkt := make([]byte, 20)
	pkt[0] = major
	pkt[1] = 46 // XISelectEvents
	binary.LittleEndian.PutUint16(pkt[2:4], 5)
	binary.LittleEndian.PutUint32(pkt[4:8], win)
	binary.LittleEndian.PutUint16(pkt[8:10], 1)      // num_masks = 1
	binary.LittleEndian.PutUint16(pkt[12:14], 1)     // XIAllMasterDevices = 1
	binary.LittleEndian.PutUint16(pkt[14:16], 1)     // mask_len = 1 (4 bytes)
	binary.LittleEndian.PutUint32(pkt[16:20], 1<<15) // XI_RawButtonPress (15)
	return w.sendVoid(pkt)
}

func (w *wireConn) queryPointer(win uint32) (rx, ry int, mask uint16, err error) {
	pkt := make([]byte, 8)
	pkt[0] = 38 // QueryPointer
	binary.LittleEndian.PutUint16(pkt[2:4], 2)
	binary.LittleEndian.PutUint32(pkt[4:8], win)
	hdr, _, err := w.roundTrip(pkt)
	if err != nil {
		return 0, 0, 0, err
	}
	rx = int(int16(binary.LittleEndian.Uint16(hdr[16:18])))
	ry = int(int16(binary.LittleEndian.Uint16(hdr[18:20])))
	mask = binary.LittleEndian.Uint16(hdr[24:26])
	return rx, ry, mask, nil
}

func (w *wireConn) getInputFocus() (uint32, error) {
	pkt := []byte{43, 0, 1, 0} // GetInputFocus
	hdr, _, err := w.roundTrip(pkt)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(hdr[8:12]), nil
}

func (w *wireConn) queryTree(win uint32) ([]uint32, error) {
	pkt := make([]byte, 8)
	pkt[0] = 15 // QueryTree
	binary.LittleEndian.PutUint16(pkt[2:4], 2)
	binary.LittleEndian.PutUint32(pkt[4:8], win)
	hdr, extra, err := w.roundTrip(pkt)
	if err != nil {
		return nil, err
	}
	n := int(binary.LittleEndian.Uint16(hdr[16:18]))
	out := make([]uint32, 0, n)
	for i := 0; i < n && (i+1)*4 <= len(extra); i++ {
		out = append(out, binary.LittleEndian.Uint32(extra[i*4:(i+1)*4]))
	}
	return out, nil
}

func (w *wireConn) getWindowAttrs(win uint32) (mapState byte, overrideRedirect bool, err error) {
	pkt := make([]byte, 8)
	pkt[0] = 3 // GetWindowAttributes
	binary.LittleEndian.PutUint16(pkt[2:4], 2)
	binary.LittleEndian.PutUint32(pkt[4:8], win)
	hdr, _, err := w.roundTrip(pkt)
	if err != nil {
		return 0, false, err
	}
	return hdr[26], hdr[27] == 1, nil
}

func (w *wireConn) getGeometry(win uint32) (rectI, error) {
	pkt := make([]byte, 8)
	pkt[0] = 14 // GetGeometry
	binary.LittleEndian.PutUint16(pkt[2:4], 2)
	binary.LittleEndian.PutUint32(pkt[4:8], win)
	hdr, _, err := w.roundTrip(pkt)
	if err != nil {
		return rectI{}, err
	}
	return rectI{
		x: int(int16(binary.LittleEndian.Uint16(hdr[12:14]))),
		y: int(int16(binary.LittleEndian.Uint16(hdr[14:16]))),
		w: int(binary.LittleEndian.Uint16(hdr[16:18])),
		h: int(binary.LittleEndian.Uint16(hdr[18:20])),
	}, nil
}

func (w *wireConn) drainEvents() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.conn.SetReadDeadline(time.Now().Add(5 * time.Millisecond))
	defer func() { _ = w.conn.SetReadDeadline(time.Time{}) }()
	got := false
	for {
		kind, _, _, err := w.readPacket()
		if err != nil {
			break
		}
		if kind >= 2 {
			got = true
		}
	}
	return got
}
