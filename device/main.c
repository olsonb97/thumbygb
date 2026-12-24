#include "pico/stdlib.h"
#include "pico/bootrom.h"
#include "pico/unique_id.h"
#include "hardware/spi.h"
#include "hardware/flash.h"
#include "hardware/sync.h"
#include <stdio.h>
#include "pixels.h"

#include "profile_hooks.h"
#include "playback.h"
#define CART ((const uint8_t *)(XIP_BASE + 0x80000))
#define META ((const uint32_t *)(XIP_BASE + 0x70000))
#define SLOT(i) (0x1e0000u + (i) * 0x10000u)
#define PAGE(i) ((const uint8_t *)(XIP_BASE + SLOT(i)))
static const int pins[] = {27, 24, -1, -1, 5, 3, 4, 6};
static unsigned seq;
static bool halted;
static int8_t active = -1;
static char serial[17];

static unsigned keys(void) {
    unsigned k = 0, b = ~gpio_get_all();
    for (int i = 0; i < 8; i++)
        if (pins[i] >= 0 && (b & (1u << pins[i])))
            k |= 1u << i;
    return k;
}

static void spiout(int dc, const uint8_t *s, size_t n) {
    gpio_put(17, dc);
    gpio_put(16, 0);
    spi_write_blocking(spi0, s, n);
    gpio_put(16, 1);
}

static void show(void) {
    uint8_t addr[] = {0x21, 28, 99, 0x22, 0, 4};
    spiout(0, addr, sizeof addr);
    spiout(1, g.lcd, sizeof g.lcd);
}

static void hardware(void) {
    for (int i = 0; i < 8; i++)
        if (pins[i] >= 0) {
            gpio_init(pins[i]);
            gpio_pull_up(pins[i]);
        }
    spi_init(spi0, 10000000);
    gpio_set_function(18, GPIO_FUNC_SPI);
    gpio_set_function(19, GPIO_FUNC_SPI);
    int out[] = {16, 17, 20, 28};
    for (int i = 0; i < 4; i++) {
        gpio_init(out[i]);
        gpio_set_dir(out[i], GPIO_OUT);
    }
    gpio_put(16, 1);
    gpio_put(20, 1);
    sleep_ms(3);
    gpio_put(20, 0);
    sleep_ms(15);
    gpio_put(20, 1);
    sleep_ms(15);
    uint8_t init[] = {0xae, 0x20, 0,    0x40, 0xa1, 0xa8, 39,   0xc8, 0xd3, 0,    0xda, 0x12, 0xd5, 0x80,
                      0xd9, 0xf1, 0xdb, 0x20, 0x81, 0x60, 0xa4, 0xa6, 0x8d, 0x14, 0xad, 0x30, 0xaf};
    spiout(0, init, sizeof init);
    show();
    pico_get_unique_board_id_string(serial, sizeof serial);
}

static unsigned generation(int i) {
    return save_generation(PAGE(i), PROFILE_ROM_CRC);
}

static bool store_save(void) {
    unsigned n = active == 0 ? 1 : 0;
    uint32_t h[64] = {0x31564754, PROFILE_ROM_CRC, seq + 1, crc32(g.save, SAVE_SIZE)};
    h[4] = crc32(h, 16);
    playback_silence();
    card("SAVING", "KEEP POWER ON");
    show();
    uint32_t irq = save_and_disable_interrupts();
    flash_range_erase(SLOT(n), 4096 + SAVE_SIZE);
    flash_range_program(SLOT(n) + 4096, g.save, SAVE_SIZE);
    restore_interrupts(irq);
    if (crc32(PAGE(n) + 4096, SAVE_SIZE) != h[3])
        return false;
    irq = save_and_disable_interrupts();
    // Commit the header only after verifying the payload.
    flash_range_program(SLOT(n), (const uint8_t *)h, sizeof h);
    restore_interrupts(irq);
    if (generation(n) != seq + 1)
        return false;
    seq++;
    active = n;
    g.dirty = 0;
    return true;
}

static void fail(const char *msg) {
    halted = true;
    playback_silence();
    card("THUMBY GB", msg);
    show();
}

