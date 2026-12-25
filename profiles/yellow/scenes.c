#include "layout.h"
#include <stdio.h>

// The intro uses both letterboxed and full-height art. Use the engine's
// current shot, never a timer (the intro can be skipped or re-entered).
// The source is always 9:5. No bars or aspect correction on the OLED.
static void film(int x, int y, int unit, int scene) {
    int step = unit * 32;
    for (int j = 0, v = y << 8; j < 40; j++, v += step) {
        const uint8_t *a = g.frame[(v + step / 4) >> 8], *b = g.frame[(v + 3 * step / 4) >> 8];
        for (int i = 0, u = x << 8; i < 72; i++, u += step) {
            int l = (u + step / 4) >> 8, r = (u + 3 * step / 4) >> 8;
            unsigned p = a[l], q = a[r], s = b[l], t = b[r];
            int shade = (p & 3) + (q & 3) + (s & 3) + (t & 3);
            bool white;
            if (scene == 7 && (p & q & s & t & 32)) {
                // The scrolling water already has a halftone. Sampling it
                // as flat black obscures the board on a one-bit display.
                white = shade < 5 || ((i + 2 * j) & 3);
            } else if (scene == 11 && (p & q & s & t & 32)) {
                white = shade < 4 || (shade < 10 && ((i + 2 * j) & 3));
            } else if (scene == 3 && (p | q | s | t) < 32) {
                white = shade < 4;
            } else {
                // Keep the outlines black and use a fixed, spatial pattern
                // for dark grey. No temporal dither on the 30 Hz display.
                white = yellow_artwork(p, q, s, t, i, j);
            }
            shade_px(i, j, white, 3 - (shade + 2) / 4);
        }
    }
}

static void movie(void) {
    int scene = W(0xc634);
    switch (scene) {
        case 3:
        case 4:
            film(26, 42, 12, 3);
            break;
        case 7:
        case 8: {
            int y = g.oam[0] - 22, x = g.oam[1] - 28;
            if (x < 0 || x > 160)
                x = 0;
            if (y < 0 || y > 144)
                y = 0;
            film(x > 26 ? 26 : x, y > 39 ? 39 : y, 12, 7);
            break;
        }
        case 9:
        case 10:
            film(35, 48, 10, 9);
            break;
        case 11:
        case 12: {
            int y = g.oam[0] - 24;
            film(26, y < 43 ? 43 : y > 70 ? 70 : y, 12, 11);
            break;
        }
        case 13:
        case 14:
            film(21, 47, 13, 13);
            break;
        case 15:
        case 16:
        case 17:
            film(48, 52, 8, 15);
            break;
        default:
            film(44, 52, 8, scene);
            break;
    }
}

void yellow_opening(void) {
    if (T(2, 7) == 0x60 && T(3, 7) == 0x61) {
        // Reflow the three lines on the opening rights screen.
        text(10, 0, "(C) 1995-1999", 1, 0);
        text(12, 9, "NINTENDO", 0, 0);
        text(8, 19, "CREATURES INC.", 1, 0);
        text(6, 29, "GAME FREAK INC.", 1, 0);
    } else if (T(3, 7) == 0x6a && T(4, 7) == 0x6b) {
        // Keep both animated regions live while the logo drops in.
        yellow_sample_window(14, 7, 132, 44, 2, 0, 68, 22, 7);
        yellow_sample_window(48, 77, 64, 36, 40, 22, 32, 18, 6);
        text(2, 23, "YELLOW", 0, 0);
        rect(2, 32, 35, 8, 0);
        text(8, 33, "A PLAY", 1, 1);
    } else if (T(0, 0) == 1 && T(3, 7) == 127) {
        // Remove the eight blank columns between the two words, keeping
        // the studio lettering at the original dot pitch.
        yellow_window(35, 53, 90, 27, 0, 0, 72, 22);
        yellow_crop(40, 80, 32, 8, 0, 22);
        yellow_crop(80, 80, 40, 8, 32, 22);
        yellow_window(35, 88, 90, 24, 0, 30, 72, 10);
    } else if (T(0, 0) == 1 && T(3, 7) == 0) {
        g.view = VIEW_MOVIE;
        movie();
    }
    // Skipping the cutscene can leave the preceding scanlines in the
    // raster after all three palettes have already faded to white.
    else if ((g.io[0x47] | g.io[0x48] | g.io[0x49]) && !yellow_cleared())
        yellow_wide();
}

