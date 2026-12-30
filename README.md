# GO-MIDI-KEYBOARD

PURE-GO NOTE LAYOUTS FOR A KEYCHRON C100 8K RUNNING MIDI FIRMWARE.

- Writes layouts straight to the pad over VIA raw HID. Nothing runs on the host afterwards.
- Pure Go. `CGO_ENABLED=0`. On macOS it reaches IOKit through `purego`.
- Layouts live in the pad's on-device layers, so the pad switches between them by itself.

## PREREQUISITES

- C100 8K flashed with the FingerDrum Labo MIDI firmware: https://murakamirikiya.com/c100/
- Keychron Launcher and the FingerDrum layout editor CLOSED. They share the same HID interface.

## USAGE

```bash
make go-binaries-build            # vet + lint + test + build into build/

build/c100midi info               # pad, firmware, VIA protocol version, layer count
build/c100midi read -layer 0      # print what a layer holds right now

# ALWAYS PREVIEW FIRST: -n prints the layouts and touches nothing
build/c100midi write -n drums,liveloops

# WRITE TWO LAYERS: layer 0 = drums, layer 1 = Live Loops
build/c100midi write drums,liveloops

# SCALE LAYOUT: D dorian, bottom-left pad at D1, one octave per row
build/c100midi write -root D -scale dorian -octave 1 -step oct scale

# ABLETON PUSH GRID: rooted on D, thirds, every semitone (no scale: every note is there)
build/c100midi write -root D -push-layout 3rds -push-chromatic push
```

Writes verify themselves: each layer is read back and compared. Only keys that differ are
written, which spares the pad's EEPROM.

## PRESETS

| Preset      | What it is                                                                  |
| ----------- | --------------------------------------------------------------------------- |
| `drums`     | FingerDrum Labo layout. Bottom-left 8x8 = MF64, 4x4 = Drum Rack page.      |
| `chromatic` | Semitones from the bottom-left pad (note 24), rising left to right, then up |
| `scale`     | One scale across the board. Same finger shape sounds the same everywhere.   |
| `push`      | Ableton Push's melodic grid (below).                                        |
| `liveloops` | Logic Pro Live Loops grid (below).                                          |

Octaves use Logic naming: middle C is C3 (note 60), C1 is note 36.

## ABLETON PUSH

The pad cannot pass as a Push: Live's Push support talks to real Push hardware. What you get is
Push's NOTE LAYOUTS, so the muscle memory carries over. In Live the pad is a plain MIDI controller.

MELODIC: `push` reproduces Push's grid. The 8x8 block in rows 2-9, columns 0-7 is Push pad for
pad. The other pads extend the pattern.

```bash
build/c100midi write push        # Push's startup state: C major, C1 bottom-left, rows a 4th apart
```

| Push control | Flag                    | Meaning                                              |
| ------------ | ----------------------- | ---------------------------------------------------- |
| Key / Scale  | `-root`, `-scale`       | Bottom-left pad is the root (Push with Fixed OFF)    |
| Octave       | `-octave`               | Octave of the bottom-left pad; Push starts at 1      |
| Layout       | `-push-layout`          | `4ths` (default), `3rds`, `sequent`                  |
| Direction    | `-push-horizontal`      | Turn the grid 90 degrees                             |
| In Key / Chromatic | `-push-chromatic` | Every semitone instead of folding to the scale       |

Row offset per layout: 4ths = 3 scale degrees (5 semitones chromatic), 3rds = 2 degrees (4
semitones), sequent = 8 degrees (8 semitones). Not offered: Push's Fixed mode.

`-push-layout sequent` In Key spans about nine octaves across the 8x8 and more than eleven across
the whole pad, so from octave 1 the top rows pass note 127 and stay empty. `-octave -1` brings the
whole 8x8 back; some outer pads stay empty.

DRUMS: Push's 64-pad drum layout is four 4x4 quadrants starting on C1, E2, G#3 and C5, notes 36,
52, 68, 84. That is the `drums` preset's bottom-left 8x8.

## ON-DEVICE LAYERS

```bash
build/c100midi write drums,liveloops,scale
```

- Preset N goes to layer N. The pad stores four layers.
- Pads at the top of the right-hand column become layer switches on EVERY layer, one per preset:
  topmost = layer 0, next = layer 1, and so on. They replace whatever preset note was there.
- A single preset gets no switches.
- Empty pads (`--`) are KC_NO: silent. Layers you never wrote are KC_TRNS (`TRNS`): they
  fall through to layer 0.

## LOGIC PRO LIVE LOOPS

```
row 0       stop pad per track          notes 110-117
row 1       utility pads                notes 120-127   (transport, key commands)
rows 2-9    8x8 cell grid, scene 1 top  notes  36-99    (+8 per scene, +1 per track)
column 8    scene launch per row        notes 100-107
```

LOGIC CANNOT PRE-MAP NOTES TO CELLS. Only the Novation Launchpad gets an automatic profile.

