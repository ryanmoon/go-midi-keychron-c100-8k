// PURPOSE: VIA raw-HID protocol client for the C100 8K: read and write keymap layers over a Transport.
// PURPOSE: Exposes only keymap commands; it has no bootloader-jump or EEPROM-reset, so a bug cannot brick the pad.
package via

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"go-midi-keyboard/layout"
)

const (
	// VendorID and ProductID identify the C100 8K in normal (non-bootloader) mode.
	VendorID  uint16 = 0x3434
	ProductID uint16 = 0x042C

	// UsagePage and Usage select the VIA raw HID interface among the pad's HID interfaces.
	UsagePage uint16 = 0xFF60
	Usage     uint16 = 0x61

	// ReportSize is the fixed size of every VIA request and reply.
	ReportSize = 32
)

// VIA command IDs.
const (
	cmdProtocolVersion  byte = 0x01
	cmdGetKeyboardValue byte = 0x02
	cmdSetKeycode       byte = 0x05
	cmdLayerCount       byte = 0x11
	cmdGetBuffer        byte = 0x12

	// valueFirmwareVersion selects the firmware-version value of cmdGetKeyboardValue.
	valueFirmwareVersion byte = 0x04

	// cmdUnhandled is what firmware puts in byte 0 of a reply to a command it does not implement.
	cmdUnhandled byte = 0xFF

	// maxBufferChunk is the most keymap bytes one get-buffer request can return: the reply holds a
	// 4-byte header and the rest of the 32-byte report.
	maxBufferChunk = ReportSize - 4

	// bytesPerKeycode: keycodes are stored big-endian, two bytes each.
	bytesPerKeycode = 2

	// exchangeTimeout bounds one request/reply round trip.
	exchangeTimeout = 2 * time.Second
)

// Request and Reply are the raw 32-byte VIA reports.
type (
	Request [ReportSize]byte
	Reply   [ReportSize]byte
)

// Transport moves one VIA request to the pad and returns its reply.
type Transport interface {
	// Exchange sends req and returns the pad's reply. It must honor ctx cancellation.
	Exchange(ctx context.Context, req Request) (Reply, error)
	// Close releases the underlying device.
	Close() error
}

// Device is a connected pad.
type Device struct {
	transport  Transport
	layerCount int // 0 until first queried
}

// NewDevice wraps a Transport. Use Open to connect to real hardware.
func NewDevice(t Transport) *Device {
	return &Device{transport: t}
}

// Close releases the underlying transport.
func (d *Device) Close() error {
	return d.transport.Close()
}

// echoLen is how many bytes after the command the firmware repeats back in its reply.
func echoLen(cmd byte) int {
	switch cmd {
	case cmdGetKeyboardValue:
		return 1 // value ID
	case cmdGetBuffer:
		return 3 // offset (2) and length
	case cmdSetKeycode:
		return 5 // layer, row, column and keycode (2)
	default:
		return 0
	}
}

// answers reports whether reply belongs to req: the same command and the same echoed arguments.
func answers(req Request, reply Reply) bool {
	n := 1 + echoLen(req[0])
	return bytes.Equal(req[:n], reply[:n])
}

// exchange sends a request and checks that the reply answers it.
func (d *Device) exchange(ctx context.Context, req Request) (Reply, error) {
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()

	reply, err := d.transport.Exchange(ctx, req)
	if err != nil {
		return reply, err
	}
	switch {
	case reply[0] == cmdUnhandled:
		return reply, fmt.Errorf("firmware does not implement VIA command %#02x", req[0])
	case !answers(req, reply):
		return reply, fmt.Errorf("out-of-sync reply to command %#02x: sent % x, got % x",
			req[0], req[:1+echoLen(req[0])], reply[:1+echoLen(req[0])])
	}
	return reply, nil
}

// ProtocolVersion returns the VIA protocol version the firmware speaks.
func (d *Device) ProtocolVersion(ctx context.Context) (uint16, error) {
	reply, err := d.exchange(ctx, Request{cmdProtocolVersion})
	if err != nil {
		return 0, fmt.Errorf("via: read protocol version: %w", err)
	}
	return uint16(reply[1])<<8 | uint16(reply[2]), nil
}

