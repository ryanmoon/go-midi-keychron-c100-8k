// PURPOSE: Layout model for the Keychron C100 8K 10x10 pad: each position is a MIDI note, a layer switch, or empty.
// PURPOSE: Pure data and keycode encoding with no hardware access, so every rule here is unit-testable.
package layout

import (
	"fmt"
	"strings"
)

const (
	// Rows and Cols are the pad's matrix dimensions. Row 0 is the top row, column 0 the left column.
	Rows = 10
	Cols = 10

	// KeyCount is the number of keys on one layer.
	KeyCount = Rows * Cols

	// MaxNote is the highest MIDI note number.
	MaxNote = 127

	// PadFirst is the QMK keycode that plays MIDI note 0 (QK_USER). Note n is PadFirst+n.
	// The firmware defines it as SAFE_RANGE, which is QK_USER in QMK 0.19 and later.
	PadFirst uint16 = 0x7E40

	// toLayerBase is QMK's QK_TO keycode: switch to layer N and stay there.
	toLayerBase uint16 = 0x5200

	// MaxLayer is the highest layer number QK_TO can address.
	MaxLayer = 0x1F

	// keycodeTransparent is QMK's KC_TRNS: the key does whatever the layer below it does. A fresh
	// pad fills layers 1 and up with it. An empty pad (KC_NO, 0x0000) does nothing instead.
	keycodeTransparent uint16 = 0x0001
)

// Kind says what a pad does when pressed.
type Kind uint8

const (
	// KindNone is an unassigned key (KC_NO).
	KindNone Kind = iota
	// KindNote plays a MIDI note.
	KindNote
	// KindToLayer switches the pad to another layer.
	KindToLayer
	// KindRaw is a keycode this package does not interpret. It survives a read/write round trip untouched.
	KindRaw
)

// Pad is one key's assignment. Value holds the note, the layer number, or the raw keycode, by Kind.
type Pad struct {
	Kind  Kind
	Value uint16
}

// Pos is a position on the pad.
type Pos struct{ Row, Col int }

// Layout is one layer's worth of pads.
type Layout [Rows][Cols]Pad

// Note returns a pad that plays MIDI note n. It panics when n is outside 0..127, which is a programming error.
func Note(n int) Pad {
	if n < 0 || n > MaxNote {
		panic(fmt.Sprintf("layout: MIDI note %d out of range 0..%d", n, MaxNote))
	}
	return Pad{Kind: KindNote, Value: uint16(n)}
}

// ToLayer returns a pad that switches to the given layer. It panics when layer is outside 0..MaxLayer.
func ToLayer(layer int) Pad {
	if layer < 0 || layer > MaxLayer {
		panic(fmt.Sprintf("layout: layer %d out of range 0..%d", layer, MaxLayer))
	}
	return Pad{Kind: KindToLayer, Value: uint16(layer)}
}

// noteOrNone is Note, except notes above MaxNote become empty pads. Generators use it where running off
// the top of the MIDI range is expected and harmless.
func noteOrNone(n int) Pad {
	if n < 0 || n > MaxNote {
		return Pad{}
	}
	return Note(n)
}

// Keycode returns the QMK keycode the firmware stores for this pad.
func (p Pad) Keycode() uint16 {
	switch p.Kind {
	case KindNote:
		return PadFirst + p.Value
	case KindToLayer:
		return toLayerBase + p.Value
	case KindRaw:
		return p.Value
	default:
		return 0
	}
}

// PadFromKeycode decodes a stored keycode. Keycodes it does not recognize come back as KindRaw.
func PadFromKeycode(kc uint16) Pad {
	switch {
	case kc == 0:
		return Pad{}
	case kc >= PadFirst && kc <= PadFirst+MaxNote:
		return Pad{Kind: KindNote, Value: kc - PadFirst}
	case kc >= toLayerBase && kc <= toLayerBase+MaxLayer:
		return Pad{Kind: KindToLayer, Value: kc - toLayerBase}
	default:
		return Pad{Kind: KindRaw, Value: kc}
	}
}

// Keycodes returns the layout as the row-major keycode slice the firmware stores.
func (l Layout) Keycodes() []uint16 {
	out := make([]uint16, 0, KeyCount)
	for r := range Rows {
		for c := range Cols {
			out = append(out, l[r][c].Keycode())
		}
	}
	return out
}

// FromKeycodes builds a layout from a row-major keycode slice, as read from the firmware.
func FromKeycodes(kcs []uint16) (Layout, error) {
	var l Layout
	if len(kcs) != KeyCount {
		return l, fmt.Errorf("layout: need %d keycodes, got %d", KeyCount, len(kcs))
	}
	for i, kc := range kcs {
		l[i/Cols][i%Cols] = PadFromKeycode(kc)
	}
	return l, nil
}

// SwitchKeys are where layer-switch pads go, in layer order: the top-right column, top to bottom.
// Layer N is reached by pressing SwitchKeys[N] on any layer.
var SwitchKeys = [...]Pos{{0, 9}, {1, 9}, {2, 9}, {3, 9}}

// WithLayerSwitches returns a copy of l with a switch to each of the first count layers stamped onto
// SwitchKeys, replacing whatever was there.
func (l Layout) WithLayerSwitches(count int) (Layout, error) {
	if count < 1 || count > len(SwitchKeys) {
		return l, fmt.Errorf("layout: layer count %d out of range 1..%d", count, len(SwitchKeys))
	}
	for i := range count {
		pos := SwitchKeys[i]
		l[pos.Row][pos.Col] = ToLayer(i)
	}
	return l, nil
}

// Duplicates returns the notes that appear on more than one pad.
func (l Layout) Duplicates() []int {
	seen := map[uint16]int{}
	for r := range Rows {
		for c := range Cols {
			if p := l[r][c]; p.Kind == KindNote {
				seen[p.Value]++
			}
		}
	}
	var dups []int
	for note := range MaxNote + 1 {
		if seen[uint16(note)] > 1 {
			dups = append(dups, note)
		}
	}
	return dups
}

// String draws the layout as a grid, top row first: note numbers, "--" for empty, "Ln" for layer
// switches and "????" plus the keycode in hex for anything unrecognized.
func (l Layout) String() string {
	var b strings.Builder
	for r := range Rows {
		for c := range Cols {
			if c > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(l[r][c].label())
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (p Pad) label() string {
	switch p.Kind {
	case KindNote:
		return fmt.Sprintf("%4d", p.Value)
	case KindToLayer:
		return fmt.Sprintf("  L%d", p.Value)
	case KindRaw:
		if p.Value == keycodeTransparent {
			return "TRNS"
		}
		return fmt.Sprintf("%04X", p.Value)
	default:
		return "  --"
	}
}
