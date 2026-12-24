#include "machine.h"

// Advance by guest frames, including presentation holds.
int run(int n, int pad) {
    while (n-- && !g.fault) {
        tick(pad);
        while (g.hold_ticks)
            tick(0);
    }
    return g.fault;
}

uint8_t *peek(int n) {
    uint8_t *p[] = {g.ram, g.vram, g.io, g.oam, g.save, &g.frame[0][0], g.lcd};
    return (unsigned)n < sizeof(p) / sizeof(*p) ? p[n] : NULL;
}

unsigned info(int i) {
    unsigned a[] = {g.frames, g.pc, g.sp,   g.bank,       g.drawn,      g.dirty,
                    g.stamp,  0,    g.view, g.hold_ticks, g.scene_start};
    if (i == 7)
        return valid_save(g.save);
    return (unsigned)i < sizeof(a) / sizeof(*a) ? a[i] : 0;
}
