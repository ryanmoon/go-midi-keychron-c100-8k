// PURPOSE: Built-in layouts for the C100 8K: FingerDrum drums, chromatic, scales, and a Logic Live Loops grid.
// PURPOSE: Each preset is a pure function returning a Layout, so it can be tested without a pad attached.
package layout

import (
	"fmt"
	"slices"
	"sort"
)

// Live Loops note assignments. Logic maps controllers by Learn, so the numbers only need to be
// distinct and predictable: one note per cell, scene launcher, track stop, and utility key.
const (
	// LiveLoopsCellBase is the note of the top-left cell (scene 1, track 1). Cells count left to
	// right, then down, so cell (scene s, track t) is LiveLoopsCellBase + 8*s + t.
	LiveLoopsCellBase = 36
	// LiveLoopsSceneBase is the note of the scene-launch pad for scene 1; scene s is base + s.
	LiveLoopsSceneBase = 100
	// LiveLoopsStopBase is the note of the stop pad for track 1; track t is base + t.
	LiveLoopsStopBase = 110
	// LiveLoopsUtilityBase is the first of eight free-form utility notes (transport, key commands).
	LiveLoopsUtilityBase = 120

	liveLoopsSize = 8
	// liveLoopsGridTop is the row of the first scene; two rows above it hold stop and utility pads.
	liveLoopsGridTop = 2
)

// Presets lists the preset names Preset accepts, in display order.
var Presets = []string{"drums", "chromatic", "scale", "push", "liveloops"}

// drumNotes is the FingerDrum Labo layout, top row first. The bottom-left 8x8 follows the MIDI Fighter 64:
// each 4x4 block is 16 contiguous notes, one Ableton Drum Rack page (36-51 / 52-67 / 68-83 / 84-99).
// The two right-hand columns hold notes 16-35, and the two top rows hold notes 100-115.
var drumNotes = [Rows][Cols]int{
	{104, 105, 106, 107, 112, 113, 114, 115, 35, 33},
	{100, 101, 102, 103, 108, 109, 110, 111, 34, 32},
	{64, 65, 66, 67, 96, 97, 98, 99, 31, 27},
	{60, 61, 62, 63, 92, 93, 94, 95, 30, 26},
	{56, 57, 58, 59, 88, 89, 90, 91, 29, 25},
	{52, 53, 54, 55, 84, 85, 86, 87, 28, 24},
	{48, 49, 50, 51, 80, 81, 82, 83, 23, 19},
	{44, 45, 46, 47, 76, 77, 78, 79, 22, 18},
	{40, 41, 42, 43, 72, 73, 74, 75, 21, 17},
	{36, 37, 38, 39, 68, 69, 70, 71, 20, 16},
}

// Drums returns the FingerDrum Labo drum layout the MIDI firmware ships with.
func Drums() Layout {
	var l Layout
	for r := range Rows {
		for c := range Cols {
			l[r][c] = Note(drumNotes[r][c])
		}
	}
	return l
}

// Chromatic returns semitones rising from the bottom-left pad (note 24), left to right, then up.
func Chromatic() Layout {
	return fill(func(up, col int) int { return 24 + up*Cols + col })
}

// fill builds a layout from a note function of (rows above the bottom row, column). Notes outside
// 0..127 become empty pads.
func fill(note func(up, col int) int) Layout {
	var l Layout
	for r := range Rows {
		for c := range Cols {
			l[r][c] = noteOrNone(note(Rows-1-r, c))
		}
	}
	return l
}

// lowestNote returns the note of the bottom-left pad for a root pitch class and an octave in Logic
// naming (middle C is C3, note 60).
func lowestNote(root, octave int) (int, error) {
	if root < 0 || root > 11 {
		return 0, fmt.Errorf("layout: root %d out of range 0..11", root)
	}
	lowest := 12*(octave+2) + root
	if lowest < 0 || lowest > MaxNote {
		return 0, fmt.Errorf("layout: octave %d with root %d puts the lowest note at %d, outside 0..%d", octave, root, lowest, MaxNote)
	}
	return lowest, nil
}

// scaleNote returns the note `degree` scale steps above lowest, counting the scale's own notes.
func scaleNote(lowest int, intervals []int, degree int) int {
	return lowest + 12*(degree/len(intervals)) + intervals[degree%len(intervals)]
}

// Scales maps scale names to their semitone intervals from the root.
var Scales = map[string][]int{
	"major":      {0, 2, 4, 5, 7, 9, 11},
	"minor":      {0, 2, 3, 5, 7, 8, 10},
	"harmonic":   {0, 2, 3, 5, 7, 8, 11},
	"dorian":     {0, 2, 3, 5, 7, 9, 10},
	"mixolydian": {0, 2, 4, 5, 7, 9, 10},
	"majpent":    {0, 2, 4, 7, 9},
	"minpent":    {0, 3, 5, 7, 10},
	"blues":      {0, 3, 5, 6, 7, 10},

	// The rest of Push's common scales, so the push preset can offer the same choices.
	"lydian":       {0, 2, 4, 6, 7, 9, 11},
	"phrygian":     {0, 1, 3, 5, 7, 8, 10},
	"locrian":      {0, 1, 3, 5, 6, 8, 10},
	"melodicminor": {0, 2, 3, 5, 7, 9, 11},
	"wholetone":    {0, 2, 4, 6, 8, 10},
}

