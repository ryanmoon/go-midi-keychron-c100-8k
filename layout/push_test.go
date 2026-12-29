// PURPOSE: Tests for the Ableton Push melodic grid against the behavior in Ableton's Push 2 manual.
// PURPOSE: Covers In Key and Chromatic, 4ths/3rds/Sequent, direction, root, octave, and error paths.
package layout

import "testing"

// noteAt returns the note `up` rows above the bottom row and `col` columns from the left, or -1.
func noteAt(l Layout, up, col int) int {
	p := l[Rows-1-up][col]
	if p.Kind != KindNote {
		return -1
	}
	return int(p.Value)
}

func cMajorPush(layout PushLayout) PushSpec {
	return PushSpec{Intervals: Scales["major"], Octave: 1, Layout: layout}
}

func TestPushStartupStateMatchesAbletonManual(t *testing.T) {
	// "By default, every note on the grid is in the key of C major. The bottom left pad plays C1.
	// Moving upward, each pad is a fourth higher. Moving to the right, each pad is the next note in
	// the C major scale."
	l, err := Push(cMajorPush(Push4ths))
	if err != nil {
		t.Fatal(err)
	}
	wantBottom := []int{36, 38, 40, 41, 43, 45, 47, 48}
	for col, want := range wantBottom {
		if got := noteAt(l, 0, col); got != want {
			t.Errorf("bottom row col %d = %d, want %d", col, got, want)
		}
	}
	for up, want := range []int{36, 41, 47, 52} { // C, F, B, E: three scale degrees per row
		if got := noteAt(l, up, 0); got != want {
			t.Errorf("column 0, %d rows up = %d, want %d", up, got, want)
		}
	}
	if got := noteAt(l, 7, 7); got != 84 {
		t.Errorf("top-right of the 8x8 = %d, want 84 (C5)", got)
	}
}

