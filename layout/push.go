// PURPOSE: Ableton Push's melodic pad grid (In Key and Chromatic; 4ths, 3rds, Sequent; vertical or horizontal).
// PURPOSE: The bottom-left 8x8 of the C100 matches Push pad for pad; the outer pads extend the same pattern.
package layout

import "fmt"

// PushLayout names Push's Layout encoder setting: how far each row up is from the row below.
type PushLayout string

const (
	// Push4ths: each row is a 4th higher. In Key that is 3 scale degrees, Chromatic 5 semitones.
	Push4ths PushLayout = "4ths"
	// Push3rds: each row is a 3rd higher. In Key that is 2 scale degrees, Chromatic 4 semitones.
	Push3rds PushLayout = "3rds"
	// PushSequent: rows continue the previous row's notes, so an 8-wide grid repeats nothing.
	// In Key that is 8 scale degrees, Chromatic 8 semitones.
	PushSequent PushLayout = "sequent"
)

// pushInKeyStep and pushChromaticStep are the row offsets in scale degrees and in semitones.
var (
	pushInKeyStep     = map[PushLayout]int{Push4ths: 3, Push3rds: 2, PushSequent: 8}
	pushChromaticStep = map[PushLayout]int{Push4ths: 5, Push3rds: 4, PushSequent: 8}
)

// PushLayouts lists the PushLayout values in display order.
var PushLayouts = []PushLayout{Push4ths, Push3rds, PushSequent}

// PushSpec chooses a Push grid.
type PushSpec struct {
	// Root is the key's pitch class, 0 (C) to 11 (B).
	Root int
	// Intervals are the scale's semitones from the root. Chromatic grids ignore them.
	Intervals []int
	// Octave is the octave of the bottom-left pad in Logic naming (middle C is C3). Push starts at 1.
	Octave int
	// Layout is the row offset.
	Layout PushLayout
	// Horizontal turns the grid 90 degrees: the offset runs along columns, and each row up is the
	// next note.
	Horizontal bool
	// Chromatic plays every semitone. Otherwise the grid is "folded" to the scale (Push's In Key).
	Chromatic bool
}

// Push returns Ableton Push's melodic grid. With Push's startup settings (C major, 4ths, vertical,
// In Key, octave 1) the bottom-left pad is C1, each pad right is the next scale degree and each row
// up is a 4th higher. Push's Fixed mode is not offered: the bottom-left pad is always the root.
//
// The 8x8 block in rows 2-9, columns 0-7 is Push's grid, pad for pad. The other pads continue the
// same pattern.
func Push(spec PushSpec) (Layout, error) {
	steps := pushInKeyStep
	if spec.Chromatic {
		steps = pushChromaticStep
	}
	step, ok := steps[spec.Layout]
	if !ok {
		return Layout{}, fmt.Errorf("layout: unknown push layout %q (choose from %v)", spec.Layout, PushLayouts)
	}
	if !spec.Chromatic && len(spec.Intervals) == 0 {
		return Layout{}, fmt.Errorf("layout: push In Key grid needs a scale")
	}
	lowest, err := lowestNote(spec.Root, spec.Octave)
	if err != nil {
		return Layout{}, err
	}
	return fill(func(up, col int) int {
		along, across := col, up // Push's default: columns advance by one, rows by step
		if spec.Horizontal {
			along, across = up, col
		}
		units := along + across*step
		if spec.Chromatic {
			return lowest + units
		}
		return scaleNote(lowest, spec.Intervals, units)
	}), nil
}
