#pragma once
#include "machine.h"
#include <string.h>

static inline void px(int x, int y, int white) {
    if ((unsigned)x >= WIDTH || (unsigned)y >= HEIGHT)
        return;
    uint8_t *a = g.lcd + (y >> 3) * WIDTH + x, bit = (1u << (y & 7));
    if (white)
        *a |= bit;
    else
        *a &= ~bit;
}

void rect(int x, int y, int w, int h, int color);
int text(int x, int y, const char *s, int tiny, int ink);
void bar(int x, int y, int w, int hp, int total, int ink);
void righttext(int y, const char *str, int tiny, int ink);
void card(const char *a, const char *b);
void init_field_view(unsigned step, int center_x, int center_y);
void draw_scaled_field(void);
