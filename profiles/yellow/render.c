#include "layout.h"

int yellow_be(unsigned a) {
    return (W(a) << 8) | W(a + 1);
}

char yellow_letter(unsigned t) {
    if (t >= 128 && t < 154)
        return 'A' + t - 128;
    if (t >= 160 && t < 186)
        return 'a' + t - 160;
    if (t >= 246)
        return '0' + t - 246;
    switch (t) {
        case 0x6d:
        case 0xd6:
            return ':';
        case 0x6e:
            return 'L';
        case 0x75:
            return '.';
        case 0x9a:
            return '(';
        case 0x9b:
            return ')';
        case 0x9c:
            return ':';
        case 0xba:
            return 'E';
        case 0xbb:
            return 'd';
        case 0xbc:
            return 'l';
        case 0xbd:
            return 's';
        case 0xbe:
            return 't';
        case 0xbf:
            return 'v';
        case 0xe0:
            return '\'';
        case 0xe1:
            return 'P';
        case 0xe2:
            return 'M';
        case 0xe3:
            return '-';
        case 0xe4:
            return 'r';
        case 0xe5:
            return 'm';
        case 0xe6:
            return '?';
        case 0xe7:
            return '!';
        case 0xe8:
        case 0xf2:
            return '.';
        case 0xef:
            return 'M';
        case 0xf0:
            return '$';
        case 0xf1:
            return 'X';
        case 0xf3:
            return '/';
        case 0xf4:
            return ',';
        case 0xf5:
            return 'F';
        default:
            return ' ';
    }
}

void yellow_crop(int x, int y, int w, int h, int ox, int oy) {
    for (int j = 0; j < h; j++)
        for (int i = 0; i < w; i++) {
            unsigned shade = g.frame[y + j][x + i] & 3;
            shade_px(ox + i, oy + j, shade < 2, 3 - shade);
        }
}

void yellow_tile(int id, int x, int y) {
    const uint8_t *p = g.vram + 4096 + (int8_t)id * 16;
    for (int j = 0; j < 8; j++)
        for (int i = 0; i < 8; i++) {
            unsigned mask = 128u >> i;
            unsigned shade = !!(p[j * 2] & mask) + 2 * !!(p[j * 2 + 1] & mask);
            shade_px(x + i, y + j, shade < 2, 3 - shade);
        }
}

int yellow_waiting_at(int pc) {
    for (int i = g.sp; i >= 0xdf00 && i < 0xdfff; i += 2)
        if ((W(i) | (W(i + 1) << 8)) == pc)
            return 1;
    return 0;
}

// Scale a source rectangle to the OLED. Use four samples per pixel to
// preserve the thin outlines the nearest-neighbour version lost.
void yellow_sample_window(int x, int y, int w, int h, int ox, int oy, unsigned outw, unsigned outh,
                          int cutoff) {
    unsigned dx = (w << 8) / outw, dy = (h << 8) / outh;
    for (unsigned j = 0, v = (y << 8); j < outh; j++, v += dy) {
        const uint8_t *a = g.frame[(v + dy / 4) >> 8], *b = g.frame[(v + 3 * dy / 4) >> 8];
        for (unsigned i = 0, u = x << 8; i < outw; i++, u += dx) {
            int l = (u + dx / 4) >> 8, r = (u + 3 * dx / 4) >> 8;
            int sum = (a[l] & 3) + (a[r] & 3) + (b[l] & 3) + (b[r] & 3);
            bool white = cutoff ? sum < cutoff : yellow_artwork(a[l], a[r], b[l], b[r], i, j);
            shade_px(ox + i, oy + j, white, 3 - (sum + 2) / 4);
        }
    }
}

void yellow_window(int x, int y, int w, int h, int ox, int oy, unsigned outw, unsigned outh) {
    yellow_sample_window(x, y, w, h, ox, oy, outw, outh, 5);
}

// Unknown art and sprite-only fades use the same pixel scale on both axes.
// UI with meaningful content at the edges needs an explicit layout below.
void yellow_wide(void) {
    yellow_window(8, 32, 144, 80, 0, 0, 72, 40);
}

bool yellow_word(int x, int y, const char *s) {
    while (*s) {
        if (x >= 20 || yellow_letter(T(x, y)) != *s++)
            return false;
        x++;
    }
    return true;
}

void yellow_field(char *s, int x, int y, int max) {
    char *p = s;
    if (y >= 0 && y < 18)
        for (int i = x; i < 20 && i < x + max; i++) {
            unsigned v = T(i, y);
            if (v == 124 || v == 80)
                break;
            char c = yellow_letter(v);
            if (c != ' ' || p != s)
                *p++ = c;
        }
    while (p > s && p[-1] == ' ')
        p--;
    *p = 0;
}

void yellow_row(int n, const char *s, int selected) {
    int y = 8 * n, thin = strlen(s) > 12;
    if (selected)
        rect(0, y, 72, 8, 0);
    text(thin ? 1 : 0, y + thin, s, thin, selected);
}

void yellow_detail(const char *s) {
    text(0, 35, s, 1, 0);
}

bool yellow_cleared(void) {
    for (int i = 0; i < 360; i++)
        if (W(0xc3a0 + i) != 127)
            return false;
    return true;
}
