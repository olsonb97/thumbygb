#include "pixels.h"

void lcd_clear(bool white) {
    memset(g.lcd, white ? 255 : 0, sizeof g.lcd);
    if (g.temporal)
        memset(g.shades, white ? 255 : 0, sizeof g.shades);
}

void lcd_invert_byte(unsigned i) {
    g.lcd[i] ^= 255;
    if (g.temporal) {
        g.shades[0][i] ^= 255;
        g.shades[1][i] ^= 255;
    }
}

void lcd_subframes(uint8_t out[3][LCD_BYTES]) {
    for (unsigned i = 0; i < LCD_BYTES; i++) {
        uint8_t low = g.shades[0][i], high = g.shades[1][i];
        out[0][i] = low | high;
        out[1][i] = high;
        out[2][i] = low & high;
    }
}

static void sample_edges(uint8_t *edges, int out, int span, int center, int limit) {
    int start = center - span / 2;
    if (start < 0)
        start = 0;
    if (start + span > limit)
        start = limit - span;
    for (int i = 0; i <= out; i++)
        edges[i] = start + (i * span + out / 2) / out;
}

void init_field_view(unsigned step, int center_x, int center_y) {
    // Interpolate magnification from 40/144 to 1. Keep square pixels and center narrow views.
    struct FieldView *v = &g.field;
    int scale = 50 + 13 * step; // Units of 1/180.
    int h = (HEIGHT * 180 + scale / 2) / scale;
    int w = (WIDTH * 180 + scale / 2) / scale;
    v->scaled = step < 10;
    v->width = WIDTH;
    if (w > 160) {
        w = 160;
        v->width = 2 * ((80 * scale + 90) / 180);
    }
    v->left = (WIDTH - v->width) / 2;
    sample_edges(v->x, v->width, w, center_x, 160);
    sample_edges(v->y, HEIGHT, h, center_y, 144);
}

void draw_scaled_field(void) {
    const struct FieldView *v = &g.field;
    lcd_clear(false);
    for (int y = 0; y < HEIGHT; y++) {
        int top = v->y[y], bottom = v->y[y + 1];
        for (int x = 0; x < v->width; x++) {
            int left = v->x[x], right = v->x[x + 1];
            int sum = 0;
            for (int sy = top; sy < bottom; sy++)
                for (int sx = left; sx < right; sx++)
                    sum += g.frame[sy][sx] & 3;
            int area = (right - left) * (bottom - top);
            unsigned brightness = g.temporal ? 3 - (sum + area / 2) / area : 0;
            shade_px(v->left + x, y, 2 * sum < 3 * area, brightness);
        }
    }
}

void rect(int x, int y, int w, int h, int color) {
    for (int i = 0; i < h; i++)
        for (int j = 0; j < w; j++)
            px(x + j, y + i, color);
}

// Columns, bit 0 at top. The smaller type is used for status and quantities.
static const uint8_t big[][5] = {
    {126, 9, 9, 9, 126},   {127, 73, 73, 73, 54}, {62, 65, 65, 65, 34},   {127, 65, 65, 34, 28},
    {127, 73, 73, 73, 65}, {127, 9, 9, 9, 1},     {62, 65, 73, 73, 122},  {127, 8, 8, 8, 127},
    {65, 65, 127, 65, 65}, {32, 64, 65, 63, 1},   {127, 8, 20, 34, 65},   {127, 64, 64, 64, 64},
    {127, 2, 12, 2, 127},  {127, 4, 8, 16, 127},  {62, 65, 65, 65, 62},   {127, 9, 9, 9, 6},
    {62, 65, 81, 33, 94},  {127, 9, 25, 41, 70},  {70, 73, 73, 73, 49},   {1, 1, 127, 1, 1},
    {63, 64, 64, 64, 63},  {31, 32, 64, 32, 31},  {127, 32, 24, 32, 127}, {99, 20, 8, 20, 99},
    {3, 4, 120, 4, 3},     {97, 81, 73, 69, 67},  {62, 81, 73, 69, 62},   {0, 66, 127, 64, 0},
    {98, 81, 73, 73, 70},  {34, 65, 73, 73, 54},  {24, 20, 18, 127, 16},  {39, 69, 69, 69, 57},
    {62, 73, 73, 73, 48},  {1, 113, 9, 5, 3},     {54, 73, 73, 73, 54},   {6, 73, 73, 73, 62},
    {64, 32, 16, 8, 4},    {8, 8, 8, 8, 8},       {0, 0, 96, 0, 0},       {0, 0, 95, 0, 0},
    {2, 1, 81, 9, 6},      {0, 0, 54, 0, 0},      {0, 0, 3, 0, 0},        {36, 42, 127, 42, 18},
    {65, 34, 20, 8, 0},    {62, 65, 65, 0, 0},    {0, 0, 65, 65, 62},     {8, 8, 62, 8, 8},
    {0, 64, 32, 0, 0},     {0, 0, 0, 0, 0},       {20, 8, 62, 8, 20}};