// FirmwareVersion returns the number the firmware was built with (QMK's VIA_FIRMWARE_VERSION).
// Firmware that does not set one reports 0.
func (d *Device) FirmwareVersion(ctx context.Context) (uint32, error) {
	reply, err := d.exchange(ctx, Request{cmdGetKeyboardValue, valueFirmwareVersion})
	if err != nil {
		return 0, fmt.Errorf("via: read firmware version: %w", err)
	}
	return binary.BigEndian.Uint32(reply[2:6]), nil
}

// LayerCount returns how many keymap layers the firmware stores.
func (d *Device) LayerCount(ctx context.Context) (int, error) {
	if d.layerCount > 0 {
		return d.layerCount, nil
	}
	reply, err := d.exchange(ctx, Request{cmdLayerCount})
	if err != nil {
		return 0, fmt.Errorf("via: read layer count: %w", err)
	}
	if reply[1] == 0 {
		return 0, errors.New("via: firmware reports zero keymap layers")
	}
	d.layerCount = int(reply[1])
	return d.layerCount, nil
}

// checkLayer fails when layer is not stored on the pad.
func (d *Device) checkLayer(ctx context.Context, layer int) error {
	count, err := d.LayerCount(ctx)
	if err != nil {
		return err
	}
	if layer < 0 || layer >= count {
		return fmt.Errorf("via: layer %d out of range: pad stores layers 0..%d", layer, count-1)
	}
	return nil
}

// ReadLayer returns one layer's keycodes, row-major with the top row first.
func (d *Device) ReadLayer(ctx context.Context, layer int) ([]uint16, error) {
	if err := d.checkLayer(ctx, layer); err != nil {
		return nil, err
	}
	total := layout.KeyCount * bytesPerKeycode
	base := layer * total
	raw := make([]byte, 0, total)
	for off := 0; off < total; off += maxBufferChunk {
		n := min(maxBufferChunk, total-off)
		addr := base + off
		req := Request{cmdGetBuffer, byte(addr >> 8), byte(addr), byte(n)}
		reply, err := d.exchange(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("via: read layer %d at byte offset %d: %w", layer, addr, err)
		}
		raw = append(raw, reply[4:4+n]...)
	}
	kcs := make([]uint16, layout.KeyCount)
	for i := range kcs {
		kcs[i] = uint16(raw[i*bytesPerKeycode])<<8 | uint16(raw[i*bytesPerKeycode+1])
	}
	return kcs, nil
}

// SetKeycode writes one key. The firmware stores it in EEPROM, so callers writing many keys should
// skip unchanged ones; WriteLayer does.
func (d *Device) SetKeycode(ctx context.Context, layer, row, col int, keycode uint16) error {
	if err := d.checkLayer(ctx, layer); err != nil {
		return err
	}
	if row < 0 || row >= layout.Rows || col < 0 || col >= layout.Cols {
		return fmt.Errorf("via: key (%d,%d) outside the %dx%d matrix", row, col, layout.Rows, layout.Cols)
	}
	req := Request{cmdSetKeycode, byte(layer), byte(row), byte(col), byte(keycode >> 8), byte(keycode)}
	if _, err := d.exchange(ctx, req); err != nil {
		return fmt.Errorf("via: set layer %d key (%d,%d) to %#04x: %w", layer, row, col, keycode, err)
	}
	return nil
}

// WriteLayer makes a layer match keycodes, writing only the keys that differ, then reads the layer
// back to verify. It returns how many keys it wrote.
func (d *Device) WriteLayer(ctx context.Context, layer int, keycodes []uint16) (int, error) {
	if len(keycodes) != layout.KeyCount {
		return 0, fmt.Errorf("via: layer needs %d keycodes, got %d", layout.KeyCount, len(keycodes))
	}
	current, err := d.ReadLayer(ctx, layer)
	if err != nil {
		return 0, err
	}
	written := 0
	for i, want := range keycodes {
		if current[i] == want {
			continue
		}
		if err := d.SetKeycode(ctx, layer, i/layout.Cols, i%layout.Cols, want); err != nil {
			return written, err
		}
		written++
	}
	after, err := d.ReadLayer(ctx, layer)
	if err != nil {
		return written, fmt.Errorf("via: verify layer %d: %w", layer, err)
	}
	for i, want := range keycodes {
		if after[i] != want {
			return written, fmt.Errorf("via: verify layer %d: key (%d,%d) reads back %#04x, wanted %#04x",
				layer, i/layout.Cols, i%layout.Cols, after[i], want)
		}
	}
	return written, nil
}
