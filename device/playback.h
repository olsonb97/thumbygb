#pragma once
#include <stdint.h>

enum { PLAYBACK_LEAD = 300 };

// The APU emits a whole buffer every 70224 Game Boy cycles. Pick the
// adjacent PWM periods that straddle that exact rate.
static inline unsigned playback_period(unsigned hz, unsigned samples) {
    return (uint64_t)hz * 70224u / (4194304u * samples);
}

static inline uint16_t playback_wrap(unsigned period, unsigned queued) {
    // PWM counts from zero through wrap. Slow down by one tick when low.
    return queued < PLAYBACK_LEAD ? period : period - 1;
}

void playback_start(unsigned opts);
void playback_frame(void);
void playback_silence(void);