static const uint8_t small[][3] = {
    {30, 5, 30},  {31, 21, 10}, {14, 17, 17}, {31, 17, 14}, {31, 21, 17}, {31, 5, 1},   {14, 17, 29},
    {31, 4, 31},  {17, 31, 17}, {8, 16, 15},  {31, 4, 27},  {31, 16, 16}, {31, 2, 31},  {31, 6, 31},
    {14, 17, 14}, {31, 5, 2},   {14, 25, 30}, {31, 5, 26},  {18, 21, 9},  {1, 31, 1},   {15, 16, 15},
    {7, 24, 7},   {31, 8, 31},  {27, 4, 27},  {3, 28, 3},   {25, 21, 19}, {31, 17, 31}, {18, 31, 16},
    {29, 21, 23}, {17, 21, 31}, {7, 4, 31},   {23, 21, 29}, {31, 21, 29}, {1, 29, 3},   {31, 21, 31},
    {23, 21, 31}, {24, 4, 3},   {4, 4, 4},    {0, 16, 0},   {0, 23, 0},   {1, 21, 3},   {0, 10, 0},
    {0, 3, 0},    {10, 31, 5},  {17, 10, 4},  {14, 17, 0},  {0, 17, 14},  {4, 14, 4},   {16, 8, 0},
    {0, 0, 0},    {10, 4, 10}};

static int glyph(char c) {
    if (c >= 'a' && c <= 'z')
        c -= 32;
    if (c >= 'A' && c <= 'Z')
        return c - 'A';
    if (c >= '0' && c <= '9')
        return c - '0' + 26;
    const char *z = "/-.!?:'$>()+, *", *q = strchr(z, c);
    return q && c ? (int)(36 + q - z) : 40;
}

int text(int x, int y, const char *s, int tiny, int ink) {
    int w = tiny ? 3 : 5;
    for (; *s && x < WIDTH; s++, x += w + 1) {
        int k = glyph(*s);
        for (int j = 0; j < w; j++) {
            int v = tiny ? small[k][j] : big[k][j];
            for (int i = 0; v; v >>= 1, i++)
                if (v & 1)
                    px(x + j, y + i, ink);
        }
    }
    return x;
}

void bar(int x, int y, int w, int hp, int total, int ink) {
    rect(x, y, w, 5, ink);
    rect(x + 1, y + 1, w - 2, 3, !ink);
    if (total > 0 && hp > 0) {
        if (hp > total)
            hp = total;
        int n = (hp * (w - 4) + total / 2) / total;
        rect(x + 2, y + 2, n ? n : 1, 1, ink);
    }
}

void righttext(int y, const char *str, int tiny, int ink) {
    text(WIDTH - (int)strlen(str) * (tiny ? 4 : 6), y, str, tiny, ink);
}

void card(const char *a, const char *b) {
    lcd_clear(false);
    text(1, 9, a, 0, 1);
    text(1, 24, b, 1, 1);
}
