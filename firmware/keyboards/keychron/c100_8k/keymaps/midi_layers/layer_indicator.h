/* Layer indicator timing: how many white flashes a layer gets and what the LED shows when.
 *
 * Plain C with no QMK dependencies, so firmware/test/layer_indicator_test.c can check it on the host.
 *
 * On a layer change the LED flashes white N times, where N is the layer number counted from 1,
 * then holds that layer's colour. Counting flashes and reading the colour are separate cues, so
 * either one alone identifies the layer.
 *
 *   layer 1  (index 0)  1 flash   green
 *   layer 2  (index 1)  2 flashes red
 *   layer 3  (index 2)  3 flashes blue
 *   layer 4  (index 3)  4 flashes yellow
 *
 * Timeline for N flashes, with STEP = LAYER_INDICATOR_STEP_MS:
 *
 *   flash | dark | flash | dark | ... | steady colour
 *   STEP    STEP   STEP    STEP         (forever)
 */
#pragma once

#include <stdint.h>

/* Length of each flash and each gap between flashes. */
#define LAYER_INDICATOR_STEP_MS 120

/* Flash count is capped so a high layer number cannot blink for seconds. */
#define LAYER_INDICATOR_MAX_FLASHES 8

typedef enum {
    LAYER_INDICATOR_FLASH,  /* show white */
    LAYER_INDICATOR_DARK,   /* show nothing */
    LAYER_INDICATOR_STEADY, /* show the layer's colour */
} layer_indicator_phase_t;

/* Flashes for a layer index: the layer number counted from 1, capped. */
static inline uint8_t layer_indicator_flashes(uint8_t layer) {
    uint16_t flashes = (uint16_t)layer + 1u; /* widen first: layer 255 + 1 must not wrap to 0 */
    return flashes > LAYER_INDICATOR_MAX_FLASHES ? LAYER_INDICATOR_MAX_FLASHES : (uint8_t)flashes;
}

/* What the LED shows `elapsed_ms` after a layer change that called for `flashes` flashes. */
static inline layer_indicator_phase_t layer_indicator_phase(uint16_t elapsed_ms, uint8_t flashes) {
    uint32_t flashing_ms = (uint32_t)flashes * 2u * LAYER_INDICATOR_STEP_MS;
    if (elapsed_ms >= flashing_ms) {
        return LAYER_INDICATOR_STEADY;
    }
    return ((elapsed_ms / LAYER_INDICATOR_STEP_MS) % 2u == 0u) ? LAYER_INDICATOR_FLASH : LAYER_INDICATOR_DARK;
}

/* Scale one 0..255 colour channel by a 0..255 brightness. */
static inline uint8_t layer_indicator_scale(uint8_t channel, uint8_t brightness) {
    return (uint8_t)(((uint16_t)channel * brightness) / 255u);
}
