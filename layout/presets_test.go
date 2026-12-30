// PURPOSE: Unit tests for the built-in layout presets: drums, chromatic, scale, and Live Loops.
// PURPOSE: Checks the structural promises each preset makes (block contiguity, scale shape, no collisions).
package layout

import (
	"math"
	"slices"
	"testing"
)

func notesOf(l Layout) []int {
	var out []int
	for r := range Rows {
		for c := range Cols {
			if l[r][c].Kind == KindNote {
				out = append(out, int(l[r][c].Value))
			}
		}
	}
	return out
}

func TestDrumsCoversNotes16To115Once(t *testing.T) {
	notes := notesOf(Drums())
	slices.Sort(notes)
	if len(notes) != KeyCount {
		t.Fatalf("Drums has %d note pads, want %d", len(notes), KeyCount)
	}
	for i, n := range notes {
		if want := 16 + i; n != want {
			t.Fatalf("sorted note %d = %d, want %d: notes are not exactly 16..115", i, n, want)
		}
	}
}

func TestDrumsBlocksAreDrumRackPages(t *testing.T) {
	d := Drums()
	// Each 4x4 block of the bottom-left 8x8 must hold exactly the 16 notes of one Drum Rack page.
	blocks := []struct {
		name       string
		row0, col0 int
		first      int
	}{
		{"bottom-left", 6, 0, 36},
		{"top-left", 2, 0, 52},
		{"bottom-right", 6, 4, 68},
		{"top-right", 2, 4, 84},
	}
	for _, b := range blocks {
		var got []int
		for r := b.row0; r < b.row0+4; r++ {
			for c := b.col0; c < b.col0+4; c++ {
				got = append(got, int(d[r][c].Value))
			}
		}
		slices.Sort(got)
		for i, n := range got {
			if want := b.first + i; n != want {
				t.Errorf("%s block: sorted note %d = %d, want %d", b.name, i, n, want)
			}
		}
	}
	if bl := d[Rows-1][0]; bl != Note(36) {
		t.Errorf("bottom-left pad = %+v, want note 36 (the kick)", bl)
	}
}

func TestChromatic(t *testing.T) {
	c := Chromatic()
	if got := c[Rows-1][0]; got != Note(24) {
		t.Errorf("bottom-left = %+v, want note 24", got)
	}
	if got := c[Rows-1][1]; got != Note(25) {
		t.Errorf("bottom row second pad = %+v, want note 25", got)
	}
	if got := c[Rows-2][0]; got != Note(34) {
		t.Errorf("start of second row from bottom = %+v, want note 34", got)
	}
	if got := c[0][Cols-1]; got != Note(123) {
		t.Errorf("top-right = %+v, want note 123", got)
	}
	if dups := c.Duplicates(); len(dups) != 0 {
		t.Errorf("Chromatic has duplicate notes %v", dups)
	}
}

