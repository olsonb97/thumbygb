// cc -O2 -DMINIGB_APU_AUDIO_FORMAT_S16SYS=1 -DAUDIO_SAMPLE_RATE=11946 -Ivendor tools/test_audio.c vendor/minigb_apu.c -o build/test_audio
#undef NDEBUG
#include <assert.h>
#include <string.h>
#include "minigb_apu.h"
#include "../device/playback.h"

static void check_playback_clock(unsigned hz) {
    unsigned period = playback_period(hz, AUDIO_SAMPLES);
    unsigned queued = PLAYBACK_LEAD;
    uint64_t remaining = 0;
    // Model nine hours of PWM consumption at the guest frame cadence.
    for (unsigned frame = 0; frame < 2000000; ++frame) {
        uint64_t cost = (playback_wrap(period, queued) + 1ull) * 4194304u;
        remaining += (uint64_t)hz * 70224u;
        queued += AUDIO_SAMPLES;
        queued -= remaining / cost;
        remaining %= cost;
        assert(queued >= PLAYBACK_LEAD - 1 && queued <= PLAYBACK_LEAD + 1);
    }
}

int main(void) {
    check_playback_clock(125000000);
    check_playback_clock(133000000);
    struct minigb_apu_ctx audible, muted;
    audio_sample_t samples[AUDIO_SAMPLES_TOTAL];
    minigb_apu_audio_init(&audible);
    assert(minigb_apu_audio_read(&audible, 0xff24) == 0x77);
    assert(minigb_apu_audio_read(&audible, 0xff25) == 0xf3);
    // Length counters expire at different times, including a silent wave channel.
    const uint16_t writes[][2] = {
        {0xff11, 63}, {0xff12, 0xf1}, {0xff14, 0xc0},
        {0xff16, 55}, {0xff17, 0x82}, {0xff19, 0xc0},
        {0xff1a, 0x80}, {0xff1b, 190}, {0xff1c, 0}, {0xff1e, 0xc0},
        {0xff20, 20}, {0xff21, 0x71}, {0xff23, 0xc0},
    };
    for (unsigned i = 0; i < sizeof(writes) / sizeof(*writes); i++)
        minigb_apu_audio_write(&audible, writes[i][0], writes[i][1]);
    muted = audible;
    assert(minigb_apu_audio_read(&muted, 0xff26) == 0xff);
    for (int frame = 0; frame < 20; frame++) {
        minigb_apu_audio_callback(&audible, samples);
        minigb_apu_audio_callback(&muted, NULL);
        assert(!memcmp(audible.audio_mem, muted.audio_mem, AUDIO_MEM_SIZE));
        if (!frame)
            assert(minigb_apu_audio_read(&muted, 0xff26) == 0xfe);
    }
    assert(minigb_apu_audio_read(&muted, 0xff26) == 0xf0);
    return 0;
}
