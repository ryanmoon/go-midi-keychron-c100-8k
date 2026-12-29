/* Host-side tests for the layer indicator timing in layer_indicator.h.
 * Build and run with: make firmware-logic-test
 */
#include <stdio.h>
#include <stdint.h>

#include "layer_indicator.h"

static int failures;

#define CHECK(cond, ...)                                  \
    do {                                                  \
        if (!(cond)) {                                    \
            failures++;                                   \
            printf("FAIL line %d: ", __LINE__);           \
            printf(__VA_ARGS__);                          \
            printf("\n");                                 \
        }                                                 \
    } while (0)

static const char *name(layer_indicator_phase_t p) {
    switch (p) {
        case LAYER_INDICATOR_FLASH:
            return "FLASH";
        case LAYER_INDICATOR_DARK:
            return "DARK";
        default:
            return "STEADY";
    }
}

static void expect(uint16_t ms, uint8_t flashes, layer_indicator_phase_t want) {
    layer_indicator_phase_t got = layer_indicator_phase(ms, flashes);
    CHECK(got == want, "phase(%u ms, %u flashes) = %s, want %s", ms, flashes, name(got), name(want));
}

/* Count how many separate flashes a layer shows before it settles. */
static int count_flashes(uint8_t flashes) {
    int count = 0;
    layer_indicator_phase_t prev = LAYER_INDICATOR_DARK;
    for (uint16_t ms = 0; ms < 5000; ms++) {
        layer_indicator_phase_t p = layer_indicator_phase(ms, flashes);
        if (p == LAYER_INDICATOR_FLASH && prev != LAYER_INDICATOR_FLASH) {
            count++;
        }
        prev = p;
    }
    return count;
}

int main(void) {
    /* Flash counts are the layer number counted from 1, capped. */
    CHECK(layer_indicator_flashes(0) == 1, "layer index 0 -> %u flashes", layer_indicator_flashes(0));
    CHECK(layer_indicator_flashes(3) == 4, "layer index 3 -> %u flashes", layer_indicator_flashes(3));
    CHECK(layer_indicator_flashes(7) == 8, "layer index 7 -> %u flashes", layer_indicator_flashes(7));
    CHECK(layer_indicator_flashes(31) == LAYER_INDICATOR_MAX_FLASHES, "layer index 31 is not capped");
    CHECK(layer_indicator_flashes(255) == LAYER_INDICATOR_MAX_FLASHES, "layer index 255 overflowed");

    /* One flash: flash, dark, then steady. */
    expect(0, 1, LAYER_INDICATOR_FLASH);
    expect(LAYER_INDICATOR_STEP_MS - 1, 1, LAYER_INDICATOR_FLASH);
    expect(LAYER_INDICATOR_STEP_MS, 1, LAYER_INDICATOR_DARK);
    expect(2 * LAYER_INDICATOR_STEP_MS - 1, 1, LAYER_INDICATOR_DARK);
    expect(2 * LAYER_INDICATOR_STEP_MS, 1, LAYER_INDICATOR_STEADY);

    /* Three flashes: the pattern repeats, and only settles after the third gap. */
    expect(2 * LAYER_INDICATOR_STEP_MS, 3, LAYER_INDICATOR_FLASH);
    expect(3 * LAYER_INDICATOR_STEP_MS, 3, LAYER_INDICATOR_DARK);
    expect(4 * LAYER_INDICATOR_STEP_MS, 3, LAYER_INDICATOR_FLASH);
    expect(5 * LAYER_INDICATOR_STEP_MS, 3, LAYER_INDICATOR_DARK);
    expect(6 * LAYER_INDICATOR_STEP_MS - 1, 3, LAYER_INDICATOR_DARK);
    expect(6 * LAYER_INDICATOR_STEP_MS, 3, LAYER_INDICATOR_STEADY);

    /* Zero flashes means no animation at all. */
    expect(0, 0, LAYER_INDICATOR_STEADY);

    /* The largest elapsed value must still read as steady, not wrap into a flash. */
    expect(UINT16_MAX, 1, LAYER_INDICATOR_STEADY);
    expect(UINT16_MAX, LAYER_INDICATOR_MAX_FLASHES, LAYER_INDICATOR_STEADY);

    /* Each layer shows exactly as many distinct flashes as its number. */
    for (uint8_t layer = 0; layer < 4; layer++) {
        int got = count_flashes(layer_indicator_flashes(layer));
        CHECK(got == layer + 1, "layer index %u shows %d flashes, want %d", layer, got, layer + 1);
    }

    /* Colour scaling: full brightness keeps the channel, zero blanks it, nothing overflows. */
    CHECK(layer_indicator_scale(255, 255) == 255, "full scale lost brightness");
    CHECK(layer_indicator_scale(255, 0) == 0, "zero brightness not dark");
    CHECK(layer_indicator_scale(0, 255) == 0, "zero channel lit");
    CHECK(layer_indicator_scale(200, 128) == 100, "half scale = %u", layer_indicator_scale(200, 128));

    if (failures == 0) {
        printf("layer_indicator: all checks passed\n");
        return 0;
    }
    printf("layer_indicator: %d check(s) failed\n", failures);
    return 1;
}
