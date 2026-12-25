#include "pico/stdlib.h"
#include "pico/bootrom.h"
#include "pico/unique_id.h"
#include "display.h"
#include "pico/multicore.h"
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

static bool temporal = true;

static void hardware(void) {
    for (int i = 0; i < 8; i++)
        if (pins[i] >= 0) {
            gpio_init(pins[i]);
            gpio_pull_up(pins[i]);
        }
    gpio_init(28);
    gpio_set_dir(28, GPIO_OUT);
    display_init();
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
    display_show(g.lcd, NULL);
    multicore_lockout_start_blocking();
    uint32_t irq = save_and_disable_interrupts();
    flash_range_erase(SLOT(n), 4096 + SAVE_SIZE);
    flash_range_program(SLOT(n) + 4096, g.save, SAVE_SIZE);
    restore_interrupts(irq);
    if (crc32(PAGE(n) + 4096, SAVE_SIZE) != h[3]) {
        multicore_lockout_end_blocking();
        return false;
    }
    irq = save_and_disable_interrupts();
    // Commit the header only after verifying the payload.
    flash_range_program(SLOT(n), (const uint8_t *)h, sizeof h);
    restore_interrupts(irq);
    multicore_lockout_end_blocking();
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
    display_show(g.lcd, NULL);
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

static void grayscale_demo(void) {
    unsigned previous = 0;
    while (true) {
        memset(g.lcd, 0, sizeof g.lcd);
        text(2, 2, temporal ? "TEMPORAL GRAY" : "DITHERED GRAY", 1, 1);
        text(2, 32, "A TOGGLE B PLAY", 1, 1);
        for (int x = 0; x < WIDTH; x++) {
            unsigned brightness = x / (WIDTH / 4);
            for (int y = 14; y < 26; y++)
                px(x, y, ((x + 2 * y) & 3) < brightness + (brightness == 3));
        }
        for (unsigned phase = 0; phase < 3; phase++) {
            memcpy(g.battle_planes[phase], g.lcd, sizeof g.lcd);
            for (int x = 0; x < WIDTH; x++) {
                uint8_t fill = x / (WIDTH / 4) > phase ? 0xff : 0;
                g.battle_planes[phase][1 * WIDTH + x] |= fill & 0xc0;
                g.battle_planes[phase][2 * WIDTH + x] = fill;
                g.battle_planes[phase][3 * WIDTH + x] = fill & 0x03;
                if (!fill)
                    g.battle_planes[phase][1 * WIDTH + x] &= 0x3f;
            }
        }
        display_show(g.lcd, temporal ? &g.battle_planes[0][0] : NULL);
        unsigned pressed;
        do {
            if (stdio_usb_connected())
                usb();
            sleep_ms(10);
            pressed = keys();
            if ((pressed & ~previous) & BTN_B) {
                while (keys() & (BTN_A | BTN_B))
                    sleep_ms(10);
                return;
            }
            if ((pressed & ~previous) & BTN_A)
                break;
            previous = pressed;
        } while (true);
        previous = pressed;
        temporal = !temporal;
    }
}

int main(void) {
    stdio_init_all();
    hardware();
    if ((keys() & (LEFT | BTN_B)) == (LEFT | BTN_B))
        reset_usb_boot(0, 0);
    card("THUMBY GB", "CHECKING GAME");
    display_show(g.lcd, NULL);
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
    if (!halted) {
        grayscale_demo();
        playback_start(opts);
    }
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
            display_show(g.lcd, temporal && g.view == VIEW_BATTLE ? &g.battle_planes[0][0] : NULL);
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
