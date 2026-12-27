#include "layout.h"
#include <stdio.h>

// Several battle routines leave the previous message in the window
// until the animation and its final delay finish. Use the call sites in
// the English ROM so the scene stays visible through those delays.
bool yellow_battle_motion(void) {
    if (g.bank == 0x1e || (g.bank == 0x0f && g.pc >= 0x45d8 && g.pc <= 0x45e7))
        return true;
    for (int i = g.sp; i >= 0xdf00 && i < 0xdfff; i += 2) {
        switch (W(i) | (W(i + 1) << 8)) {
            // Send out either fighter and slide the trainer out of view.
            case 0x4ac3:
            case 0x4ac9:
            case 0x4d62:
            case 0x4d73:
            case 0x4d89:
            case 0x4d91:
            case 0x47c2:
            // Attack and capture.
            case 0x4d97:
            case 0x7917:
            case 0x7911:
            case 0x78fc:
            case 0x794e:
                return true;
            // Recall, fainting and return of the defeated trainer.
            case 0x4155:
            case 0x496d:
            case 0x4dcf:
            case 0x4de8:
            case 0x4931:
            case 0x45d8:
            case 0x45e7:
            case 0x46f0:
            case 0x48bb:
                if (g.bank == 0x0f)
                    return true;
                break;
            // A critical hit can replace the attack message during this
            // pause. Keep new text, only suppress the old action description.
            case 0x591b:
            case 0x591e:
            case 0x69b4:
            case 0x69b7:
                if (yellow_word(1, 16, "used ") || yellow_word(1, 16, "thrashing") ||
                    yellow_word(1, 16, "attack continues"))
                    return true;
                break;
            case 0x4288:
                if (yellow_waiting_at(0x46eb) || yellow_waiting_at(0x48b6))
                    return true;
                break;
        }
    }
    return false;
}

static int battle_ink(int a, int b, int c, int d) {
    static const uint8_t ink[] = {0, 4, 11, 16};
    int coverage = ink[a] + ink[b] + ink[c] + ink[d];
    // Keep thin black contours where they meet pure white.
    int black = (a == 3) + (b == 3) + (c == 3) + (d == 3);
    if (black >= 2 || (black && (!a || !b || !c || !d)))
        return 64;
    return coverage;
}

static int attack_shade(uint8_t pixel, int hidden, int mask) {
    return (pixel & hidden) ? 0 : (pixel & 3) ^ mask;
}

static void battle_pixel(int x, int y, int ink, bool invert) {
    static const uint8_t thresholds[4][4] = {
        {0, 8, 2, 10}, {12, 4, 14, 6},
        {3, 11, 1, 9}, {15, 7, 13, 5},
    };
    unsigned brightness = 3 - (ink * 3 + 32) / 64;
    if (invert)
        brightness = 3 - brightness;
    shade_px(x, y, (ink <= 4 * thresholds[y & 3][x & 3]) ^ invert, brightness);
}

static bool battle_entering(void) {
    if (g.bank != 0x0f)
        return false;
    if (g.pc >= 0x40c4 && g.pc < 0x40de)
        return true;
    for (int i = g.sp; i >= 0xdf00 && i < 0xdfff; i += 2) {
        unsigned addr = W(i) | (W(i + 1) << 8);
        if (addr == 0x40ca || addr == 0x40d3 || addr == 0x40d6)
            return true;
    }
    return false;
}

static int entrance_shade(int x, int y, bool player, int mask) {
    if (x < 0 || x >= 160 || y < 0 || y >= (player ? 96 : 56))
        return 0;
    uint8_t pixel = g.frame[y][x];
    // The trainer's head is an OBJ above the scanline scroll split.
    // Below that line the lower part comes from the scrolling background.
    if (((pixel & 32) == 0) != (player && y < 64))
        return 0;
    return (pixel & 3) ^ mask;
}

static int entrance_ink(int x, int right, int y, int bottom, bool player, int mask) {
    return battle_ink(entrance_shade(x, y, player, mask), entrance_shade(right, y, player, mask),
                      entrance_shade(x, bottom, player, mask), entrance_shade(right, bottom, player, mask));
}

enum {
    fighter_width = 34,
    lane_width = WIDTH - 2 * fighter_width,
    foe_column = WIDTH - fighter_width,
    sprite_width = 56,
    source_height = HEIGHT * sprite_width / fighter_width,
    player_top = 96 - source_height,
};

static int battle_edge(int i) {
    return i * sprite_width / fighter_width;
}

static int foe_edge(int i) {
    // Offset by a whole number of sprite widths so division rounds down
    // on both sides of the foe's anchor.
    return 96 + battle_edge(i - foe_column + 2 * fighter_width) - 2 * sprite_width;
}

static void battle_entrance(void) {
    // The Game Boy slides two layers horizontally. Anchor each one to
    // its final position so the middle of the screen cannot bend the motion.
    bool invert = (g.io[0x47] & 3) >= 2;
    int mask = invert ? 3 : 0;
    for (int y = 0; y < HEIGHT; y++) {
        int top = battle_edge(y), bottom = battle_edge(y + 1) - 1;
        for (int x = 0; x < WIDTH; x++) {
            int foe = entrance_ink(foe_edge(x), foe_edge(x + 1) - 1, top, bottom, false, mask);
            int player = entrance_ink(8 + battle_edge(x), 7 + battle_edge(x + 1),
                                      top + player_top, bottom + player_top, true, mask);
            battle_pixel(x, y, foe > player ? foe : player, invert);
        }
    }
}