func TestPushInKeyFourthsIsTheScalePresetWithThreeDegreesPerRow(t *testing.T) {
	push, err := Push(cMajorPush(Push4ths))
	if err != nil {
		t.Fatal(err)
	}
	scale, err := Scale(0, Scales["major"], 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if push != scale {
		t.Error("Push In Key 4ths differs from Scale with a 3-degree row step")
	}
}

func TestPushInKeyRowOffsets(t *testing.T) {
	tests := []struct {
		layout PushLayout
		upOne  int // note one row above the bottom-left C1
		upTwo  int
	}{
		{Push4ths, 41, 47},    // F1, B1: 3 and 6 degrees
		{Push3rds, 40, 43},    // E1, G1: 2 and 4 degrees
		{PushSequent, 50, 64}, // D2, E3: 8 and 16 degrees
	}
	for _, tc := range tests {
		t.Run(string(tc.layout), func(t *testing.T) {
			l, err := Push(cMajorPush(tc.layout))
			if err != nil {
				t.Fatal(err)
			}
			if got := noteAt(l, 1, 0); got != tc.upOne {
				t.Errorf("one row up = %d, want %d", got, tc.upOne)
			}
			if got := noteAt(l, 2, 0); got != tc.upTwo {
				t.Errorf("two rows up = %d, want %d", got, tc.upTwo)
			}
		})
	}
}

func TestPushSequentRepeatsNoNoteAcrossThe8x8(t *testing.T) {
	// "The Sequent layout puts all notes sequentially in order... it has no duplicated notes."
	for _, chromatic := range []bool{false, true} {
		spec := cMajorPush(PushSequent)
		spec.Chromatic = chromatic
		l, err := Push(spec)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[int]bool{}
		for up := range 8 {
			for col := range 8 {
				n := noteAt(l, up, col)
				if n < 0 {
					continue // above note 127: Sequent In Key spans about nine octaves
				}
				if seen[n] {
					t.Fatalf("chromatic=%v: note %d repeats inside the 8x8 (at %d up, col %d)", chromatic, n, up, col)
				}
				seen[n] = true
			}
		}
	}
}

func TestPushChromaticRowOffsetsAreFiveFourEightSemitones(t *testing.T) {
	for layout, want := range map[PushLayout]int{Push4ths: 41, Push3rds: 40, PushSequent: 44} {
		spec := cMajorPush(layout)
		spec.Chromatic = true
		l, err := Push(spec)
		if err != nil {
			t.Fatal(err)
		}
		for col := range 10 {
			if got := noteAt(l, 0, col); got != 36+col {
				t.Errorf("%s: bottom row col %d = %d, want %d (every semitone)", layout, col, got, 36+col)
			}
		}
		if got := noteAt(l, 1, 0); got != want {
			t.Errorf("%s: one row up = %d, want %d", layout, got, want)
		}
	}
}

func TestPushChromaticIgnoresScale(t *testing.T) {
	a := PushSpec{Octave: 1, Layout: Push4ths, Chromatic: true}
	b := a
	b.Intervals = Scales["blues"]
	la, errA := Push(a)
	lb, errB := Push(b)
	if errA != nil || errB != nil {
		t.Fatalf("errors: %v, %v", errA, errB)
	}
	if la != lb {
		t.Error("a chromatic grid changed with the scale")
	}
}

func TestPushHorizontalRotatesTheGrid(t *testing.T) {
	// "With a Layout of 4ths, each pad is a 4th higher than the pad to its left."
	spec := cMajorPush(Push4ths)
	spec.Horizontal = true
	l, err := Push(spec)
	if err != nil {
		t.Fatal(err)
	}
	if got := noteAt(l, 0, 1); got != 41 {
		t.Errorf("one pad right = %d, want 41 (a 4th above C1)", got)
	}
	if got := noteAt(l, 1, 0); got != 38 {
		t.Errorf("one pad up = %d, want 38 (next scale degree)", got)
	}

	spec.Chromatic = true
	l, err = Push(spec)
	if err != nil {
		t.Fatal(err)
	}
	if noteAt(l, 0, 1) != 41 || noteAt(l, 1, 0) != 37 {
		t.Errorf("chromatic horizontal: right = %d, up = %d; want 41 and 37", noteAt(l, 0, 1), noteAt(l, 1, 0))
	}
}

func TestPushRootAndOctaveMoveTheBottomLeftPad(t *testing.T) {
	spec := cMajorPush(Push4ths)
	spec.Root = 2 // D
	l, err := Push(spec)
	if err != nil {
		t.Fatal(err)
	}
	if got := noteAt(l, 0, 0); got != 38 {
		t.Errorf("D major bottom-left = %d, want 38 (D1)", got)
	}
	if got := noteAt(l, 0, 1); got != 40 {
		t.Errorf("D major second pad = %d, want 40 (E1)", got)
	}
	spec.Root, spec.Octave = 0, 2
	if l, err = Push(spec); err != nil || noteAt(l, 0, 0) != 48 {
		t.Errorf("octave 2 bottom-left = %d, %v; want 48", noteAt(l, 0, 0), err)
	}
}

func TestPushLeavesPadsAboveMIDIRangeEmpty(t *testing.T) {
	spec := cMajorPush(Push4ths)
	spec.Octave = 6
	l, err := Push(spec)
	if err != nil {
		t.Fatal(err)
	}
	if l[0][Cols-1].Kind != KindNone {
		t.Error("a pad above note 127 should be empty")
	}
}

func TestPushRejectsBadInput(t *testing.T) {
	tests := map[string]PushSpec{
		"unknown layout":  {Intervals: Scales["major"], Octave: 1, Layout: "5ths"},
		"empty layout":    {Intervals: Scales["major"], Octave: 1},
		"no scale":        {Octave: 1, Layout: Push4ths},
		"bad root":        {Root: 12, Intervals: Scales["major"], Octave: 1, Layout: Push4ths},
		"octave too low":  {Intervals: Scales["major"], Octave: -3, Layout: Push4ths},
		"octave too high": {Intervals: Scales["major"], Octave: 9, Layout: Push4ths},
	}
	for name, spec := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Push(spec); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestPushPresetUsesOptions(t *testing.T) {
	opts := DefaultPresetOptions()
	def, err := Preset("push", opts)
	if err != nil {
		t.Fatal(err)
	}
	if noteAt(def, 0, 0) != 36 || noteAt(def, 1, 0) != 41 {
		t.Errorf("default push preset: bottom-left %d, one up %d; want Push's startup grid (36, 41)", noteAt(def, 0, 0), noteAt(def, 1, 0))
	}

	opts.PushChromatic, opts.PushLayout, opts.Root = true, Push3rds, 2
	l, err := Preset("push", opts)
	if err != nil {
		t.Fatal(err)
	}
	if noteAt(l, 0, 0) != 38 || noteAt(l, 1, 0) != 42 {
		t.Errorf("chromatic 3rds in D: bottom-left %d, one up %d; want 38 and 42", noteAt(l, 0, 0), noteAt(l, 1, 0))
	}

	opts.Scale = "nope"
	if _, err := Preset("push", opts); err == nil {
		t.Error("unknown scale returned no error")
	}
}

func TestPushLeavesLayerSwitchKeysUsable(t *testing.T) {
	// Switch keys replace pads, so stamping must work on a full grid.
	l, err := Preset("push", DefaultPresetOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.WithLayerSwitches(len(SwitchKeys)); err != nil {
		t.Fatal(err)
	}
}

func TestPushSequentInKeyRunsOutOfMIDIRangeFromOctaveOne(t *testing.T) {
	// 64 scale degrees is about nine octaves, so from C1 the top rows pass note 127. Starting lower
	// brings them back; this pins that behavior so the README's advice stays true.
	spec := cMajorPush(PushSequent)
	l, err := Push(spec)
	if err != nil {
		t.Fatal(err)
	}
	if noteAt(l, 7, 7) != -1 {
		t.Errorf("octave 1 top-right of the 8x8 = %d, want an empty pad", noteAt(l, 7, 7))
	}
	spec.Octave = -1
	if l, err = Push(spec); err != nil || noteAt(l, 7, 7) < 0 {
		t.Errorf("octave -1 top-right = %d, %v; want a real note", noteAt(l, 7, 7), err)
	}
}
