#include "machine.h"

// Allow small differences in button timing. Never retroactively turn a held
// single button into a chord. A Select event must not also trigger Start.
static enum { IDLE, WAIT, SINGLE, BOTH, DRAIN } state;

static unsigned pending, pulse, frames;
static uint32_t since;

unsigned chord(unsigned raw, uint32_t ms) {
    unsigned ab = raw & 3, out = raw & 0xf0;
    switch (state) {
        case IDLE:
            if (ab) {
                since = ms;
                pending = ab;
                state = ab == 3 ? BOTH : WAIT;
            }
            break;
        case WAIT:
            if (ab == 3 && ms - since <= 48) {
                since = ms;
                state = BOTH;
            } else if (ab != 3 && ab != pending) {
                out |= pending;
                pending = ab;
                since = ms;
                state = ab ? WAIT : IDLE;
            } else if (ms - since >= 36) {
                // A late second button must not restart the chord window.
                state = SINGLE;
                out |= ab;
            }
            break;
        case SINGLE:
            out |= ab;
            if (!ab)
                state = IDLE;
            break;
        case BOTH:
            if (ab != 3) {
                out |= START;
                state = ab ? DRAIN : IDLE;
            } else if (ms - since >= 460) {
                out |= SEL;
                state = DRAIN;
            }
            break;
        case DRAIN:
            if (!ab)
                state = IDLE;
            break;
    }
    // Some menus only sample the joypad every second emulated frame.
    if (out & (START | SEL)) {
        pulse = out & (START | SEL);
        frames = 3;
    }
    if (frames) {
        out |= pulse;
        frames--;
    }
    return out;
}
