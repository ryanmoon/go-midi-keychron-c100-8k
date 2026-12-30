// PURPOSE: c100midi command line: inspect a Keychron C100 8K running MIDI firmware and write note layouts to it.
// PURPOSE: Presets go to on-device layers, so the pad can switch layouts itself with no host software running.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"

	"go-midi-keyboard/layout"
	"go-midi-keyboard/via"
)

const usage = `c100midi - note layouts for a Keychron C100 8K running MIDI firmware

USAGE
  c100midi info                         show pad, firmware, protocol version, layer count
  c100midi read  [-layer N]             print what a layer holds right now
  c100midi write [flags] PRESET[,PRESET...]
                                        write presets to layers 0,1,2... in order

PRESETS
  drums       FingerDrum Labo layout (MIDI Fighter 64 bottom-left, Drum Rack pages)
  chromatic   semitones rising from the bottom-left pad
  scale       one scale across the board (see -root -scale -octave -step)
  push        Ableton Push's melodic grid (see -push-* flags). The bottom-left 8x8
              matches Push pad for pad; the outer pads extend the pattern
  liveloops   Logic Pro Live Loops grid: 8x8 cells, scene launch, track stop, utility

WRITE FLAGS
  -root C       scale root: C C# D Eb E F F# G Ab A Bb B     (default C)
  -scale NAME   %s
                                                                           (default major)
  -octave N     octave of the bottom-left pad, Logic naming (C3 = middle C) (default 1)
  -step N|oct   scale layout only: scale degrees per row up, or "oct"      (default 3)
  -push-layout  push only: 4ths | 3rds | sequent                           (default 4ths)
  -push-horizontal  push only: turn the grid 90 degrees (columns advance by the offset)
  -push-chromatic   push only: every semitone instead of folding to the scale
  -n            dry run: print the layouts and touch nothing

With several presets, pads at the top of the right-hand column become layer
switches on every layer, one per preset: the topmost selects layer 0, the next
layer 1, and so on.

Close Keychron Launcher before writing.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "c100midi: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) (err error) {
	// Asking a subcommand for help succeeds: its flag set has already printed it.
	defer func() {
		if errors.Is(err, flag.ErrHelp) {
			err = nil
		}
	}()
	if len(args) == 0 {
		return printUsage(out)
	}
	switch args[0] {
	case "info":
		return runInfo(ctx, out)
	case "read":
		return runRead(ctx, args[1:], out)
	case "write":
		return runWrite(ctx, args[1:], out)
	case "help", "-h", "-help", "--help":
		return printUsage(out)
	default:
		return fmt.Errorf("unknown command %q (try: info, read, write)", args[0])
	}
}

func printUsage(out io.Writer) error {
	_, err := fmt.Fprintf(out, usage, strings.Join(layout.ScaleNames(), " "))
	return err
}

// closeInto closes dev and reports the failure through err when nothing else already failed.
func closeInto(err *error, dev *via.Device) {
	if cerr := dev.Close(); cerr != nil && *err == nil {
		*err = cerr
	}
}

// midiLayersID is the top half of the version number the midi_layers keymap reports ("ML");
// the bottom half is its revision. The keymap's config.h declares the whole number.
const midiLayersID = 0x4D4C

// firmwareName describes the firmware behind a VIA firmware version.
func firmwareName(version uint32) string {
	if version>>16 == midiLayersID {
		return fmt.Sprintf("midi_layers revision %d", version&0xFFFF)
	}
	return fmt.Sprintf("unidentified (version %#08x)", version)
}

func runInfo(ctx context.Context, out io.Writer) (err error) {
	paths, err := via.Paths()
	if err != nil {
		return err
	}
	dev, err := via.Open()
	if err != nil {
		return err
	}
	defer closeInto(&err, dev)
	if _, err := fmt.Fprintf(out, "pads found: %d\n  %s\n", len(paths), strings.Join(paths, "\n  ")); err != nil {
		return err
	}
	firmware, err := dev.FirmwareVersion(ctx)
	if err != nil {
		return err
	}
	version, err := dev.ProtocolVersion(ctx)
	if err != nil {
		return err
	}
	layers, err := dev.LayerCount(ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "firmware: %s\nVIA protocol: %d\nlayers: %d\n", firmwareName(firmware), version, layers)
	return err
}

func runRead(ctx context.Context, args []string, out io.Writer) (err error) {
	fs := flag.NewFlagSet("read", flag.ContinueOnError)
	layer := fs.Int("layer", 0, "layer to read")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("read takes no arguments, got %q (use -layer N)", fs.Args())
	}
	dev, err := via.Open()
	if err != nil {
		return err
	}
	defer closeInto(&err, dev)
	kcs, err := dev.ReadLayer(ctx, *layer)
	if err != nil {
		return err
	}
	l, err := layout.FromKeycodes(kcs)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "layer %d:\n%s", *layer, l)
	return err
}

func runWrite(ctx context.Context, args []string, out io.Writer) (err error) {
	fs := flag.NewFlagSet("write", flag.ContinueOnError)
	def := layout.DefaultPresetOptions()
	rootName := fs.String("root", "C", "scale root note")
	scale := fs.String("scale", def.Scale, "scale name")
	octave := fs.Int("octave", def.Octave, "octave of the bottom-left pad")
	stepText := fs.String("step", strconv.Itoa(def.RowStep), `scale degrees per row, or "oct"`)
	pushLayout := fs.String("push-layout", string(def.PushLayout), "push row offset: 4ths, 3rds, sequent")
	pushHorizontal := fs.Bool("push-horizontal", false, "push: turn the grid 90 degrees")
	pushChromatic := fs.Bool("push-chromatic", false, "push: play every semitone")
	dryRun := fs.Bool("n", false, "print layouts without writing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("write needs exactly one argument: PRESET[,PRESET...]")
	}

	root, err := parseRoot(*rootName)
	if err != nil {
		return err
	}
	step, err := parseStep(*stepText)
	if err != nil {
		return err
	}
	opts := layout.PresetOptions{
		Root: root, Scale: *scale, Octave: *octave, RowStep: step,
		PushLayout: layout.PushLayout(*pushLayout), PushHorizontal: *pushHorizontal, PushChromatic: *pushChromatic,
	}

	layouts, err := buildLayers(strings.Split(fs.Arg(0), ","), opts)
	if err != nil {
		return err
	}
	if *dryRun {
		for i, l := range layouts {
			if _, err := fmt.Fprintf(out, "layer %d:\n%s\n", i, l); err != nil {
				return err
			}
		}
		return nil
	}

	dev, err := via.Open()
	if err != nil {
		return err
	}
	defer closeInto(&err, dev)
	for i, l := range layouts {
		written, err := dev.WriteLayer(ctx, i, l.Keycodes())
		if err != nil {
			return fmt.Errorf("layer %d: %w", i, err)
		}
		if _, err := fmt.Fprintf(out, "layer %d: wrote %d of %d keys, verified\n", i, written, layout.KeyCount); err != nil {
			return err
		}
	}
	return nil
}

// buildLayers turns preset names into one layout per layer, stamping layer switches when there
// is more than one layer.
func buildLayers(names []string, opts layout.PresetOptions) ([]layout.Layout, error) {
	layouts := make([]layout.Layout, 0, len(names))
	for _, name := range names {
		l, err := layout.Preset(strings.TrimSpace(name), opts)
		if err != nil {
			return nil, err
		}
		layouts = append(layouts, l)
	}
	if len(layouts) == 1 {
		return layouts, nil
	}
	for i := range layouts {
		stamped, err := layouts[i].WithLayerSwitches(len(layouts))
		if err != nil {
			return nil, fmt.Errorf("%d presets requested: %w", len(layouts), err)
		}
		layouts[i] = stamped
	}
	return layouts, nil
}

// pitchClasses maps note names to semitones above C.
var pitchClasses = map[string]int{
	"C": 0, "C#": 1, "Db": 1, "D": 2, "D#": 3, "Eb": 3, "E": 4, "F": 5,
	"F#": 6, "Gb": 6, "G": 7, "G#": 8, "Ab": 8, "A": 9, "A#": 10, "Bb": 10, "B": 11,
}

func parseRoot(s string) (int, error) {
	pc, ok := pitchClasses[s]
	if !ok {
		return 0, fmt.Errorf("unknown root %q (use a note name such as C, F#, Bb)", s)
	}
	return pc, nil
}

func parseStep(s string) (int, error) {
	if s == "oct" {
		return layout.OctaveStep, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, fmt.Errorf(`bad -step %q: use a whole number of 1 or more, or "oct"`, s)
	}
	return n, nil
}
