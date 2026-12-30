// PURPOSE: Tests for the VIA client against an in-memory pad that implements the same wire protocol.
// PURPOSE: Only the USB boundary is faked; framing, chunking, diff-writes, and error paths are the real code.
package via

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"go-midi-keyboard/layout"
)

// fakePad speaks the VIA commands this package uses, backed by a flat keymap buffer.
type fakePad struct {
	keymap      []byte // layers * KeyCount * 2 bytes, big-endian keycodes
	layers      int
	firmware    uint32 // answer to the firmware-version query
	setCalls    int
	dropWrites  bool // accept set-keycode but store nothing, like a pad that lost the write
	staleReply  bool // answer every request with the previous reply
	wrongEcho   bool // echo a different get-buffer offset, as if answering another request
	noLayerCmd  bool // answer the layer-count command as unhandled
	lastReply   Reply
	exchangeErr error
}

func newFakePad(layers int) *fakePad {
	return &fakePad{
		keymap: make([]byte, layers*layout.KeyCount*bytesPerKeycode),
		layers: layers,
	}
}

func (p *fakePad) set(layer, row, col int, kc uint16) {
	i := (layer*layout.KeyCount + row*layout.Cols + col) * bytesPerKeycode
	p.keymap[i], p.keymap[i+1] = byte(kc>>8), byte(kc)
}

func (p *fakePad) get(layer, row, col int) uint16 {
	i := (layer*layout.KeyCount + row*layout.Cols + col) * bytesPerKeycode
	return uint16(p.keymap[i])<<8 | uint16(p.keymap[i+1])
}

func (p *fakePad) Exchange(_ context.Context, req Request) (Reply, error) {
	if p.exchangeErr != nil {
		return Reply{}, p.exchangeErr
	}
	if p.staleReply {
		return p.lastReply, nil
	}
	reply := Reply(req) // VIA firmware answers in place: the reply starts as a copy of the request
	switch req[0] {
	case cmdProtocolVersion:
		reply[1], reply[2] = 0, 12
	case cmdGetKeyboardValue:
		if req[1] != valueFirmwareVersion {
			reply[0] = cmdUnhandled
			break
		}
		binary.BigEndian.PutUint32(reply[2:6], p.firmware)
	case cmdLayerCount:
		if p.noLayerCmd {
			reply[0] = cmdUnhandled
			break
		}
		reply[1] = byte(p.layers)
	case cmdGetBuffer:
		off := int(req[1])<<8 | int(req[2])
		n := int(req[3])
		copy(reply[4:], p.keymap[off:off+n])
		if p.wrongEcho {
			reply[2]++
		}
	case cmdSetKeycode:
		if !p.dropWrites {
			p.set(int(req[1]), int(req[2]), int(req[3]), uint16(req[4])<<8|uint16(req[5]))
		}
		p.setCalls++
	default:
		reply[0] = cmdUnhandled
	}
	p.lastReply = reply
	return reply, nil
}

func (p *fakePad) Close() error { return nil }

func TestProtocolVersionAndLayerCount(t *testing.T) {
	d := NewDevice(newFakePad(4))
	v, err := d.ProtocolVersion(t.Context())
	if err != nil || v != 12 {
		t.Fatalf("ProtocolVersion() = %d, %v; want 12, nil", v, err)
	}
	n, err := d.LayerCount(t.Context())
	if err != nil || n != 4 {
		t.Fatalf("LayerCount() = %d, %v; want 4, nil", n, err)
	}
}

