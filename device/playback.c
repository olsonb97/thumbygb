#include "playback.h"
#include "machine.h"
#include "pico/stdlib.h"
#include "hardware/pwm.h"
#include "hardware/dma.h"
#include "hardware/clocks.h"
static int chan = -1;
static uint32_t ring[1024] __attribute__((aligned(4096)));
static unsigned tail, period;
static bool primed;

enum { stereo_capacity = (AUDIO_SAMPLE_RATE * 70224u / 4194304u) * 2u };

static audio_sample_t stereo[stereo_capacity];

void playback_silence(void) {
    if (chan < 0)
        return;
    for (int i = 0; i < 1024; i++)
        ring[i] = 128;
    primed = false;
}

void playback_start(unsigned opts) {
    if (!(opts & FIRMWARE_SOUND))
        return;
    chan = dma_claim_unused_channel(true);
    playback_silence();
    // Slice 0 clocks DMA. Slice 6 drives the piezo.
    pwm_config c = pwm_get_default_config();
    pwm_config_set_wrap(&c, 255);
    pwm_init(6, &c, true);
    pwm_set_gpio_level(28, 128);
    gpio_set_function(28, GPIO_FUNC_PWM);
    period = playback_period(clock_get_hz(clk_sys), AUDIO_SAMPLES);
    pwm_config_set_wrap(&c, playback_wrap(period, PLAYBACK_LEAD));
    pwm_init(0, &c, true);
    dma_channel_config cfg = dma_channel_get_default_config(chan);
    channel_config_set_ring(&cfg, false, 12);
    channel_config_set_dreq(&cfg, DREQ_PWM_WRAP0);
    dma_channel_configure(chan, &cfg, &pwm_hw->slice[6].cc, ring, 0xffffffff, true);
}

void playback_frame(void) {
    // Games can poll NR52 even when the piezo is muted.
    machine_audio_frame(chan < 0 ? NULL : stereo);
    if (chan < 0)
        return;
    if (!dma_channel_is_busy(chan)) {
        playback_silence();
        dma_channel_transfer_from_buffer_now(chan, ring, 0xffffffff);
    }
    unsigned head = (dma_hw->ch[chan].read_addr >> 2) & 1023;
    unsigned ahead = (tail - head) & 1023;
    if (primed && (ahead < 40 || ahead > 600))
        playback_silence();
    if (!primed) {
        ahead = PLAYBACK_LEAD;
        tail = (head + ahead) & 1023;
        primed = true;
    }
    pwm_set_wrap(0, playback_wrap(period, ahead));
    for (unsigned i = 0; i < AUDIO_SAMPLES; i++) {
        int mix = ((int)stereo[i * 2] + stereo[i * 2 + 1]) / 512;
        ring[tail] = 128 + mix;
        tail = (tail + 1) & 1023;
    }
}