```
1. Click a cell                 2. Cmd-L                 3. Press its pad
```

Scene launchers: same drill. Transport and other commands: Logic > Key Commands > Edit
Assignments (Option-K) > Learn New Assignment. The layout keeps those assignments tidy. It
does not remove the learning.

## MAINSTAGE

MainStage splits by key range, set per channel strip (Layer Editor: Low Key / High Key). The
`drums` layout already fits that:

| Pads                  | Notes   | Use                                       |
| --------------------- | ------- | ----------------------------------------- |
| Bottom-left 8x8       | 36-99   | One instrument per 4x4: 36-51, 52-67, ... |
| Top two rows          | 100-115 | Extra instruments or one-shots            |
| Two right columns     | 16-35   | Controls: patch next/prev, panic          |

Keep control notes OUTSIDE every instrument's key range, or they will also play sound. The
firmware is fixed to MIDI channel 1.

## FIRMWARE: LAYER INDICATOR

The pad cannot tell the host which layer is active, so the pad shows it itself. `firmware/` holds
a QMK keymap, `midi_layers`: FingerDrum's `midi` keymap plus an indicator on the
TOP-RIGHT pad. Once two or more presets are written, that pad is also the switch to layer 0.

```
layer change -> N white flashes (N = layer number from 1) -> solid layer colour

  layer 1   1 flash    green
  layer 2   2 flashes  red
  layer 3   3 flashes  blue
  layer 4   4 flashes  yellow
```

Flash count and colour are separate cues; either one identifies the layer. Brightness follows the
RGB brightness setting. RGB must be ON: the indicator is drawn by the RGB matrix.

`c100midi info` names the firmware on the pad: `midi_layers revision N`, or `unidentified` for
anything that does not set an ID, including FingerDrum's builds and `midi_layers` builds without
`VIA_FIRMWARE_VERSION` in `config.h`.

```bash
make firmware-logic-test          # host unit tests for the flash timing; no QMK needed
make firmware-binary-build        # builds build/c100_8k_midi_layers.bin (needs QMK_HOME)
```

BUILD ENVIRONMENT (macOS), no `sudo`, no third-party Homebrew tap:

```bash
pipx install qmk                                  # QMK CLI from PyPI
brew install dfu-util
git clone --branch 2025q3 --depth 1 https://github.com/Keychron/qmk_firmware.git ~/qmk_keychron
git -C ~/qmk_keychron submodule update --init --recursive --depth 1
# Homebrew's arm-none-eabi-gcc ships NO C library (stdlib.h missing). Use Arm's tarball instead,
# verify its published SHA-256, unpack it, and put its bin/ first on PATH:
#   https://developer.arm.com/downloads/-/arm-gnu-toolchain-downloads   (13.3.rel1 works)
```

FLASHING WIPES THE PAD'S LAYOUTS. Write them again afterwards.

```bash
# 1. Unplug the pad. Hold the TOP-LEFT key. Plug in. Release after ~3 seconds.
dfu-util -d 2e3c:df11 -a 0 -s 0x08000000:leave -D build/c100_8k_midi_layers.bin
# 2. Replug, then restore the layers:
build/c100midi write drums,push,liveloops
```

`-d 2e3c:df11` is mandatory: it keeps `dfu-util` away from other DFU devices. Flashing can be
repeated at will; the bootloader lives in a protected region. To return to stock, flash FingerDrum's
`c100_8k_STOCK.bin`.

STATUS: flashed onto a real pad; VIA reads and writes work on it. Compiles and links; the hooks are
confirmed present and called (symbol check). Layer 0 shows solid green and a layer switch works on the pad. The keymap is derived from FingerDrum Labo's GPL-2.0 firmware; `firmware/LICENSE`
applies to it.

## DEVELOPMENT

```bash
make help                  # list targets
make go-tests-run          # unit tests, no hardware
```

```
layout/   pure data: Layout, keycode encoding, presets
via/      VIA raw-HID client; Transport interface; pure-Go HID backend
cmd/c100midi/   CLI
```

PROTOCOL. VERIFIED on a real pad: protocol version (12), layer count (4), keymap reads and writes
(written layers read back identical), note keycodes, and the layer-switch keycode (`QK_TO`) switching
layers on the pad.

- HID interface: VID `0x3434`, PID `0x042C`, usage page `0xFF60`, usage `0x61`. 32-byte reports.
- Read keymap: `[0x12, offHi, offLo, n<=28]` -> reply data at `[4:4+n]`. Big-endian u16 per key,
  row-major, 200 bytes per layer.
- Write one key: `[0x05, layer, row, col, kcHi, kcLo]`.
- Pad keycode: `0x7E40 + note`. Layer switch: `0x5200 + layer` (QMK `QK_TO`; confirmed on this
  firmware).
- The raw interface is shared. Keychron's tools send commands `0xA0` and up on it, and on macOS
  every client sees every report. The transport skips reports for other commands.
- The `via` package exposes keymap commands only. No bootloader jump, no EEPROM reset.