void yellow_champion(void) {
    char s[24], line[24];
    yellow_field(s, 1, 4, 10);
    yellow_row(0, s, 0);
    yellow_field(s, 7, 7, 4);
    snprintf(line, sizeof line, "LEVEL %.4s", s);
    text(0, 10, line, 1, 0);
    for (int i = 0; i < 2; i++) {
        yellow_field(s, 3, 9 + 2 * i, 8);
        text(0, 18 + i * 8, s, 1, 0);
    }
    yellow_sample_window(96, 40, 56, 56, 44, 7, 28, 28, 4);
    yellow_field(s, 16, 15, 3);
    if (yellow_word(1, 15, "HALL OF FAME") && *s) {
        snprintf(line, sizeof line, "TEAM %.3s", s);
        yellow_detail(line);
    } else
        yellow_detail("HALL OF FAME");
}

void yellow_hall_card(void) {
    char s[24];
    yellow_field(s, 7, 2, 7);
    yellow_row(0, s, 0);
    yellow_field(s, 1, 6, 10);
    text(0, 10, s, 1, 0);
    yellow_field(s, 1, 7, 10);
    text(0, 17, s, 0, 0);
    yellow_field(s, 1, 9, 10);
    text(0, 26, s, 1, 0);
    yellow_field(s, 1, 10, 10);
    text(0, 33, s, 0, 0);
    yellow_sample_window(96, 40, 56, 56, 43, 9, 28, 28, 6);
}

bool yellow_intro_portrait(void) {
    return W(0xd35d) == 38 && W(0xd087) == 1 && T(0, 0) == 127 && T(19, 0) == 127 &&
           ((T(6, 4) == 0 && T(7, 4) == 7) || (T(6, 4) == 42 && T(7, 4) == 35));
}

bool yellow_hall_portrait(void) {
    return W(0xd35d) == 118 && T(0, 0) == 127 && (T(12, 5) == 0 || T(12, 5) == 49) &&
           T(13, 5) == T(12, 5) + 7 && T(14, 5) == T(12, 5) + 14;
}

void yellow_portrait(int hall) {
    // Match the game's slide-in, including the mirrored new-game reveal.
    // Hall of Fame uses a horizontal hardware scroll through the tile map.
    if (!hall && T(6, 4) == 42) {
        // The mirrored reveal is exactly 40 pixels high.
        yellow_crop(40, 48, 72, 40, 0, 0);
        return;
    }
    int x = 22;
    if (hall) {
        x = 70 - g.io[0x43];
        if (x < 0)
            x = 0;
        if (x > 52)
            x = 52;
    }
    yellow_sample_window(x, hall ? 38 : 30, 108, 60, 0, 0, 72, 40, 6);
}

void yellow_transition(void) {
    bool fresh = g.view == VIEW_FADE;
    yellow_page(VIEW_FADE);
    // The window transfer runs over several VBlanks. Once the source is
    // blank, the old window may still contain a third of a menu or a
    // portrait. Follow the actual fade palette without resizing that debris.
    if ((g.io[0x40] & 0x60) == 0x60 && !g.io[0x4a] && g.io[0x4b] == 7) {
        int i = 0;
        if (g.io[0x40] & 2)
            for (; i < 160; i += 4) {
                if (g.oam[i] && g.oam[i] < 160 && g.oam[i + 1] && g.oam[i + 1] < 168)
                    break;
            }
        if (!(g.io[0x40] & 2) || i == 160) {
            if (g.io[0x47] & 2)
                lcd_clear(false);
            return;
        }
    }
    // A sprite-only scene needs a fresh raster after a text-only layout.
    if (fresh)
        yellow_wide();
}

