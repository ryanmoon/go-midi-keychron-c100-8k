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

build/c100midi info               # pad, VIA protocol version, layer count
build/c100midi read -layer 0      # print what a layer holds right now

# ALWAYS PREVIEW FIRST: -n prints the layouts and touches nothing
build/c100midi write -n drums,liveloops

# WRITE TWO LAYERS: layer 0 = drums, layer 1 = Live Loops
build/c100midi write drums,liveloops

# SCALE LAYOUT: D dorian, bottom-left pad at D1, one octave per row
build/c100midi write -root D -scale dorian -octave 1 -step oct scale
```

Writes verify themselves: each layer is read back and compared. Only keys that differ are
written, which spares the pad's EEPROM.

## PRESETS

| Preset      | What it is                                                                  |
| ----------- | --------------------------------------------------------------------------- |
| `drums`     | FingerDrum Labo layout. Centre 8x8 = MIDI Fighter 64, 4x4 = Drum Rack page. |
| `chromatic` | Semitones from the bottom-left pad (note 24), rising left to right, then up |
| `scale`     | One scale across the board. Same finger shape sounds the same everywhere.   |
| `liveloops` | Logic Pro Live Loops grid (below).                                          |

Octaves use Logic naming: middle C is C3 (note 60), C1 is note 36.

## ON-DEVICE LAYERS

```bash
build/c100midi write drums,liveloops,scale
```

- Preset N goes to layer N. The pad stores four layers.
- The top four pads of the right-hand column become layer switches on EVERY layer:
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
| Centre 8x8, 4 blocks  | 36-99   | One instrument per 4x4: 36-51, 52-67, ... |
| Top two rows          | 100-115 | Extra instruments or one-shots            |
| Two outer columns     | 16-35   | Controls: patch next/prev, panic          |

Keep control notes OUTSIDE every instrument's key range, or they will also play sound. The
firmware is fixed to MIDI channel 1.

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

PROTOCOL. VERIFIED on a real pad: protocol version (12), layer count (4), keymap reads, note
keycodes. NOT YET VERIFIED on hardware: writes, and the layer-switch keycode.

- HID interface: VID `0x3434`, PID `0x042C`, usage page `0xFF60`, usage `0x61`. 32-byte reports.
- Read keymap: `[0x12, offHi, offLo, n<=28]` -> reply data at `[4:4+n]`. Big-endian u16 per key,
  row-major, 200 bytes per layer.
- Write one key: `[0x05, layer, row, col, kcHi, kcLo]`.
- Pad keycode: `0x7E40 + note`. Layer switch: `0x5200 + layer` (QMK `QK_TO`, from QMK's
  keycode table, not yet confirmed on this firmware).
- The raw interface is shared. Keychron's tools send commands `0xA0` and up on it, and on macOS
  every client sees every report. The transport skips reports for other commands.
- The `via` package exposes keymap commands only. No bootloader jump, no EEPROM reset.
