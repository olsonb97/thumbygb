#include "pico/stdlib.h"
#include "pico/bootrom.h"
#include "pico/binary_info.h"
#include "pico/unique_id.h"
#include "display.h"
#include "pico/multicore.h"
#include "hardware/flash.h"
#include "hardware/sync.h"
#include <stdio.h>
#include "pixels.h"

#include "profile_hooks.h"
#include "playback.h"
#include "flash_dump.h"
#include "save_journal.h"
#define CART ((const uint8_t *)(XIP_BASE + 0x80000))
#define META ((const uint32_t *)(XIP_BASE + 0x70000))
static const int pins[] = {27, 24, -1, -1, 5, 3, 4, 6};
static struct SaveJournal journal;
static bool halted;
static char serial[17];

bi_decl(bi_program_description("THGB-ROM:" PROFILE_ROM_SHA256));

static unsigned keys(void) {
    unsigned k = 0, b = ~gpio_get_all();
    for (int i = 0; i < 8; i++)
        if (pins[i] >= 0 && (b & (1u << pins[i])))
            k |= 1u << i;
    return k;
}

static uint8_t subframes[3][LCD_BYTES];

static void show_game(void) {
    if (g.temporal)
        lcd_subframes(subframes);
    display_show(g.lcd, g.temporal ? &subframes[0][0] : NULL);
}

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

static bool store_save(void) {
    playback_silence();
    card("SAVING", "KEEP POWER ON");
    display_card(g.lcd);
    if (!journal_commit(&journal, g.save))
        return false;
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
        // A stopped emulator cannot finish a pending save. Its committed flash is stable.
        bool saving = !halted && (g.dirty || profile_save_writing());
        if (!strcmp(cmd, "TGB?")) {
            printf("THGB1 %s seq=%u dirty=%u game=%08x stopped=%u dump=1 guard=1\n", serial, journal.seq,
                   (unsigned)saving, (unsigned)PROFILE_ROM_CRC, (unsigned)halted);
        } else if (!strcmp(cmd, "TGB CHECK")) {
            playback_silence();
            printf("CHECK %08x %08x %u %u %08x\n", (unsigned)crc32((const void *)XIP_BASE, 0x180000),
                   (unsigned)PROFILE_ROM_CRC, journal.seq, META[4],
                   journal.active < 0 ? 0u : (unsigned)crc32(PAGE(journal.active) + 4096, SAVE_SIZE));
        } else if (!strncmp(cmd, "TGB READ ", 9)) {
            unsigned i;
            if (journal.active < 0 || sscanf(cmd + 9, "%u", &i) != 1 || i >= 128) {
                puts("NONE");
                continue;
            }
            const uint8_t *p = PAGE(journal.active) + 4096 + 256 * i;
            char line[513];
            const char *hex = "0123456789abcdef";
            for (int j = 0; j < 256; j++) {
                line[2 * j] = hex[p[j] >> 4];
                line[2 * j + 1] = hex[p[j] & 15];
            }
            line[512] = 0;
            puts(line);
        } else if (!strcmp(cmd, "TGB DUMP")) {
            if (saving) {
                puts("BUSY");
                continue;
            }
            playback_silence();
            stream_flash();
        } else if (!strcmp(cmd, "TGB BOOT") || !strncmp(cmd, "TGB BOOT ", 9)) {
            char expected[24];
            snprintf(expected, sizeof expected, "TGB BOOT %u", journal.seq);
            if (saving || (cmd[8] && strcmp(cmd, expected))) {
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
    display_show(g.lcd, NULL);
    if (memcmp(META, "THGB1001", 8) || META[2] != PROFILE_ROM_CRC || META[3] != ROM_SIZE ||
        META[5] != crc32(META, 20) || crc32(CART, ROM_SIZE) != PROFILE_ROM_CRC)
        fail("CHECK ROM");
    unsigned opts = META[4];
    if (!journal_open(&journal) && !halted)
        fail("SAVE RECOVERY");
    if (!halted) {
        playback_start(opts);
    }
    const uint8_t *save = journal.active >= 0 ? PAGE(journal.active) + 4096 : NULL;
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
            show_game();
        if (g.dirty && !profile_save_writing() && valid_save(g.save)) {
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