// ScaleNames returns the names in Scales, sorted.
func ScaleNames() []string {
	names := make([]string, 0, len(Scales))
	for name := range Scales {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// OctaveStep, passed as rowStep to Scale, makes each row one octave above the last, so the left
// column is always the root.
const OctaveStep = 0

// Scale lays one scale across the whole pad: moving right is the next scale degree, moving up
// jumps rowStep degrees. The same finger shape sounds the same anywhere on the board.
//
// root is the pitch class (0 = C). octave uses Logic's naming, where middle C is C3 (note 60), so
// the bottom-left pad is note 12*(octave+2)+root. Pads that would exceed MIDI note 127 are empty.
func Scale(root int, intervals []int, octave int, rowStep int) (Layout, error) {
	if len(intervals) == 0 {
		return Layout{}, fmt.Errorf("layout: scale has no intervals")
	}
	// A step beyond MaxNote empties every row but the bottom one, and a huge one overflows.
	if rowStep < 0 || rowStep > MaxNote {
		return Layout{}, fmt.Errorf("layout: row step %d out of range: 0 (one octave) to %d", rowStep, MaxNote)
	}
	lowest, err := lowestNote(root, octave)
	if err != nil {
		return Layout{}, err
	}
	step := rowStep
	if step == OctaveStep {
		step = len(intervals)
	}
	return fill(func(up, col int) int { return scaleNote(lowest, intervals, up*step+col) }), nil
}

// LiveLoops returns a Logic Pro Live Loops controller grid:
//
//	row 0       stop pad for each of 8 tracks (notes 110-117)
//	row 1       8 utility pads for transport and key commands (notes 120-127)
//	rows 2-9    8x8 cell grid, scene 1 at the top (notes 36-99)
//	column 8    scene launch pad beside each scene row (notes 100-107)
//
// Logic cannot pre-map notes to cells. Select a cell, press Cmd-L, hit its pad. The layout only
// keeps those assignments tidy.
func LiveLoops() Layout {
	var l Layout
	for t := range liveLoopsSize {
		l[0][t] = Note(LiveLoopsStopBase + t)
		l[1][t] = Note(LiveLoopsUtilityBase + t)
	}
	for s := range liveLoopsSize {
		row := liveLoopsGridTop + s
		for t := range liveLoopsSize {
			l[row][t] = Note(LiveLoopsCellBase + liveLoopsSize*s + t)
		}
		l[row][liveLoopsSize] = Note(LiveLoopsSceneBase + s)
	}
	return l
}

// PresetOptions carries the parameters of presets that take any.
type PresetOptions struct {
	// Root is the scale's pitch class, 0 (C) to 11 (B).
	Root int
	// Scale is a key of Scales.
	Scale string
	// Octave is the octave of the bottom-left pad, in Logic naming (middle C is C3).
	Octave int
	// RowStep is how many scale degrees each row up advances; OctaveStep means one octave.
	RowStep int
	// PushLayout is the push preset's row offset: Push4ths, Push3rds, or PushSequent.
	PushLayout PushLayout
	// PushHorizontal turns the push grid 90 degrees, as Push's Direction control does.
	PushHorizontal bool
	// PushChromatic plays every semitone instead of folding the grid to the scale.
	PushChromatic bool
}

// DefaultPresetOptions are the parameters used when none are given. They match Push's own startup
// state: C major, bottom-left pad C1, each row up a 4th (three scale degrees).
func DefaultPresetOptions() PresetOptions {
	return PresetOptions{Root: 0, Scale: "major", Octave: 1, RowStep: 3, PushLayout: Push4ths}
}

// Preset builds the named preset. opts affects "scale" and "push".
func Preset(name string, opts PresetOptions) (Layout, error) {
	switch name {
	case "drums":
		return Drums(), nil
	case "chromatic":
		return Chromatic(), nil
	case "liveloops":
		return LiveLoops(), nil
	case "scale":
		intervals, ok := Scales[opts.Scale]
		if !ok {
			return Layout{}, fmt.Errorf("layout: unknown scale %q (choose from %v)", opts.Scale, ScaleNames())
		}
		return Scale(opts.Root, intervals, opts.Octave, opts.RowStep)
	case "push":
		intervals, ok := Scales[opts.Scale]
		if !ok {
			return Layout{}, fmt.Errorf("layout: unknown scale %q (choose from %v)", opts.Scale, ScaleNames())
		}
		return Push(PushSpec{
			Root: opts.Root, Intervals: intervals, Octave: opts.Octave,
			Layout: opts.PushLayout, Horizontal: opts.PushHorizontal, Chromatic: opts.PushChromatic,
		})
	default:
		return Layout{}, fmt.Errorf("layout: unknown preset %q (choose from %v)", name, slices.Clone(Presets))
	}
}
