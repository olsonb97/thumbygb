#include "layout.h"

void yellow_alert(void) {
    if (!field_alert())
        return;
    // Keep the full bubble on the actor's side of the screen. The original
    // 16x16 object uses a transparent color 0 and the OBJ palette.
    int x = g.oam[1] - 44, y = g.oam[0] - 64;
    const struct FieldView *v = &g.field;
    if (v->scaled) {
        x = v->left + (g.oam[1] - v->x[0]) * v->width / (v->x[v->width] - v->x[0]) - 8;
        y = (g.oam[0] - 8 - v->y[0]) * HEIGHT / (v->y[HEIGHT] - v->y[0]) - 8;
    }
    if (y < 0)
        y = 0;
    if (y > 24)
        y = 24;
    if (x < 44 && x + 16 > 28)
        x = x < 28 ? 10 : 46;
    if (x < v->left)
        x = v->left;
    if (x > WIDTH - v->left - 16)
        x = WIDTH - v->left - 16;
    for (int k = 0; k < 4; k++) {
        const uint8_t *p = g.vram + 16 * (248 + k);
        int palette = g.io[(g.oam[4 * k + 3] & 16) ? 0x49 : 0x48];
        for (int j = 0; j < 8; j++)
            for (int i = 0; i < 8; i++) {
                int color = ((p[2 * j] >> (7 - i)) & 1) | (((p[2 * j + 1] >> (7 - i)) & 1) << 1);
                if (color) {
                    unsigned shade = (palette >> (2 * color)) & 3;
                    shade_px(x + 8 * (k % 2) + i, y + 8 * (k / 2) + j, shade < 2, 3 - shade);
                }
            }
    }
}

void yellow_boulder_edges(void) {
    if (!(W(0xd727) & 1))
        return; // Strength is active on this map.
    for (int i = 1; i <= W(0xd4e0) && i < 16; i++) {
        int a = 0xc100 + i * 16, y = W(a + 4);
        if (W(a) != 0x49 || W(a + 2) == 255 || W(a + 6) != 64)
            continue;
        if (!((y >= 28 && y <= 36) || (y >= 84 && y <= 92)))
            continue;
        if (g.field.scaled && y + 8 >= g.field.y[0] && y + 8 < g.field.y[HEIGHT])
            continue;
        // The vertical destination is two tiles from the player, just
        // outside the 40-pixel crop. The sprite disappears on a pit drop.
        for (int j = 0; j < 5; j++) {
            int yy = y < 48 ? j : 39 - j;
            rect(34 - j, yy, 4 + 2 * j, 1, 1);
            if (j < 4)
                rect(35 - j, yy, 2 + 2 * j, 1, 0);
        }
    }
}

bool yellow_separator(void) {
    // Bill walks into the upper chamber, and later exits from a second
    // chamber. Between those walks the machine has four sound cues and
    // no visible action. Show their progress even on a muted build.
    int script = W(0xd660), step = 0;
    if (script == 4 && g.bank == 7) {
        for (int i = g.sp; i >= 0xdf00 && i < 0xdfff; i += 2) {
            int pc = W(i) | (W(i + 1) << 8);
            if (pc >= 0x6575 && pc <= 0x65a4) {
                step = 1 + (pc >= 0x6582) + (pc >= 0x658f) + (pc >= 0x659c);
                break;
            }
        }
    }
    if (!step && !(W(0xcd6b) && (script == 3 || (script >= 5 && script <= 8))))
        return false;
    yellow_page(VIEW_SEPARATOR);
    yellow_sample_window(8, 0, 144, 80, 0, 0, 72, 40, 6);
    if (step) {
        rect(0, 32, 72, 8, 1);
        yellow_detail("WORKING");
        for (int i = 0; i < 4; i++)
            rect(33 + 10 * i, 35, 8, i < step ? 5 : 1, 0);
    }
    return true;
}

// Automatic walks frame both ends of the path independently of overworld zoom.
bool yellow_field_shot(void) {
    unsigned map = W(0xd35d), lock = W(0xcd6b);
    if (lock != 255 && !(map == 40 && W(0xd5ef) == 20 && lock == 252))
        return false;
    int x = 8, y = -1;
    if ((W(0xd72f) & 1) && (W(0xd732) & 8) && !field_alert()) {
        // A trainer has spotted the player. Use the walking direction of
        // the trainer, independent of the direction the player faces.
        unsigned direction = W(0xcd3f);
        if ((direction == 8 || direction == 12) && W(0xcd3e) <= 48) {
            // A short horizontal approach still fits at native size.
            yellow_page(VIEW_SCRIPT);
            yellow_crop(direction == 8 ? 56 : 16, 48, 72, 40, 0, 0);
            return true;
        }
        if (direction == 0)
            y = 0;
        else if (direction == 4)
            y = 56;
        else if (direction == 8) {
            x = 16;
            y = 28;
        } else if (direction == 12) {
            x = 0;
            y = 28;
        }
    } else
        switch (map) {
            case 40: { // Oak's lab, first visit and parcel delivery
                unsigned step = W(0xd5ef);
                if (step == 2 || step == 3 || step == 13)
                    y = 0;
                else if (step == 16 || step == 20 || step == 21)
                    y = 54;
                break;
            }
            case 1:
                if (W(0xd5f3) == 10)
                    y = 56;
                break; // Viridian tutorial
            case 3:
            case 96: { // Cerulean bridge and S.S. Anne
                unsigned step = map == 3 ? W(0xd60e) : W(0xd664);
                if (step == 1)
                    y = 0;
                else if (step == 3)
                    y = 56;
                break;
            }
            case 33: // Route 22, both rival encounters
                if ((W(0xd72f) & 1) && W(0xd609) < 7) {
                    x = 0;
                    y = 28;
                }
                break;
            case 143:
                if (W(0xd62a) == 2) {
                    x = 16;
                    y = 42;
                }
                break; // Pokémon Tower
            case 212:  // Silph Co. 7F
                if (W(0xd647) == 3 || W(0xd647) == 5)
                    y = 56;
                break;
            case 235:
                if (W(0xd658) == 4)
                    y = 0;
                break; // Giovanni on 11F
            case 120:  // Oak entering and leaving the Champion's room
                if (W(0xd64b) == 5)
                    y = 56;
                else if (W(0xd64b) == 8)
                    y = 0;
                break;
        }
    if (y < 0)
        return false;
    yellow_page(VIEW_SCRIPT);
    yellow_sample_window(x, y, 144, 80, 0, 0, 72, 40, 6);
    return true;
}

void yellow_field_crop(void) {
    if ((W(0xd35d) == 82 || W(0xd35d) == 232) && g.io[0x47] == 0xfe) {
        // Keep Rock Tunnel's thin highlights and the player visible before Flash.
        const struct FieldView *v = &g.field;
        lcd_clear(false);
        for (int y = 0; y < HEIGHT; y++)
            for (int x = 0; x < v->width; x++) {
                bool lit = false;
                for (int sy = v->y[y]; sy < v->y[y + 1] && !lit; sy++)
                    for (int sx = v->x[x]; sx < v->x[x + 1]; sx++) {
                        int p = g.frame[sy][sx];
                        if ((p & 3) < 3 || (sx >= 64 && sx < 80 && sy >= 60 && sy < 76 && !(p & 32))) {
                            lit = true;
                            break;
                        }
                    }
                if (lit)
                    px(v->left + x, y, 1);
            }
    } else if (g.field.scaled)
        draw_scaled_field();
    else
        yellow_crop(36, 48, 72, 40, 0, 0);
}
