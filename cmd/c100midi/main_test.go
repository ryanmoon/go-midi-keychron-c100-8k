// PURPOSE: Tests for c100midi argument parsing, layer building, and the hardware-free dry-run path.
// PURPOSE: Everything here runs without a pad attached.
package main

import (
	"bytes"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"go-midi-keyboard/layout"
)

func TestParseRoot(t *testing.T) {
	good := map[string]int{"C": 0, "C#": 1, "Db": 1, "F#": 6, "Bb": 10, "B": 11}
	for name, want := range good {
		if got, err := parseRoot(name); err != nil || got != want {
			t.Errorf("parseRoot(%q) = %d, %v; want %d, nil", name, got, err, want)
		}
	}
	for _, bad := range []string{"", "H", "c", "C##", "Cb"} {
		if _, err := parseRoot(bad); err == nil {
			t.Errorf("parseRoot(%q) returned no error", bad)
		}
	}
}

func TestParseStep(t *testing.T) {
	if got, err := parseStep("oct"); err != nil || got != layout.OctaveStep {
		t.Errorf(`parseStep("oct") = %d, %v`, got, err)
	}
	if got, err := parseStep("3"); err != nil || got != 3 {
		t.Errorf(`parseStep("3") = %d, %v`, got, err)
	}
	for _, bad := range []string{"", "0", "-1", "x", "2.5"} {
		if _, err := parseStep(bad); err == nil {
			t.Errorf("parseStep(%q) returned no error", bad)
		}
	}
}

func TestBuildLayersSingleHasNoSwitches(t *testing.T) {
	ls, err := buildLayers([]string{"drums"}, layout.DefaultPresetOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 1 || ls[0] != layout.Drums() {
		t.Error("a single preset must be written unmodified")
	}
}

func TestBuildLayersStampsSwitchesOnEveryLayer(t *testing.T) {
	ls, err := buildLayers([]string{"drums", "liveloops", "chromatic"}, layout.DefaultPresetOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 3 {
		t.Fatalf("got %d layers, want 3", len(ls))
	}
	for i, l := range ls {
		for want, pos := range layout.SwitchKeys[:3] {
			if got := l[pos.Row][pos.Col]; got != layout.ToLayer(want) {
				t.Errorf("layer %d switch %d = %+v, want switch to layer %d", i, want, got, want)
			}
		}
	}
}

func TestBuildLayersRejectsBadInput(t *testing.T) {
	opts := layout.DefaultPresetOptions()
	if _, err := buildLayers([]string{"drums", "nope"}, opts); err == nil {
		t.Error("unknown preset returned no error")
	}
	tooMany := []string{"drums", "drums", "drums", "drums", "drums"}
	if _, err := buildLayers(tooMany, opts); err == nil {
		t.Error("more layers than switch keys returned no error")
	}
}

func TestDryRunPrintsEachLayerAndTouchesNoHardware(t *testing.T) {
	var out bytes.Buffer
	err := run(t.Context(), []string{"write", "-n", "-scale", "major", "-root", "D", "scale,liveloops"}, &out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"layer 0:", "layer 1:", " L0", " L1"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry-run output missing %q:\n%s", want, out.String())
		}
	}
}

func TestRunRejectsBadCommandsAndArgs(t *testing.T) {
	cases := [][]string{
		{"frobnicate"},
		{"write", "-n"},
		{"write", "-n", "drums", "extra"},
		{"write", "-n", "-root", "H", "scale"},
		{"write", "-n", "-step", "0", "scale"},
		{"write", "-n", "-scale", "nope", "scale"},
		{"write", "-n", "-push-layout", "5ths", "push"},
	}
	for _, args := range cases {
		if err := run(t.Context(), args, &bytes.Buffer{}); err == nil {
			t.Errorf("run(%v) returned no error", args)
		}
	}
}

func TestReadRejectsPositionalArgs(t *testing.T) {
	err := run(t.Context(), []string{"read", "2"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "-layer") {
		t.Errorf("run(read 2) = %v, want an error pointing at -layer", err)
	}
}

func TestSubcommandHelpIsNotAFailure(t *testing.T) {
	for _, cmd := range []string{"read", "write"} {
		if err := run(t.Context(), []string{cmd, "-h"}, &bytes.Buffer{}); err != nil {
			t.Errorf("run(%s -h) = %v, want nil", cmd, err)
		}
	}
}

func TestNoArgsPrintsUsage(t *testing.T) {
	var out bytes.Buffer
	if err := run(t.Context(), nil, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "USAGE") || !strings.Contains(out.String(), "minpent") {
		t.Errorf("usage missing expected sections:\n%s", out.String())
	}
}

func TestDryRunPushHonorsItsFlags(t *testing.T) {
	dryRun := func(t *testing.T, flags ...string) string {
		t.Helper()
		var out bytes.Buffer
		args := append(append([]string{"write", "-n"}, flags...), "push")
		if err := run(t.Context(), args, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	def := dryRun(t)
	// Push's startup grid ends its bottom row with 36 38 40 41 43 45 47 48 50 52 (C major from C1).
	if !strings.Contains(def, "  36   38   40   41   43   45   47   48   50   52") {
		t.Errorf("default push grid missing the C major bottom row:\n%s", def)
	}
	for _, flags := range [][]string{{"-push-horizontal"}, {"-push-chromatic"}, {"-push-layout", "3rds"}} {
		if dryRun(t, flags...) == def {
			t.Errorf("%v changed nothing", flags)
		}
	}
}

func TestFirmwareName(t *testing.T) {
	cases := map[uint32]string{
		0x4D4C0001: "midi_layers revision 1",
		0x4D4C0012: "midi_layers revision 18",
		0x00000000: "unidentified (version 0x00000000)",
		0x12340001: "unidentified (version 0x12340001)",
	}
	for version, want := range cases {
		if got := firmwareName(version); got != want {
			t.Errorf("firmwareName(%#08x) = %q, want %q", version, got, want)
		}
	}
}

// The ID is declared twice, in C and in Go. This catches them drifting apart.
func TestFirmwareNameRecognisesTheKeymapsID(t *testing.T) {
	config, err := os.ReadFile("../../firmware/keyboards/keychron/c100_8k/keymaps/midi_layers/config.h")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^#define VIA_FIRMWARE_VERSION (0x[0-9A-Fa-f]{8})$`).FindSubmatch(config)
	if match == nil {
		t.Fatal("config.h does not define VIA_FIRMWARE_VERSION as an 8-digit hex number")
	}
	version, err := strconv.ParseUint(string(match[1]), 0, 32)
	if err != nil {
		t.Fatal(err)
	}
	if got := firmwareName(uint32(version)); !strings.HasPrefix(got, "midi_layers ") {
		t.Errorf("firmwareName(%#08x) = %q, want a midi_layers build", version, got)
	}
}