func TestScaleCMajor(t *testing.T) {
	l, err := Scale(0, Scales["major"], 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	wantBottom := []uint16{36, 38, 40, 41, 43, 45, 47, 48, 50, 52}
	for c, want := range wantBottom {
		if got := l[Rows-1][c]; got != Note(int(want)) {
			t.Errorf("bottom row col %d = %+v, want note %d", c, got, want)
		}
	}
	// One row up advances three scale degrees: degree 3 of C major is F.
	if got := l[Rows-2][0]; got != Note(41) {
		t.Errorf("one row up, col 0 = %+v, want note 41 (F)", got)
	}
}

func TestScaleRootOffsetsEveryNote(t *testing.T) {
	c, err := Scale(0, Scales["minor"], 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Scale(2, Scales["minor"], 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	for r := range Rows {
		for col := range Cols {
			if c[r][col].Kind == KindNote && d[r][col].Kind == KindNote && d[r][col].Value-c[r][col].Value != 2 {
				t.Fatalf("pad (%d,%d): D minor note %d is not C minor note %d plus 2", r, col, d[r][col].Value, c[r][col].Value)
			}
		}
	}
}

func TestScaleOctaveStepPutsRootInLeftColumn(t *testing.T) {
	for _, name := range ScaleNames() {
		l, err := Scale(7, Scales[name], 1, OctaveStep)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for r := range Rows {
			want := 12*(1+2) + 7 + 12*(Rows-1-r)
			if want > MaxNote {
				continue
			}
			if got := l[r][0]; got != Note(want) {
				t.Errorf("%s row %d col 0 = %+v, want note %d (the root)", name, r, got, want)
			}
		}
	}
}

func TestScaleLeavesPadsAboveMIDIRangeEmpty(t *testing.T) {
	l, err := Scale(0, Scales["major"], 6, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got := l[0][Cols-1]; got.Kind != KindNone {
		t.Errorf("top-right pad = %+v, want empty (note would exceed 127)", got)
	}
	if got := l[Rows-1][0]; got != Note(12*8) {
		t.Errorf("bottom-left = %+v, want note 96", got)
	}
}

func TestScaleRejectsBadInput(t *testing.T) {
	tests := []struct {
		name      string
		root      int
		intervals []int
		octave    int
		step      int
	}{
		{"negative root", -1, Scales["major"], 1, 3},
		{"root above B", 12, Scales["major"], 1, 3},
		{"no intervals", 0, nil, 1, 3},
		{"negative step", 0, Scales["major"], 1, -1},
		{"step past the note range", 0, Scales["major"], 1, math.MaxInt},
		{"octave below range", 0, Scales["major"], -3, 3},
		{"octave above range", 0, Scales["major"], 9, 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Scale(tc.root, tc.intervals, tc.octave, tc.step); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestLiveLoopsStructure(t *testing.T) {
	l := LiveLoops()
	if got := len(notesOf(l)); got != 88 {
		t.Errorf("LiveLoops has %d note pads, want 88 (64 cells + 8 scenes + 8 stops + 8 utility)", got)
	}
	if dups := l.Duplicates(); len(dups) != 0 {
		t.Errorf("LiveLoops has duplicate notes %v", dups)
	}
	if got := l[2][0]; got != Note(LiveLoopsCellBase) {
		t.Errorf("scene 1 track 1 = %+v, want note %d", got, LiveLoopsCellBase)
	}
	if got := l[9][7]; got != Note(99) {
		t.Errorf("scene 8 track 8 = %+v, want note 99", got)
	}
	if got := l[5][8]; got != Note(LiveLoopsSceneBase+3) {
		t.Errorf("scene 4 launch = %+v, want note %d", got, LiveLoopsSceneBase+3)
	}
	if got := l[0][4]; got != Note(LiveLoopsStopBase+4) {
		t.Errorf("track 5 stop = %+v, want note %d", got, LiveLoopsStopBase+4)
	}
	if got := l[1][0]; got != Note(LiveLoopsUtilityBase) {
		t.Errorf("first utility pad = %+v, want note %d", got, LiveLoopsUtilityBase)
	}
}

func TestLiveLoopsLeavesLayerSwitchKeysFree(t *testing.T) {
	l := LiveLoops()
	for i, pos := range SwitchKeys {
		if got := l[pos.Row][pos.Col]; got.Kind != KindNone {
			t.Errorf("switch key %d at %+v holds %+v; stamping layer switches would destroy a pad", i, pos, got)
		}
	}
}

func TestScaleTablesAreWellFormed(t *testing.T) {
	for name, iv := range Scales {
		if iv[0] != 0 {
			t.Errorf("%s: first interval is %d, want 0 (the root)", name, iv[0])
		}
		for i := 1; i < len(iv); i++ {
			if iv[i] <= iv[i-1] {
				t.Errorf("%s: intervals %v are not strictly rising", name, iv)
			}
		}
		if last := iv[len(iv)-1]; last >= 12 {
			t.Errorf("%s: last interval %d reaches the octave", name, last)
		}
	}
}

func TestPresetRejectsUnknownNames(t *testing.T) {
	if _, err := Preset("nope", DefaultPresetOptions()); err == nil {
		t.Error("unknown preset returned no error")
	}
	opts := DefaultPresetOptions()
	opts.Scale = "nope"
	if _, err := Preset("scale", opts); err == nil {
		t.Error("unknown scale returned no error")
	}
}

func TestEveryPresetNameBuilds(t *testing.T) {
	for _, name := range Presets {
		if _, err := Preset(name, DefaultPresetOptions()); err != nil {
			t.Errorf("Preset(%q): %v", name, err)
		}
	}
}
