#include "pixels.h"
#include <string.h>
#if ENABLE_SOUND
#include "playback.h"
#endif
// Keep the BG / sprite tag in the upper bits. The surf and balloon shots
// need different monochrome contrast for scenery and foreground.
#define PEANUT_GB_12_COLOUR 1
#ifdef SIMULATOR
static bool reference_raster;

void use_full_raster(int enable) {
    reference_raster = enable != 0;
}
#endif
#include <profile_hooks.h>
// Scanline 143 completes a display even for an entirely text-based layout.
#ifdef SIMULATOR
#define THGB_VISIBLE_LINE(y) (reference_raster || (y) == 143 || profile_visible(y))
#else
#define THGB_VISIBLE_LINE(y) profile_visible(y)
#endif
#define THGB_FIRST_SPRITE profile_first_sprite()
#include "peanut_gb.h"
struct Game g;
static struct gb_s chip;
static uint8_t bank0[0x4000];

static uint8_t readrom(struct gb_s *p, const uint_fast32_t a) {
    return a < 0x4000 ? bank0[a] : g.rom[a & (ROM_SIZE - 1)];
}

static uint8_t readram(struct gb_s *p, const uint_fast32_t a) {
    return g.save[a & (SAVE_SIZE - 1)];
}

static void writeram(struct gb_s *p, const uint_fast32_t a, const uint8_t d) {
    g.save[a & (SAVE_SIZE - 1)] = d;
    profile_write(a);
}

static void error(struct gb_s *p, const enum gb_error_e e, const uint16_t pc) {
    g.fault = pc ? pc : 1;
}

static void line(struct gb_s *p, const uint8_t *data, const uint_fast8_t y) {
    if (y < 144)
        memcpy(g.frame[y], data, sizeof g.frame[y]);
    if (y == 143)
        g.ready = 1;
}

int machine_init(const uint8_t *rom, const uint8_t *save, unsigned options) {
    memset(&g, 0, sizeof(g));
    memset(&chip, 0, sizeof(chip));
    g.rom = rom;
    memcpy(bank0, rom, 0x4000);
    if (save)
        memcpy(g.save, save, SAVE_SIZE);
    else
        memset(g.save, 255, SAVE_SIZE);
    int r = gb_init(&chip, readrom, readram, writeram, error, NULL);
    if (r)
        return r;
    gb_init_lcd(&chip, line);
    chip.direct.frame_skip = options & 1;
#ifdef PROFILE_FIELD_X
    unsigned zoom_out = (options >> 8) & 15;
    init_field_view(zoom_out <= 10 ? 10 - zoom_out : 10, PROFILE_FIELD_X, PROFILE_FIELD_Y);
#endif
    g.ram = chip.wram;
    g.vram = chip.vram;
    g.io = chip.hram_io;
    g.oam = chip.oam;
    return 0;
}

static void advance(unsigned buttons) {
    profile_before(buttons);
    chip.direct.joypad = (uint8_t)~buttons;
    g.ready = 0;
    gb_run_frame(&chip);
    g.frames++;
    g.pc = chip.cpu_reg.pc.reg;
    g.bank = chip.selected_rom_bank;
    g.sp = chip.cpu_reg.sp.reg;
}

// One wall-clock Game Boy period. Leave the last scene on the OLED until
// the scheduled first text frame, with the guest paused at that exact page.
void tick(unsigned buttons) {
    if (g.hold_ticks)
        g.ready = (--g.hold_ticks == 0);
    else
        advance(buttons);
    if (!g.ready || g.fault)
        return;
    draw();
    if (g.hold_ticks)
        g.ready = 0;
    else
        g.drawn++;
}

bool valid_save(const uint8_t *p) {
    return profile_valid(p);
}

uint32_t crc32(const void *data, size_t len) {
    const uint8_t *p = data;
    uint32_t c = ~0u;
    // Two nibble lookups per byte keep the table at 64 bytes.
    static const uint32_t crc[16] = {0,          0x1db71064, 0x3b6e20c8, 0x26d930ac, 0x76dc4190, 0x6b6b51f4,
                                     0x4db26158, 0x5005713c, 0xedb88320, 0xf00f9344, 0xd6d6a3e8, 0xcb61b38c,
                                     0x9b64c2b0, 0x86d3d2d4, 0xa00ae278, 0xbdbdf21c};
    while (len--) {
        c ^= *p++;
        c = (c >> 4) ^ crc[c & 15];
        c = (c >> 4) ^ crc[c & 15];
    }
    return ~c;
}

uint32_t save_generation(const uint8_t *page, uint32_t game) {
    uint32_t h[5];
    memcpy(h, page, sizeof(h));
    if (h[0] != 0x31564754 || h[1] != game || !h[2] || h[4] != crc32(page, 16))
        return 0;
    const uint8_t *p = page + 4096;
    return valid_save(p) && crc32(p, SAVE_SIZE) == h[3] ? h[2] : 0;
}
