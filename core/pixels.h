#pragma once
#include "machine.h"
#include <string.h>

static inline void pixel_bit(uint8_t *byte, uint8_t mask, bool on) {
    *byte = on ? *byte | mask : *byte & ~mask;
}

static inline void shade_px(int x, int y, bool white, unsigned brightness) {
    if ((unsigned)x >= WIDTH || (unsigned)y >= HEIGHT)
        return;
    unsigned i = (y >> 3) * WIDTH + x;
    uint8_t bit = 1u << (y & 7);
    pixel_bit(&g.lcd[i], bit, white);
    if (g.temporal) {
        pixel_bit(&g.shades[0][i], bit, brightness & 1);
        pixel_bit(&g.shades[1][i], bit, brightness & 2);
    }
}

static inline void px(int x, int y, bool white) {
    shade_px(x, y, white, white ? 3 : 0);
}

void lcd_clear(bool white);
void lcd_invert_byte(unsigned i);
void lcd_subframes(uint8_t out[3][LCD_BYTES]);

void rect(int x, int y, int w, int h, int color);
int text(int x, int y, const char *s, int tiny, int ink);
void bar(int x, int y, int w, int hp, int total, int ink);
void righttext(int y, const char *str, int tiny, int ink);
void card(const char *a, const char *b);
void init_field_view(unsigned step, int center_x, int center_y);
void draw_scaled_field(void);