func TestReadLayerDecodesBigEndianAcrossChunks(t *testing.T) {
	pad := newFakePad(2)
	// Keys at both ends and either side of every 28-byte (14-key) chunk boundary.
	marks := map[int]uint16{0: 0x7E40, 99: 0xABCD}
	for first := 14; first < layout.KeyCount; first += 14 {
		marks[first-1], marks[first] = uint16(0x1000+first-1), uint16(0x1000+first)
	}
	for i, kc := range marks {
		pad.set(1, i/layout.Cols, i%layout.Cols, kc)
	}
	got, err := NewDevice(pad).ReadLayer(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != layout.KeyCount {
		t.Fatalf("read %d keycodes, want %d", len(got), layout.KeyCount)
	}
	for i, want := range marks {
		if got[i] != want {
			t.Errorf("key %d = %#04x, want %#04x", i, got[i], want)
		}
	}
	if got[1] != 0 {
		t.Errorf("unwritten key 1 = %#04x, want 0", got[1])
	}
}

func TestReadLayerDoesNotBleedBetweenLayers(t *testing.T) {
	pad := newFakePad(3)
	pad.set(0, 9, 9, 0x1111)
	pad.set(2, 0, 0, 0x2222)
	d := NewDevice(pad)
	l1, err := d.ReadLayer(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(l1, func(kc uint16) bool { return kc != 0 }) {
		t.Error("layer 1 picked up keycodes from a neighbouring layer")
	}
}

func TestWriteLayerWritesOnlyChangedKeys(t *testing.T) {
	pad := newFakePad(4)
	d := NewDevice(pad)
	want := layout.Drums().Keycodes()

	written, err := d.WriteLayer(t.Context(), 1, want)
	if err != nil {
		t.Fatal(err)
	}
	if written != layout.KeyCount {
		t.Errorf("first write changed %d keys, want %d", written, layout.KeyCount)
	}
	for i, kc := range want {
		if got := pad.get(1, i/layout.Cols, i%layout.Cols); got != kc {
			t.Fatalf("key %d on pad = %#04x, want %#04x", i, got, kc)
		}
	}

	pad.setCalls = 0
	written, err = d.WriteLayer(t.Context(), 1, want)
	if err != nil {
		t.Fatal(err)
	}
	if written != 0 || pad.setCalls != 0 {
		t.Errorf("rewriting an identical layer wrote %d keys with %d set calls, want none (EEPROM wear)", written, pad.setCalls)
	}

	changed := slices.Clone(want)
	changed[42] ^= 1
	pad.setCalls = 0
	if written, err = d.WriteLayer(t.Context(), 1, changed); err != nil || written != 1 || pad.setCalls != 1 {
		t.Errorf("one-key change: written=%d setCalls=%d err=%v, want 1, 1, nil", written, pad.setCalls, err)
	}
}

func TestWriteLayerDetectsLostWrites(t *testing.T) {
	pad := newFakePad(1)
	pad.dropWrites = true
	_, err := NewDevice(pad).WriteLayer(t.Context(), 0, layout.Drums().Keycodes())
	if err == nil || !strings.Contains(err.Error(), "verify") {
		t.Fatalf("err = %v, want a verification failure", err)
	}
}

func TestWriteLayerRejectsWrongKeycodeCount(t *testing.T) {
	d := NewDevice(newFakePad(1))
	for _, n := range []int{0, 99, 101} {
		if _, err := d.WriteLayer(t.Context(), 0, make([]uint16, n)); err == nil {
			t.Errorf("WriteLayer with %d keycodes returned no error", n)
		}
	}
}

func TestLayerOutOfRange(t *testing.T) {
	d := NewDevice(newFakePad(4))
	for _, layer := range []int{-1, 4, 9} {
		if _, err := d.ReadLayer(t.Context(), layer); err == nil {
			t.Errorf("ReadLayer(%d) returned no error", layer)
		}
		if err := d.SetKeycode(t.Context(), layer, 0, 0, 1); err == nil {
			t.Errorf("SetKeycode(layer %d) returned no error", layer)
		}
	}
}

func TestSetKeycodeRejectsOffMatrixKeys(t *testing.T) {
	d := NewDevice(newFakePad(1))
	for _, pos := range [][2]int{{-1, 0}, {0, -1}, {10, 0}, {0, 10}} {
		if err := d.SetKeycode(t.Context(), 0, pos[0], pos[1], 1); err == nil {
			t.Errorf("SetKeycode at %v returned no error", pos)
		}
	}
}

func TestUnhandledCommandIsReported(t *testing.T) {
	pad := newFakePad(1)
	pad.noLayerCmd = true
	_, err := NewDevice(pad).LayerCount(t.Context())
	if err == nil || !strings.Contains(err.Error(), "does not implement") {
		t.Fatalf("err = %v, want an unimplemented-command error", err)
	}
}

func TestStaleReplyIsRejected(t *testing.T) {
	pad := newFakePad(1)
	d := NewDevice(pad)
	if _, err := d.ProtocolVersion(t.Context()); err != nil {
		t.Fatal(err)
	}
	pad.staleReply = true // every later answer is the protocol-version reply, whatever was asked
	_, err := d.LayerCount(t.Context())
	if err == nil || !strings.Contains(err.Error(), "out-of-sync") {
		t.Fatalf("err = %v, want an out-of-sync error", err)
	}
}

func TestReplyEchoingOtherArgumentsIsRejected(t *testing.T) {
	pad := newFakePad(1)
	pad.wrongEcho = true
	_, err := NewDevice(pad).ReadLayer(t.Context(), 0)
	if err == nil || !strings.Contains(err.Error(), "out-of-sync") {
		t.Fatalf("err = %v, want an out-of-sync error", err)
	}
}

func TestTransportErrorsKeepContext(t *testing.T) {
	pad := newFakePad(1)
	pad.exchangeErr = errors.New("usb gone")
	_, err := NewDevice(pad).ReadLayer(t.Context(), 0)
	if err == nil || !strings.Contains(err.Error(), "usb gone") {
		t.Fatalf("err = %v, want the transport error wrapped", err)
	}
}

func TestFirmwareVersionIsBigEndian(t *testing.T) {
	pad := newFakePad(4)
	pad.firmware = 0x4D4C0102
	got, err := NewDevice(pad).FirmwareVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != 0x4D4C0102 {
		t.Errorf("FirmwareVersion() = %#08x, want 0x4d4c0102", got)
	}
}

func TestFirmwareVersionReportsTransportFailure(t *testing.T) {
	pad := newFakePad(4)
	pad.exchangeErr = errors.New("unplugged")
	if _, err := NewDevice(pad).FirmwareVersion(context.Background()); !errors.Is(err, pad.exchangeErr) {
		t.Errorf("FirmwareVersion() error = %v, want it to wrap %v", err, pad.exchangeErr)
	}
}
