#include "machine.h"

static unsigned last_hold;

static void frame(unsigned pad) {
    tick(pad);
#if ENABLE_SOUND
    if (!g.fault)
        machine_audio_frame(NULL);
#endif
}

// Advance by guest frames, including presentation holds.
int run(int n, int pad) {
    if (n < 0)
        return -1;
    while (n-- && !g.fault) {
        last_hold = 0;
        frame(pad);
        while (g.hold_ticks && !g.fault) {
            // A draft can accidentally request another hold on every redraw.
            if (last_hold == UINT16_MAX)
                return -2;
            last_hold++;
            frame(0);
        }
    }
    return g.fault;
}

uint8_t *peek(int n) {
    uint8_t *p[] = {g.ram, g.vram, g.io, g.oam, g.save, &g.frame[0][0], g.lcd};
    return (unsigned)n < sizeof(p) / sizeof(*p) ? p[n] : NULL;
}

unsigned info(int i) {
    unsigned a[] = {g.frames, g.pc, g.sp,   g.bank,       g.drawn,      g.dirty,
                    g.stamp,  0,    g.view, g.hold_ticks, g.scene_start, last_hold};
    if (i == 7)
        return valid_save(g.save);
    return (unsigned)i < sizeof(a) / sizeof(*a) ? a[i] : 0;
}
