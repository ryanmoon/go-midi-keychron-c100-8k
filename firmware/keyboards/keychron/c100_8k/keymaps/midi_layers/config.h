#pragma once

/* Advanced MIDI adds handling for QMK's MI_* keycodes. The pads send their notes with
 * midi_send_noteon/noteoff and do not depend on it. */
#define MIDI_ADVANCED

/* Do NOT override DEBOUNCE here. Keychron uses its own debounce implementation
 * (keyboards/keychron/common/debounce/) tuned around the board's value of 30;
 * forcing it to 5 stopped key presses registering at all. */