static void usb(void) {
    static char cmd[64];
    static int pos;
    int c;
    while ((c = getchar_timeout_us(0)) >= 0) {
        if (c == '\r')
            continue;
        if (c != '\n') {
            if (pos < 63)
                cmd[pos++] = c;
            continue;
        }
        cmd[pos] = 0;
        pos = 0;
        if (!strcmp(cmd, "TGB?")) {
            printf("THGB1 %s seq=%u dirty=%u game=%08x stopped=%u\n", serial, seq, g.dirty,
                   (unsigned)META[2], (unsigned)halted);
        } else if (!strcmp(cmd, "TGB CHECK")) {
            printf("CHECK %08x %08x %u %u %08x\n", (unsigned)crc32((const void *)XIP_BASE, 0x180000),
                   (unsigned)META[2], seq, META[4],
                   active < 0 ? 0u : (unsigned)crc32(PAGE(active) + 4096, SAVE_SIZE));
        } else if (!strncmp(cmd, "TGB READ ", 9)) {
            unsigned i;
            if (active < 0 || sscanf(cmd + 9, "%u", &i) != 1 || i >= 128) {
                puts("NONE");
                continue;
            }
            const uint8_t *p = PAGE(active) + 4096 + 256 * i;
            char line[513];
            const char *hex = "0123456789abcdef";
            for (int j = 0; j < 256; j++) {
                line[2 * j] = hex[p[j] >> 4];
                line[2 * j + 1] = hex[p[j] & 15];
            }
            line[512] = 0;
            puts(line);
        } else if (!strcmp(cmd, "TGB BOOT")) {
            if (g.dirty) {
                puts("BUSY");
                continue;
            }
            playback_silence();
            puts("BOOT");
            sleep_ms(80);
            reset_usb_boot(0, 0);
        }
    }
}

int main(void) {
    stdio_init_all();
    hardware();
    if ((keys() & (LEFT | BTN_B)) == (LEFT | BTN_B))
        reset_usb_boot(0, 0);
    card("THUMBY GB", "CHECKING GAME");
    show();
    if (memcmp(META, "THGB1001", 8) || META[2] != PROFILE_ROM_CRC || META[3] != ROM_SIZE ||
        META[5] != crc32(META, 20) || crc32(CART, ROM_SIZE) != PROFILE_ROM_CRC)
        fail("CHECK ROM");
    unsigned opts = META[4];
    unsigned a = generation(0), b = generation(1);
    if (a || b) {
        active = b > a ? 1 : 0;
        seq = active ? b : a;
    }
    if (!halted && active < 0 &&
        (*(const uint32_t *)PAGE(0) != 0xffffffffu || *(const uint32_t *)PAGE(1) != 0xffffffffu))
        fail("SAVE RECOVERY");
    if (!halted)
        playback_start(opts);
    const uint8_t *save = active >= 0 ? PAGE(active) + 4096 : NULL;
    if (!halted && machine_init(CART, save, opts))
        fail("UNSUPPORTED ROM");
    uint32_t deadline = time_us_32();
    unsigned rem = 0;
    while (true) {
        if (stdio_usb_connected())
            usb();
        if (halted) {
            sleep_ms(2);
            continue;
        }
        // Use milliseconds so a microsecond wrap cannot turn Start into Select.
        unsigned pad = g.hold_ticks ? 0 : chord(keys(), to_ms_since_boot(get_absolute_time()));
        tick(pad);
        if (g.fault) {
            fail("EMULATOR ERROR");
            continue;
        }
        playback_frame();
        if (g.ready)
            show();
        if (g.dirty && g.frames - g.stamp >= 3 && valid_save(g.save)) {
            if (!store_save()) {
                fail("SAVE ERROR");
                continue;
            }
            deadline = time_us_32();
        }
        // One Game Boy frame takes 70224 / 4194304 seconds.
        rem += 70224u * 15625u;
        deadline += rem >> 16;
        rem &= 65535;
        int32_t spare = (int32_t)(deadline - time_us_32());
        if (spare > 0)
            sleep_us(spare);
        else if (spare < -80000)
            deadline = time_us_32();
    }
}
