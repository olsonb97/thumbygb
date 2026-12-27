#pragma once
#include <stdbool.h>
#include <stdint.h>
#include <stddef.h>
#include "crc32.h"
#if ENABLE_SOUND
#include "minigb_apu.h"
void machine_audio_frame(audio_sample_t *samples);
#endif

enum { BTN_A = 1, BTN_B = 2, SEL = 4, START = 8, RIGHT = 16, LEFT = 32, UP = 64, DOWN = 128 };
#ifndef THGB_ROM_BYTES
#error "Compile with the cartridge size from the profile"
#endif
_Static_assert(THGB_ROM_BYTES >= 32768 && THGB_ROM_BYTES <= 1048576 &&
                   !(THGB_ROM_BYTES & (THGB_ROM_BYTES - 1)),
               "Unsupported cartridge size");
enum { ROM_SIZE = THGB_ROM_BYTES, SAVE_SIZE = 32768, WIDTH = 72, HEIGHT = 40, LCD_BYTES = WIDTH * HEIGHT / 8 };

enum {
    FIRMWARE_FRAME_SKIP = 1u << 0,
    FIRMWARE_SOUND = 1u << 2,
    FIRMWARE_TEMPORAL_GRAY = 1u << 3,
};

struct FieldView {
    uint8_t x[WIDTH + 1], y[HEIGHT + 1]; // Source boundaries for each OLED pixel.
    uint8_t left, width;
    bool scaled;
};

struct Game {
    uint8_t save[SAVE_SIZE], frame[144][160], lcd[LCD_BYTES], shades[2][LCD_BYTES];
    uint8_t bg_palette[144];
    struct FieldView field;
    unsigned frames, drawn, stamp, dirty;
    uint16_t fault, pc, sp, bank;
    const uint8_t *rom;
    uint8_t *ram, *vram, *io, *oam;
    int ready, view;
    bool temporal;
    unsigned layout_frame, scene_start, hold_ticks;
};
extern struct Game g;
int machine_init(const uint8_t *rom, const uint8_t *save, unsigned options);
void tick(unsigned buttons);
void draw(void);
bool valid_save(const uint8_t *p);
uint32_t save_generation(const uint8_t *page, uint32_t game);
unsigned chord(unsigned raw, uint32_t now);
