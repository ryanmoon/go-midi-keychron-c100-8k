// PURPOSE: Unit tests for layout keycode encoding, layer switches, and the grid renderer.
// PURPOSE: Verifies behavior (round trips, edge values, error paths) with no hardware attached.
package layout

import (
	"slices"
	"strings"
	"testing"
)

func TestKeycodeRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		pad  Pad
		code uint16
	}{
		{"empty", Pad{}, 0x0000},
		{"note zero", Note(0), 0x7E40},
		{"note middle", Note(60), 0x7E40 + 60},
		{"note max", Note(127), 0x7E40 + 127},
		{"layer zero", ToLayer(0), 0x5200},
		{"layer three", ToLayer(3), 0x5203},
		{"raw passthrough", Pad{Kind: KindRaw, Value: 0x0004}, 0x0004},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.pad.Keycode(); got != tc.code {
				t.Fatalf("Keycode() = %#04x, want %#04x", got, tc.code)
			}
			if got := PadFromKeycode(tc.code); got != tc.pad {
				t.Fatalf("PadFromKeycode(%#04x) = %+v, want %+v", tc.code, got, tc.pad)
			}
		})
	}
}

func TestPadFromKeycodeKeepsUnknownCodes(t *testing.T) {
	// One past the last note and a plain letter key: neither is ours, both must survive a rewrite.
	for _, kc := range []uint16{PadFirst + MaxNote + 1, 0x0004, 0xFFFF} {
		p := PadFromKeycode(kc)
		if p.Kind != KindRaw || p.Keycode() != kc {
			t.Errorf("PadFromKeycode(%#04x) = %+v, want raw pad with the same keycode", kc, p)
		}
	}
}

func TestNotePanicsOutOfRange(t *testing.T) {
	for _, n := range []int{-1, 128, 1000} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Note(%d) did not panic", n)
				}
			}()
			Note(n)
		}()
	}
}

func TestToLayerPanicsOutOfRange(t *testing.T) {
	for _, n := range []int{-1, MaxLayer + 1} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("ToLayer(%d) did not panic", n)
				}
			}()
			ToLayer(n)
		}()
	}
}

func TestKeycodesFromKeycodesRoundTrip(t *testing.T) {
	for _, name := range Presets {
		l, err := Preset(name, DefaultPresetOptions())
		if err != nil {
			t.Fatalf("Preset(%q): %v", name, err)
		}
		kcs := l.Keycodes()
		if len(kcs) != KeyCount {
			t.Fatalf("%s: Keycodes() has %d entries, want %d", name, len(kcs), KeyCount)
		}
		back, err := FromKeycodes(kcs)
		if err != nil {
			t.Fatalf("%s: FromKeycodes: %v", name, err)
		}
		if back != l {
			t.Errorf("%s: layout changed across a keycode round trip", name)
		}
	}
}

func TestFromKeycodesRejectsWrongLength(t *testing.T) {
	for _, n := range []int{0, 99, 101, 200} {
		if _, err := FromKeycodes(make([]uint16, n)); err == nil {
			t.Errorf("FromKeycodes with %d keycodes returned no error", n)
		}
	}
}

func TestKeycodesIsRowMajorTopRowFirst(t *testing.T) {
	var l Layout
	l[0][1] = Note(10)
	l[1][0] = Note(20)
	kcs := l.Keycodes()
	if kcs[1] != PadFirst+10 || kcs[Cols] != PadFirst+20 {
		t.Fatalf("keycode order wrong: index 1 = %#04x, index %d = %#04x", kcs[1], Cols, kcs[Cols])
	}
}

func TestWithLayerSwitches(t *testing.T) {
	base := Drums()
	got, err := base.WithLayerSwitches(3)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		pos := SwitchKeys[i]
		if want := ToLayer(i); got[pos.Row][pos.Col] != want {
			t.Errorf("switch %d at %+v = %+v, want %+v", i, pos, got[pos.Row][pos.Col], want)
		}
	}
	pos := SwitchKeys[3]
	if got[pos.Row][pos.Col] != base[pos.Row][pos.Col] {
		t.Errorf("unrequested switch position %+v was modified", pos)
	}
	if base != Drums() {
		t.Error("WithLayerSwitches modified the receiver")
	}
}

func TestWithLayerSwitchesRejectsBadCounts(t *testing.T) {
	for _, n := range []int{-1, 0, len(SwitchKeys) + 1} {
		if _, err := Drums().WithLayerSwitches(n); err == nil {
			t.Errorf("WithLayerSwitches(%d) returned no error", n)
		}
	}
}

func TestDuplicates(t *testing.T) {
	var l Layout
	l[0][0] = Note(40)
	l[5][5] = Note(40)
	l[9][9] = Note(41)
	if got, want := l.Duplicates(), []int{40}; !slices.Equal(got, want) {
		t.Errorf("Duplicates() = %v, want %v", got, want)
	}
	if got := Drums().Duplicates(); len(got) != 0 {
		t.Errorf("Drums().Duplicates() = %v, want none", got)
	}
}

func TestStringShowsEveryKind(t *testing.T) {
	var l Layout
	l[0][0] = Note(36)
	l[0][1] = ToLayer(2)
	l[0][2] = Pad{Kind: KindRaw, Value: 0x00AB}
	l[0][3] = PadFromKeycode(keycodeTransparent)
	first, _, _ := strings.Cut(l.String(), "\n")
	for _, want := range []string{"36", "L2", "00AB", "TRNS", "--"} {
		if !strings.Contains(first, want) {
			t.Errorf("first row %q missing %q", first, want)
		}
	}
	if got := strings.Count(l.String(), "\n"); got != Rows {
		t.Errorf("String() has %d lines, want %d", got, Rows)
	}
}