void yellow_credits(void) {
    // The game prepares its next credit in WRAM while displaying the
    // previous one. Use the active hardware background page instead.
    const uint8_t *map = g.vram + ((g.io[0x40] & 8) ? 0x1c00 : 0x1800);
    if (g.io[0x43]) {
        yellow_window(26, 44, 108, 60, 0, 0, 72, 40);
        return;
    }
    if (map[8 * 32 + 4] == 0x60 && map[8 * 32 + 6] == 0x62) {
        text(15, 16, "THE END", 0, 0);
        return;
    }
    char lines[6][21] = {0};
    int n = 0;
    for (int y = 4; y < 14 && n < 6; y++) {
        char *s = lines[n];
        int len = 0;
        for (int x = 0; x < 20; x++) {
            char c = yellow_letter(map[32 * y + x]);
            if (len || c != ' ')
                s[len++] = c;
        }
        while (len && s[len - 1] == ' ')
            s[--len] = 0;
        if (!len)
            continue;
        // A few full names exceed 18 cells. Wrap at the last space.
        if (len > 18 && n < 5) {
            char *space = strrchr(s, ' ');
            if (space) {
                *space = 0;
                strcpy(lines[++n], space + 1);
            }
        }
        n++;
    }
    if (!n) {
        yellow_window(26, 44, 108, 60, 0, 0, 72, 40);
        return;
    }
    for (int i = 0; i < n; i++) {
        int len = strlen(lines[i]), h = 40 / n, thin = len > 12 || h < 8;
        text((72 - len * (thin ? 4 : 6)) / 2, i * h + (h - (thin ? 5 : 7)) / 2, lines[i], thin, 0);
    }
}

void yellow_diploma(void) {
    char s[24];
    rect(0, 0, 72, 9, 0);
    text(15, 1, "DIPLOMA", 0, 1);
    yellow_field(s, 10, 4, 7);
    text(0, 12, "PLAYER", 1, 0);
    righttext(12, s, 1, 0);
    text(4, 20, "POKEDEX COMPLETE", 1, 0);
    text(16, 28, "CONGRATS!", 1, 0);
    righttext(35, "GAME FREAK", 1, 0);
}

void yellow_trade(void) {
    // The outgoing ID is in the hardware window map, while the incoming
    // one is in the normal tilemap. Preserve the names, OT and both IDs.
    bool send = T(7, 2) == 42 && g.io[0x4a] == 80 && g.vram[0x1804] == 121 && g.vram[0x1807] == 116;
    bool receive = T(4, 10) == 121 && T(7, 10) == 116;
    if (send || receive) {
        char s[12];
        yellow_sample_window(48, 12, 64, 64, 0, 4, 32, 32, 0);
        for (int i = 0; i < 4; i++) {
            int x = i == 0 ? 9 : i == 3 ? 8 : 5, n = i == 0 ? 3 : i == 3 ? 5 : 10;
            for (int j = 0; j < n; j++)
                s[j] = yellow_letter(send ? g.vram[0x1800 + 64 * i + x + j] : T(x + j, 10 + 2 * i));
            s[n] = 0;
            if (i == 0 || i == 3)
                text(32, 2 + 10 * i, i ? "ID" : "NO", 1, 0);
            text(i == 0 || i == 3 ? 44 : 32, 2 + 10 * i, s, 1, 0);
        }
    } else if (T(7, 2) == 0x55) {
        // Ball enters or leaves the vertical end of the cable.
        yellow_window(8, 8, 144, 80, 0, 0, 72, 40);
    } else {
        // Keep the moving emblem and the destination console in view.
        // The nameplates use a separate row outside the animation.
        char s[9];
        if (T(6, 0) == 121) {
            // Omit the unreadable lower edge of the original nameplate.
            yellow_window(8, 26, 144, 24, 0, 4, 72, 12);
            yellow_window(8, 56, 144, 72, 12, 16, 48, 24);
            yellow_field(s, 7, 2, 7);
            rect(0, 34, 28, 6, 1);
            yellow_detail(s);
        } else if (g.vram[0x1c00 + 32 * 12 + 4] == 121) {
            yellow_window(8, 22, 144, 68, 0, 0, 72, 34);
            for (int i = 0; i < 7; i++)
                s[i] = yellow_letter(g.vram[0x1c00 + 32 * 14 + 5 + i]);
            s[7] = 0;
            yellow_detail(s);
        } else if (!yellow_cleared())
            yellow_window(8, 8, 144, 80, 0, 0, 72, 40);
    }
}

void yellow_printer(void) {
    char s[24];
    if (T(0, 5) == 121 && T(19, 5) == 123) {
        yellow_field(s, 1, 7, 18);
        yellow_row(0, s, 0);
        yellow_field(s, 1, 11, 18);
        yellow_row(1, s, 0);
        yellow_field(s, 1, 13, 18);
        yellow_row(2, s, 0);
        yellow_field(s, 1, 15, 18);
        yellow_detail(s);
        return;
    }
    text(6, 12, "GB PRINTER", 0, 0);
    yellow_detail("CONNECTING...");
}