void yellow_battle_action(void) {
    if (battle_entering()) {
        battle_entrance();
        return;
    }

    bool foe = T(1, 3) == 0x74 && T(10, 3) == 0x78;
    bool player = T(9, 11) == 0x6f && T(18, 11) == 0x77;
    // Attack effects reuse the working tilemap before the visible window
    // changes. Check the actual window too, with its 32-tile row stride.
    if ((g.io[0x40] & 0x60) == 0x60 && !g.io[0x4a] && g.io[0x4b] == 7) {
        const uint8_t *map = g.vram + 0x1c00;
        foe |= map[3 * 32 + 1] == 0x74 && map[3 * 32 + 10] == 0x78;
        player |= map[11 * 32 + 9] == 0x6f && map[11 * 32 + 18] == 0x77;
    }
    // Remove the unreadable duplicate HUD from the two corners. Effect
    // sprites in front of the HUD are still part of the action.
    for (int i = 0; i < WIDTH; i++) {
        // Keep both fighters proportionate. Spend fewer columns on the
        // lane between them, where traveling battle effects still pass.
        int lane = i - fighter_width;
        int x, next_x, top;
        if (i < fighter_width) {
            x = 8 + battle_edge(i);
            next_x = 8 + battle_edge(i + 1);
            top = player_top;
        } else if (lane < lane_width) {
            x = 64 + lane * 32 / lane_width;
            next_x = 64 + (lane + 1) * 32 / lane_width;
            top = player_top * (2 * (lane_width - lane) - 1) / (2 * lane_width);
        } else {
            x = foe_edge(i);
            next_x = foe_edge(i + 1);
            top = 0;
        }
        int right = next_x - 1;
        for (int j = 0; j < HEIGHT; j++) {
            int y = top + battle_edge(j);
            int bottom = top + battle_edge(j + 1) - 1;
            const uint8_t *a = g.frame[y], *b = g.frame[bottom];
            // Flashes can invert part of a frame. An effect can cover either edge.
            bool invert = (g.bg_palette[y] & 2) != 0;
            bool hud = (foe && x < 88 && y < 32) || (player && x >= 72 && y >= 55);
            // Suppress background samples individually where effects overlap the HUD.
            int hidden = hud ? 32 : 0;
            int mask = invert ? 3 : 0;
            int ink = battle_ink(attack_shade(a[x], hidden, mask), attack_shade(a[right], hidden, mask),
                                 attack_shade(b[x], hidden, mask), attack_shade(b[right], hidden, mask));
            // Keep narrow effect sprites visible through the compressed lane.
            if (lane >= 0 && lane < lane_width) {
                for (int col = x; col <= right; col++) {
                    if ((!(a[col] & 32) && (((a[col] & 3) ^ mask) >= 2)) ||
                        (!(b[col] & 32) && (((b[col] & 3) ^ mask) >= 2)))
                        ink = 64;
                }
            }
            battle_pixel(i, j, ink, invert);
        }
    }
}

void yellow_fight(int x, int y) {
    int hp[] = {yellow_be(0xcfe5), yellow_be(0xd014)}, max[] = {yellow_be(0xcff3), yellow_be(0xd022)};
    int width = (max[0] > 99 || max[1] > 99) ? 24 : 32;
    const char *status[] = {yellow_condition(W(0xcfe8), hp[0]), yellow_condition(W(0xd017), hp[1])};
    if (*status[0] || (*status[1] && max[1]))
        width -= 10;
    char val[18];
    for (int i = 0; i < 2; i++) {
        if (i && W(0xd059) == 1) {
            text(0, 9, "OLD MAN DEMO", 1, 0);
            continue;
        }
        if (i && !max[1] && !W(0xd162)) {
            text(0, 9, "OAK", 1, 0);
            continue;
        }
        text(0, 1 + i * 8, i ? "YOU" : "FOE", 1, 0);
        bar(15, 1 + i * 8, width, hp[i], max[i], 0);
        text(16 + width, 1 + i * 8, status[i], 1, 0);
        snprintf(val, sizeof val, "%d/%d", hp[i], max[i]);
        righttext(1 + i * 8, val, 1, 0);
    }
    rect(0, 16, 72, 1, 0);
    text(6, 20, "FIGHT", 0, 0);
    text(45, 20, "PKMN", 0, 0);
    text(6, 31, "ITEM", 0, 0);
    text(45, 31, "RUN", 0, 0);
    text(x > 12 ? 39 : 0, y > 14 ? 31 : 20, ">", 0, 0);
}

void yellow_moves(int sel) {
    char s[24];
    for (int i = 0; i < 4; i++) {
        yellow_field(s, 6, 13 + i, 13);
        yellow_row(i, s, i == sel);
        if (T(5, 13 + i) == 236)
            rect(0, i * 8 + 7, 72, 1, 0);
    }
    if (W(0xcc35) && W(0xcc35) <= 4 && sel >= 0 && sel < 4)
        snprintf(s, sizeof s, "SWAP %u>%d", W(0xcc35), sel + 1);
    else
        yellow_field(s, 1, 10, 9);
    yellow_detail(s);
    yellow_field(s, 1, 11, 9);
    righttext(35, s, 1, 0);
}

void yellow_safari(int x, int y) {
    char s[24];
    yellow_field(s, 1, 0, 11);
    yellow_row(0, s, 0);
    snprintf(s, sizeof s, "L%u", W(0xcff2));
    righttext(1, s, 1, 0);
    yellow_field(s, 6, 14, 3);
    text(1, 10, "BALLS", 1, 0);
    righttext(10, s, 1, 0);
    rect(0, 16, 72, 1, 0);
    text(6, 20, "BALL", 0, 0);
    text(45, 20, "BAIT", 0, 0);
    text(6, 31, "ROCK", 0, 0);
    text(45, 31, "RUN", 0, 0);
    text(x > 8 ? 39 : 0, y > 14 ? 31 : 20, ">", 0, 0);
}
