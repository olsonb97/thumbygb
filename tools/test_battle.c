// Build with core/pixels.c and profiles/yellow/*.c. No cartridge required.
#undef NDEBUG
#include <assert.h>
#include "../core/machine.c"
#include "layout.h"

static void expect(int x, int y, bool white) {
    yellow_battle_action();
    unsigned index = (y >> 3) * WIDTH + x, mask = 1u << (y & 7);
    assert(!!(g.lcd[index] & mask) == white);
    for (int i = 0; i < 2; ++i)
        assert(!!(g.shades[i][index] & mask) == white);
}

int main(void) {
    g.temporal = true;
    g.io = chip.hram_io;
    g.ram = chip.wram;
    g.vram = chip.vram;
    uint8_t row[160];
    memset(row, 0x20, sizeof row);
    for (unsigned y = 0; y < 96; ++y) {
        __gb_write(&chip, 0xff47, y == 60 ? 0x1b : 0xe4);
        line(&chip, row, y);
    }

    // A sprite at the left edge cannot change the palette of a distant contour.
    g.frame[63][9] = 3;
    expect(1, 20, false);
    g.frame[63][0] = 3;
    expect(1, 20, false);

    // Mask the HUD even if a white sprite shares its output pixel.
    T(9, 11) = 0x6f;
    T(18, 11) = 0x77;
    g.frame[56][97] = 0;
    g.frame[56][98] = 0x23;
    expect(39, 34, true);
    expect(39, 37, false); // Inverted HUD row 60, palette restored before display.

    // A narrow effect inside the compressed lane still crosses the HUD.
    g.frame[58][75] = 3;
    expect(35, 24, false);
    return 0;
}
