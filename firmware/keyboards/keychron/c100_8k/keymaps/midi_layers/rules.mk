# MIDI plus VIA, so Keychron Launcher and c100midi can still edit the keymap.
# Leave everything else alone:
#   NKRO_ENABLE = no   -> Keychron's code stops compiling
#   overriding DEBOUNCE -> builds and flashes, but no key press registers
MIDI_ENABLE = yes
VIA_ENABLE = yes
