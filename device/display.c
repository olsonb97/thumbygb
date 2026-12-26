#include "display.h"
#include "machine.h"
#include "hardware/spi.h"
#include "pico/multicore.h"
#include "pico/critical_section.h"
#include "pico/sem.h"
#include "pico/stdlib.h"
#include <string.h>

static critical_section_t mailbox;
static semaphore_t new_frame;
static uint8_t pending[3][LCD_BYTES], scanout[3][LCD_BYTES];
static unsigned submitted, displayed;
static bool pending_gray, worker_ready;

static void send(bool data, const uint8_t *bytes, size_t len) {
    gpio_put(17, data);
    gpio_put(16, 0);
    spi_write_blocking(spi0, bytes, len);
    gpio_put(16, 1);
}

static void window(const uint8_t *pixels) {
    const uint8_t addr[] = {0x21, 28, 99, 0x22, 0, 4};
    send(false, addr, sizeof addr);
    send(true, pixels, LCD_BYTES);
}

static void normal_scan(void) {
    const uint8_t cmd[] = {0xae, 0xd3, 0, 0xa8, 39, 0xd5, 0x80, 0xd9, 0xf1, 0xaf};
    send(false, cmd, sizeof cmd);
}

static void prepare_gray(void) {
    const uint8_t cmd[] = {0xae, 0xd5, 0xf0, 0xd9, 0x11, 0x21, 0, 127, 0x22, 0, 7};
    static const uint8_t blank[128];
    send(false, cmd, sizeof cmd);
    for (int i = 0; i < 8; i++)
        send(true, blank, sizeof blank);
    const uint8_t park[] = {0xd3, 47, 0xa8, 1, 0xaf};
    send(false, park, sizeof park);
}

static void shade_scan(const uint8_t *pixels) {
    // The multiplex timing method is documented by Timendus/thumby-grayscale.
    // Park the row counter offscreen while replacing all five visible pages.
    const uint8_t park[] = {0xd3, 40, 0xa8, 1};
    const uint8_t release[] = {0xd3, 47, 0xa8, 56};
    send(false, park, sizeof park);
    busy_wait_us_32(750);
    window(pixels);
    send(false, release, sizeof release);
    busy_wait_us_32(4870);
}

static void display_worker(void) {
    multicore_lockout_victim_init();
    critical_section_enter_blocking(&mailbox);
    worker_ready = true;
    critical_section_exit(&mailbox);
    unsigned shown = 0;
    bool gray = false;
    while (true) {
        if (!gray)
            sem_acquire_blocking(&new_frame);
        critical_section_enter_blocking(&mailbox);
        unsigned frame = submitted;
        bool next_gray = pending_gray;
        if (frame != shown)
            memcpy(scanout, pending, next_gray ? sizeof scanout : LCD_BYTES);
        critical_section_exit(&mailbox);
        if (next_gray != gray) {
            if (next_gray)
                prepare_gray();
            else
                normal_scan();
            gray = next_gray;
        }
        if (gray) {
            for (unsigned i = 0; i < 3; i++)
                shade_scan(scanout[i]);
        } else if (frame != shown) {
            window(scanout[0]);
            critical_section_enter_blocking(&mailbox);
            displayed = frame;
            critical_section_exit(&mailbox);
        }
        shown = frame;
    }
}

void display_show(const uint8_t *mono, const uint8_t *planes) {
    critical_section_enter_blocking(&mailbox);
    pending_gray = planes != NULL;
    memcpy(pending, planes ? planes : mono, planes ? sizeof pending : LCD_BYTES);
    submitted++;
    critical_section_exit(&mailbox);
    sem_release(&new_frame);
}

void display_card(const uint8_t *mono) {
    display_show(mono, NULL);
    // Core 1 must finish the mono transfer before flash lockout pauses it.
    for (;;) {
        critical_section_enter_blocking(&mailbox);
        bool ready = displayed == submitted;
        critical_section_exit(&mailbox);
        if (ready)
            return;
        sleep_us(100);
    }
}

void display_init(void) {
    spi_init(spi0, 10000000);
    gpio_set_function(18, GPIO_FUNC_SPI);
    gpio_set_function(19, GPIO_FUNC_SPI);
    const uint8_t pins[] = {16, 17, 20};
    for (unsigned i = 0; i < sizeof pins; i++) {
        gpio_init(pins[i]);
        gpio_set_dir(pins[i], GPIO_OUT);
    }
    gpio_put(16, 1);
    gpio_put(20, 0);
    sleep_ms(15);
    gpio_put(20, 1);
    sleep_ms(15);
    const uint8_t setup[] = {
        0xae, 0x20, 0, 0x40, 0xa1, 0xc8, 0xda, 0x12,
        0xdb, 0x20, 0x81, 0x60, 0xa4, 0xa6, 0x8d, 0x14, 0xad, 0x30,
    };
    send(false, setup, sizeof setup);
    normal_scan();
    window(g.lcd);
    critical_section_init(&mailbox);
    sem_init(&new_frame, 0, 1);
    multicore_launch_core1(display_worker);
    bool ready;
    do {
        critical_section_enter_blocking(&mailbox);
        ready = worker_ready;
        critical_section_exit(&mailbox);
    } while (!ready);
}
