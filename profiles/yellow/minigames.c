#include "layout.h"
#include <stdio.h>

void yellow_slots(int y) {
    char coins[12], payout[12];
    yellow_field(coins, 5, 1, 4);
    yellow_field(payout, 11, 1, 4);
    bool bet = T(14, 11) == 121 && T(16, 12) == 241;
    int stop = W(0xcd3d);
    for (int j = 0; j < 3; j++) {
        // Each visible column in the ROM is a vertical strip of OAM sprites.
        // Sample the live strip, including partially stopped reels.
        yellow_window(40 + 32 * j, 32, 16, 48, 1 + 14 * j, 0, 12, bet ? 39 : 36);
        if (!bet && j == stop)
            rect(1 + 14 * j, 37, 12, 2, 0);
    }
    rect(42, 0, 1, 40, 0);
    if (bet) {
        text(44, 0, "$", 1, 0);
        righttext(0, coins, 1, 0);
        text(52, 8, "BET", 1, 0);
        for (int i = 0; i < 3; i++) {
            int sy = 16 + i * 8, sel = y == 12 + 2 * i;
            if (sel)
                rect(44, sy, 28, 8, 0);
            text(52, sy, i == 0 ? "X3" : i == 1 ? "X2" : "X1", 0, sel);
        }
        return;
    }
    text(46, 0, "COINS", 1, 0);
    righttext(7, coins, 0, 0);
    text(46, 16, "PAID", 1, 0);
    righttext(23, payout, 0, 0);
    if (stop < 3)
        text(46, 34, "A STOP", 1, 0);
}

void yellow_beach(void) {
    if (W(0xc5d1) == 12 && W(0xc630) && !W(0xc631)) {
        yellow_row(1, "GAME OVER", 0);
        yellow_detail("A TO RETURN");
        return;
    }
    if (T(4, 0) == 0xb6) {
        yellow_window(30, 0, 96, 48, 0, 0, 72, 32);
        yellow_detail("D-PAD TO SURF");
        return;
    }
    if (T(1, 1) == 0x3b && T(2, 1) == 0x40) {
        const char *names[] = {"HP", "RADNESS", "TOTAL"};
        for (int i = 0; i < 3; i++) {
            int y = 2 + i * 2;
            if (T(2, y) == 255)
                continue;
            yellow_row(i, names[i], 0);
            char score[5] = {0};
            for (int j = 0; j < 4; j++)
                if (T(10 + j, y) >= 208 && T(10 + j, y) <= 217)
                    score[j] = '0' + T(10 + j, y) - 208;
            righttext(i * 8, score, 0, 0);
        }
        if (T(6, 8) == 0x20)
            yellow_row(3, "HIGH SCORE!", 0);
        if (W(0xc5d1) >= 11)
            yellow_detail("A TO RETURN");
        return;
    }
    // The original sea is a field of alternating light-grey and white dots.
    // Instead follow the game's twenty live wave heights, which also drive
    // the board physics. Interpolate using the actual sub-tile scroll phase.
    int water[72], phase = g.io[0x43] & 7;
    for (int x = 0; x < 72; x++) {
        int u = 8 + 2 * x + phase - 4, n = u / 8, f = u % 8;
        int h = (W(0xc61a + n) * (8 - f) + W(0xc61b + n) * f + 4) / 8;
        if (h > 116)
            h = 116;
        if (h < 48)
            h = 48;
        int y = water[x] = 36 - ((116 - h) + 2) / 4;
        rect(x, y, 1, 40 - y, 0);
        if (((2 * x + g.io[0x43]) & 31) < 11)
            px(x, y + 2, 1);
    }
    // Use the rider's original animation frame, including flips and landings.
    // Its OAM order changes mid-flip. Find the top of the whole sprite group.
    int top = 144;
    for (int i = 15; i < 24; i++) {
        int sy = g.oam[4 * i] - 16;
        if (g.oam[4 * i + 1] >= 72 && g.oam[4 * i + 1] <= 96 && sy < top)
            top = sy;
    }
    if (top < 121) {
        int base = water[36];
        if (W(0xc5d2) == 1 || W(0xc5d2) == 3)
            base = 36 - (88 - top) / 4;
        if (base < 24)
            base = 24;
        if (base > 36)
            base = 36;
        for (int j = 0; j < 24; j++)
            for (int i = 0; i < 24; i++) {
                int sy = top + j, sx = 68 + i;
                if ((unsigned)sy >= 144)
                    continue;
                int v = g.frame[sy][sx] & 3;
                if (v < 2)
                    continue;
                shade_px(24 + i, base - 24 + j, v == 2 && ((i + j) & 1), 3 - v);
            }
    } else if (W(0xc5d2) == 3)
        text(21, 12, "CRASH", 0, 0);
    char hp[16];
    snprintf(hp, sizeof hp, "%02X%02X", W(0xc5d7), W(0xc5d6));
    text(0, 0, hp, 0, 0);
    int progress = (80 - g.oam[17]) / 2;
    if (progress < 0)
        progress = 0;
    if (progress > 24)
        progress = 24;
    bar(49, 1, 23, progress, 24, 0);
    if (W(0xc630))
        text(0, 9, "OUT", 1, 0);
}

void yellow_beach_score(void) {
    char s[16];
    yellow_field(s, 2, 4, 7);
    text(0, 1, s, 1, 0);
    righttext(1, "HI-SCORE", 1, 0);
    yellow_field(s, 7, 6, 4);
    text(0, 11, s, 0, 0);
    text(0, 21, "POINTS", 1, 0);
    yellow_detail("A BACK");
    yellow_sample_window(16, 64, 128, 72, 27, 12, 45, 26, 6);
}
