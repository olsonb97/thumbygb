#include "layout.h"
#include <stdio.h>

const char *yellow_condition(unsigned flags, unsigned hp) {
    if (!hp)
        return "FNT";
    if (flags & 7)
        return "SLP";
    if (flags & 8)
        return "PSN";
    if (flags & 16)
        return "BRN";
    if (flags & 32)
        return "FRZ";
    if (flags & 64)
        return "PAR";
    return "";
}

void yellow_party(int sel) {
    int count = W(0xd162);
    if (count > 6 || !count)
        return;
    if (sel < 0 || sel >= count)
        sel = 0;
    int top = sel >= 4 ? sel - 3 : 0;
    char names[4][12] = {0}, line[24];
    int longest = 0;
    for (int n = top; n < count && n < top + 4; n++) {
        for (int j = 0; j < 10; j++) {
            uint8_t id = W(0xd2b4 + 11 * n + j);
            if (id == 0x50)
                break;
            names[n - top][j] = yellow_letter(id);
            if (j >= longest)
                longest = j + 1;
        }
    }
    int x = longest > 7 ? longest * 6 + 1 : 48;
    int teach = yellow_word(12, 1, "ABLE") || yellow_word(12, 1, "NOT ABLE");
    int swap = W(0xd07c) == 4 ? W(0xcc35) : 0;
    for (int n = top; n < count && n < top + 4; n++) {
        int a = 0xd16a + 44 * n, hp = yellow_be(a + 1), max = yellow_be(a + 34);
        // The stored HP jumps to its final value before the bar fills.
        // Read the live digits from the selected row during treatment.
        int y = 1 + 2 * n;
        if (n == sel && W(0xd07c) == 1 && T(0, y) == 236 && T(16, y) == 243 && T(15, y) >= 246) {
            int shown = 0;
            for (int k = 13; k <= 15; k++)
                if (T(k, y) >= 246)
                    shown = shown * 10 + T(k, y) - 246;
            if (shown <= max)
                hp = shown;
        }
        yellow_row(n - top, names[n - top], sel == n);
        if (teach) {
            int ok = yellow_word(12, 1 + 2 * n, "ABLE");
            bool stone = yellow_word(1, 14, "Use item");
            // The original starter refuses the stone even when Yellow
            // prints ABLE. Other Pikachu may have a different trainer.
            bool refuses = stone && ok && W(a) == 0x54 && yellow_be(a + 12) == yellow_be(0xd358) &&
                           !memcmp(&W(0xd272 + 11 * n), &W(0xd157), 5);
            bool known = ok && !stone && W(0xd07c) == 3 && W(0xd0df) && memchr(&W(a + 8), W(0xd0df), 4);
            righttext((n - top) * 8 + 1, known ? "*" : ok && !refuses ? "+" : "-", 0, sel == n);
            if (n == sel) {
                if (refuses)
                    yellow_detail("REFUSES STONE");
                else if (!stone && W(0xd07c) == 3 && W(0xd0df)) {
                    char move[13] = {0};
                    for (int k = 0; k < 12 && W(0xd035 + k) != 80; k++)
                        move[k] = yellow_letter(W(0xd035 + k));
                    yellow_detail(known ? "KNOWS" : ok ? "TEACH" : "CAN'T");
                    righttext(35, move, 1, 0);
                } else
                    yellow_detail(!ok ? "NOT ABLE" : stone ? "CAN EVOLVE" : "CAN LEARN");
            }
            continue;
        }
        bar(x, (n - top) * 8 + 1, 71 - x, hp, max, sel == n);
        if (n + 1 == swap)
            rect(0, (n - top) * 8 + 7, 72, 1, 0);
        if (n == sel) {
            if (swap)
                snprintf(line, sizeof line, "MOVE %u>%d", swap, n + 1);
            else if (W(0xd07c) == 1)
                snprintf(line, sizeof line, "USE %s", yellow_condition(W(a + 4), hp));
            else if (W(0xd07c) == 2 && yellow_word(1, 14, "Bring out"))
                snprintf(line, sizeof line, "SEND %s", yellow_condition(W(a + 4), hp));
            else
                snprintf(line, sizeof line, "L%u %s", W(a + 33), yellow_condition(W(a + 4), hp));
            yellow_detail(line);
            snprintf(line, sizeof line, "HP%d/%d", hp, max);
            righttext(35, line, 1, 0);
        }
    }
}

// The parent menu's hollow cursor and first two letters survive the
// right-hand list. The same list and quantity picker serve several actions.
static const char *operation(void) {
    if (T(1, 2) == 236 && yellow_word(2, 2, "WI"))
        return "WITHDRAW";
    if (T(1, 4) == 236 && yellow_word(2, 4, "DE"))
        return "DEPOSIT";
    if (T(1, 6) == 236 && yellow_word(2, 6, "RE"))
        return "RELEASE";
    if (T(1, 6) == 236 && yellow_word(2, 6, "TO"))
        return "TOSS";
    if (T(14, 13) == 236 && yellow_word(15, 13, "TOSS"))
        return "TOSS";
    if (T(1, 1) == 236 && yellow_word(2, 1, "BU"))
        return "BUY";
    if (T(1, 3) == 236 && yellow_word(2, 3, "SE"))
        return "SELL";
    return "";
}

void yellow_list(int cy) {
    char s[24], more[24];
    int offset = W(0xcc36);
    const char *action = operation();
    for (int j = 0; j < 4; j++) {
        int y = 4 + j * 2;
        yellow_field(s, 6, y, 13);
        if (!s[0])
            continue;
        yellow_row(j, s, cy == y);
        if (!W(0xcf93) && offset + j < 20 && strcmp(s, "CANCEL")) {
            snprintf(more, sizeof more, "%02d", offset + j + 1);
            righttext(j * 8 + 1, more, 1, cy == y);
        }
        if (T(5, y) == 236)
            rect(0, 8 * j + 7, 72, 1, 0);
        if (y != cy || !strcmp(s, "CANCEL"))
            continue;
        yellow_field(s, 6, y + 1, 13);
        if (W(0xcf93) == 4) {
            yellow_detail(yellow_word(1, 14, "BADGE") ? "BADGE INFO" : "FLOOR");
        } else if (W(0xcf92)) {
            int x = *action ? text(0, 35, action, 1, 0) + 4 : 0;
            text(x, 35, s, 1, 0);
            snprintf(more, sizeof more, "$%02X%02X%02X", W(0xd346), W(0xd347), W(0xd348));
            righttext(35, more, 1, 0);
        } else if (!W(0xcf93) && offset + j < 20) {
            bool team = W(0xcf8a) == 0x62 && W(0xcf8b) == 0xd1;
            int a = team ? 0xd16a + 44 * (offset + j) : 0xda95 + 33 * (offset + j);
            int level = W(a + (team ? 33 : 3)), box = (W(0xd59f) & 127) + 1;
            const char *status = yellow_condition(W(a + 4), yellow_be(a + 1));
            yellow_detail(action);
            if (*status)
                snprintf(more, sizeof more, "L%d %s", level, status);
            else
                snprintf(more, sizeof more, "B%d L%d", box, level);
            righttext(35, more, 1, 0);
        } else {
            if (W(0xcc35)) {
                snprintf(more, sizeof more, "SWAP %u>%d", W(0xcc35), offset + j + 1);
                yellow_detail(more);
            } else
                yellow_detail(action);
            if (s[0] == 'X') {
                snprintf(more, sizeof more, "QTY %.6s", s + 1);
                righttext(35, more, 1, 0);
            } else if (*s)
                righttext(35, s, 1, 0);
        }
    }
}

bool yellow_binary_choice(int x, int y) {
    if (x < 0 || x > 16)
        return false;
    // The prize list ends in NO THANKS. Matching the prefix alone would
    // turn that row into a spurious confirmation prompt.
    bool yes = yellow_word(x + 1, y, "YES");
    if (!yes && !yellow_word(x + 1, y, "NO"))
        return false;
    const char *other = yes ? "NO" : "YES";
    return (y >= 2 && yellow_word(x + 1, y - 2, other)) || (y < 16 && yellow_word(x + 1, y + 2, other));
}

void yellow_dialog(int cy, int cx, int line, bool alt) {
    if (alt) {
        char s[24];
        int width = cy < 12 ? 18 : cx - 2;
        bool daycare_payment = W(0xd35d) == 0x48 && T(11, 0) == 121 && yellow_word(13, 0, "MONEY");
        if (daycare_payment) {
            unsigned money = 0;
            for (unsigned a = 0xd346; a <= 0xd348; a++) {
                unsigned digits = W(a);
                money = money * 100 + (digits >> 4) * 10 + (digits & 15);
            }
            snprintf(s, sizeof s, "$%u", money);
            text(0, 0, "CASH", 1, 0);
            righttext(0, s, 1, 0);
            rect(0, 6, 72, 1, 0);
        }
        yellow_field(s, 1, line, width);
        text(0, daycare_payment ? 9 : 3, s, 1, 0);
        yellow_field(s, 1, line + 2, width);
        text(0, daycare_payment ? 17 : 13, s, 1, 0);
        rect(0, 23, 72, 1, 0);
        bool yes = yellow_word(cx + 1, cy, "YES");
        if ((!yes && cy < 16 && yellow_word(cx + 1, cy + 2, "YES")) ||
            (yes && cy >= 2 && yellow_word(cx + 1, cy - 2, "NO")))
            text(2, 29, yes ? " NO  >YES" : ">NO   YES", 0, 0);
        else
            text(2, 29, yes ? ">YES  NO" : " YES >NO", 0, 0);
        return;
    }
    // Yellow toggles the last source tile between space and its prompt.
    // Keep it out of wrapping, even when there is no text on the second line.
    // The final 8x8 cell of the OLED is reserved in both phases.
    const bool prompt = T(18, line + 2) == 238;
    int src[44] = {0}, pos = 0;
    for (int j = 0; j < 2; j++) {
        int y = line + j * 2, end = j && prompt ? 17 : 18;
        while (end > 0 && T(end, y) == 127)
            end--;
        if (j && pos % 9 && end)
            pos++;
        for (int x = 1; x <= end;) {
            int last = x;
            if (T(x, y) != 127)
                while (last <= end && T(last, y) != 127)
                    last++;
            else
                last++;
            int count = last - x;
            if (count <= 9 && pos % 9 + count > 9)
                pos += 9 - pos % 9;
            if (T(x, y) == 127 && pos % 9 == 0) {
                x++;
                continue;
            }
            while (x < last) {
                if (pos < 44)
                    src[pos] = y * 20 + x;
                pos++;
                x++;
            }
        }
    }
    if (pos > 44) {
        // Four rows always hold all 36 original characters.
        for (pos = 0; pos < 36 - prompt; pos++)
            src[pos] = (line + 2 * (pos / 18)) * 20 + 1 + pos % 18;
    }
    for (int i = 0; i < pos; i++)
        if (src[i] > 0 && src[i] < 360) {
            yellow_tile(W(0xc3a0 + src[i]), 8 * (i % 9), 8 * (i / 9));
        }
    if (prompt)
        yellow_tile(238, 64, 32);
}

void yellow_naming(int x, int y) {
    // Show who is being named until the first letter is entered. Keep
    // lowercase, punctuation and special symbols from the actual font.
    int n = 10;
    while (n && T(9 + n, 2) == 127)
        n--;
    if (!n) {
        if (yellow_word(1, 3, "NICKNAME")) {
            char species[12];
            yellow_field(species, 4, 1, 10);
            text(0, 1, "NAME", 1, 0);
            righttext(1, species, 1, 0);
        } else if (yellow_word(0, 1, "YOUR"))
            text(0, 0, "YOUR NAME?", 0, 0);
        else
            text(0, 0, "RIVAL NAME?", 0, 0);
    } else
        for (int i = 0; i < n; i++)
            yellow_tile(T(10 + i, 2), i * (n > 9 ? 7 : 8), 0);
    int cursor = (y - 5) / 2, base = cursor > 2 ? cursor - 2 : 0;
    if (base > 2)
        base = 2;
    for (int i = 0; i < 3; i++)
        for (int j = 0; j < 9; j++) {
            int tx = j * 2 + 2, ty = 5 + (base + i) * 2;
            yellow_tile(T(tx, ty), j * 8, 8 + i * 8);
            if (tx == x + 1 && ty == y)
                for (int a = 0; a < 8; a++)
                    lcd_invert_byte(j * 8 + a + WIDTH * (1 + i));
        }
    yellow_detail(y >= 15 ? ">CASE    START:END" : " CASE    START:END");
}

void yellow_menu(int x, int y) {
    if (yellow_word(2, 2, "SLP") && yellow_word(7, 2, "BRN") && yellow_word(7, 6, "QUIT")) {
        for (int i = 0; i < 6; i++) {
            char s[6];
            int col = 2 + 5 * (i % 2), line = 2 + 2 * (i / 2);
            int selected = col == x + 1 && line == y;
            int left = 36 * (i % 2), top = 10 * (i / 2);
            if (selected)
                rect(left, top, 36, 9, 0);
            yellow_field(s, col, line, 4);
            text(left + 3, top + 1, s, 0, selected);
        }
        yellow_detail("STATUS GUIDE");
        return;
    }
    int first = y, last = y, step = 2;
    if (y + 1 < 18 && T(x, y + 1) == 127 && T(x + 1, y + 1) >= 128)
        step = 1;
    if (y && T(x, y - 1) == 127 && T(x + 1, y - 1) >= 128)
        step = 1;
    while (first >= step && T(x + 1, first - step) >= 128 &&
           (T(x, first - step) == 127 || T(x, first - step) == 236))
        first -= step;
    while (last + step < 18 && T(x + 1, last + step) >= 128 &&
           (T(x, last + step) == 127 || T(x, last + step) == 236))
        last += step;
    int at = (y - first) / step, count = 1 + (last - first) / step, top = at > 3 ? at - 3 : 0;
    char s[24];
    for (int i = top; i < count && i < top + 4; i++) {
        int sy = first + i * step;
        yellow_field(s, x + 1, sy, 19 - x);
        if (!strcmp(s, "PMLEAGUE"))
            strcpy(s, "PKMN LEAGUE");
        yellow_row(i - top, s, i == at);
        if (x == 12 && yellow_word(13, sy, "BOX") && T(18, sy) == 120)
            righttext((i - top) * 8, "*", 0, i == at);
    }
    if (count > 4) {
        snprintf(s, sizeof s, "%d/%d", at + 1, count);
        righttext(35, s, 1, 0);
    }
    if (x == 12 && yellow_word(13, y, "BOX"))
        yellow_detail("* OCCUPIED");
    if (x == 5 && y >= 8 && y < 12 && W(0xcf91) < 6 && yellow_word(1, 14, "Which move")) {
        int id = W(0xd172 + 44 * W(0xcf91) + y - 8);
        bool hm = id == 15 || id == 19 || id == 57 || id == 70 || id == 148;
        yellow_detail(hm ? "HM - CAN'T FORGET" : "FORGET WHICH MOVE?");
    }
    if (x == 1 && yellow_word(1, 14, "WHICH TECHNIQUE?"))
        yellow_detail("MIMIC WHICH MOVE?");
    if ((x == 14 && yellow_word(15, 11, "USE")) || (x == 10 && T(4, 2) == 121)) {
        for (int j = 4; j <= 10; j += 2)
            if (T(5, j) == 236) {
                yellow_field(s, 6, j, 13);
                yellow_detail(s);
                break;
            }
    }
    if (x == 5 && y >= 8 && y < 12 && W(0xcf91) < 6 &&
        (yellow_word(1, 14, "Restore PP") || yellow_word(1, 14, "Raise PP"))) {
        yellow_detail(yellow_word(1, 14, "Raise PP") ? "RAISE PP" : "RESTORE PP");
        snprintf(s, sizeof s, "PP %u", W(0xd187 + 44 * W(0xcf91) + y - 8) & 63);
        righttext(35, s, 1, 0);
    }
    if (x == 1 && yellow_word(12, 0, "COIN") && yellow_word(1, 14, "Which prize")) {
        yellow_field(s, 13, 1, 4);
        yellow_detail("OWN");
        text(16, 35, s, 1, 0);
        if (y < 10) {
            yellow_field(s, 13, y + 1, 4);
            text(38, 35, "PAY", 1, 0);
            righttext(35, s, 1, 0);
        }
    }
    if (x == 11 && yellow_word(1, 3, "BALL")) {
        char count[10];
        yellow_field(count, 5, 3, 3);
        yellow_field(s, 1, 1, 7);
        yellow_detail(s);
        text(32, 35, count, 1, 0);
    }
    if (x == 1 && yellow_word(2, 8, "CHANGE BOX")) {
        snprintf(s, sizeof s, "BOX %u", (W(0xd59f) & 127) + 1);
        yellow_detail(s);
    }
    if (x == 1 && yellow_word(1, 14, "Give her which"))
        yellow_detail("GIVE WHICH DRINK?");
    if (x == 1 && yellow_word(2, 2, "BICYCLE") && T(8, 3) == 240 && y == 2) {
        yellow_field(s, 8, 3, 8);
        yellow_detail("COST");
        righttext(35, s, 1, 0);
    } else if (x == 1 && yellow_word(2, 5, "FRESH WATER") && y < 11) {
        yellow_field(s, 9, y + 1, 4);
        yellow_detail(s);
        yellow_field(s, 12, 1, 7);
        righttext(35, s, 1, 0);
    } else if (x == 1 && yellow_word(13, 0, "MONEY")) {
        yellow_field(s, 12, 1, 7);
        yellow_detail("MONEY");
        righttext(35, s, 1, 0);
    }
}

void yellow_data_card(int mode) {
    char s[24], t[24];
    if (mode == 1 || mode == 5) {
        for (int i = 0; i < 4; i++) {
            yellow_field(s, 5, (mode == 1 ? 9 : 2) + i * 2, 14);
            if (i == 3 && strlen(s) >= 4)
                s[strlen(s) - 3] = ':';
            yellow_row(i, s, 0);
        }
        yellow_detail(mode == 1 ? "A CONTINUE  B BACK" : "SAVE GAME");
    } else if (mode == 2) {
        // Boxed Pokémon use the displayed record rather than a party slot.
        yellow_field(s, 9, 1, 10);
        text(0, 0, s, 1, 0);
        yellow_field(s, 12, 2, 7);
        righttext(0, !strcmp(s, "100") ? "L100" : s, 1, 0);
        yellow_field(s, 9, 4, 10);
        text(0, 6, "HP", 1, 0);
        text(12, 6, s, 1, 0);
        yellow_field(s, 16, 6, 3);
        righttext(6, s, 1, 0);
        static const char *const stats[] = {"ATK", "DEF", "SPD", "SPC"};
        for (int i = 0; i < 4; i++) {
            int x = 37 * (i % 2), y = 12 + 8 * (i / 2);
            yellow_field(t, 1, 10 + i * 2, 8);
            text(x, y + 1, stats[i], 1, 0);
            text(x + 34 - 6 * (int)strlen(t), y, t, 0, 0);
        }
        yellow_field(s, 10, 10, 9);
        text(0, 28, s, 1, 0);
        yellow_field(s, 10, 12, 9);
        righttext(28, s, 1, 0);
        yellow_field(s, 10, 16, 9);
        yellow_detail("OT");
        text(12, 35, s, 1, 0);
        yellow_field(s, 10, 14, 9);
        text(44, 35, "ID", 1, 0);
        righttext(35, s, 1, 0);
    } else if (mode == 3) {
        yellow_field(s, 9, 1, 10);
        rect(0, 0, 72, 7, 0);
        text(0, 1, s, 1, 1);
        yellow_field(s, 3, 7, 3);
        text(52, 1, "NO", 1, 1);
        righttext(1, s, 1, 1);
        for (int i = 0; i < 4; i++) {
            yellow_field(s, 2, 9 + i * 2, 16);
            yellow_field(t, 12, 10 + i * 2, 7);
            text(0, 8 + i * 6, s, 1, 0);
            righttext(8 + i * 6, t, 1, 0);
        }
        yellow_field(s, 9, 4, 10);
        yellow_detail("XP");
        text(11, 35, s, 1, 0);
        yellow_field(t, 9, 6, 5);
        snprintf(s, sizeof s, "+%.5s", t);
        righttext(35, s, 1, 0);
    } else {
        for (int i = 0; i < 3; i++) {
            yellow_field(s, 2, 2 + i * 2, 13);
            char *value = strchr(s, '/');
            if (!value) {
                yellow_row(i, s, 0);
                continue;
            }
            *value++ = 0;
            while (*value == ' ')
                value++;
            text(0, 1 + i * 8, s, 1, 0);
            righttext(i * 8, value, 0, 0);
        }
        unsigned v = W(0xd355), n = 0;
        for (; v; v >>= 1)
            n += v & 1;
        for (int i = 0; i < 8; i++) {
            bool have = (W(0xd355) >> i) & 1;
            char id[2] = {'1' + i, 0};
            if (have)
                rect(1 + i * 9, 25, 7, 8, 0);
            text(3 + i * 9, 26, id, 1, have);
        }
        snprintf(s, sizeof s, "BADGES %u", n);
        yellow_detail(s);
    }
}

void yellow_quantity(void) {
    char s[24];
    for (int y = 4; y <= 10; y += 2)
        if (T(5, y) == 236) {
            yellow_field(s, 6, y, 13);
            yellow_row(0, s, 0);
            break;
        }
    yellow_row(1, operation(), 0);
    for (int y = 1; y < 17; y++)
        for (int x = 1; x <= 16; x++)
            if (T(x, y) == 241 && T(x - 1, y) == 124 && T(x + 1, y) >= 246) {
                yellow_field(s, x, y, 19 - x);
                yellow_row(2, s, 1);
            }
    yellow_detail("U/D   A OK  B BACK");
}

bool yellow_choosing_quantity(int line) {
    // DisplayChooseQuantityMenu periodically returns from the joypad
    // routine to refresh the price. Look for the live quantity box as
    // well as the return address. A subsequent YES/NO must take priority.
    if (yellow_waiting_at(0x2c84))
        return true;
    int x = T(7, 10) == 124 ? 8 : 16;
    if (T(x - 1, 10) != 124 || T(x, 10) != 241 || T(x + 1, 10) < 246)
        return false;
    return (g.pc >= 0x2c74 && g.pc < 0x2d28) || !line || yellow_word(1, line, "Take your time") ||
           yellow_word(1, line, "What would you");
}

int yellow_message(void) {
    // ScrollTextUp moves through 13/15 between two 14/16 pages. Reading
    // those rows avoids a one-frame switch to the unadapted game screen.
    for (int row = 14; row >= 13; row--)
        for (int i = 1; i <= 18; i++)
            if (T(i, row) != 127 || T(i, row + 2) != 127)
                return row;
    return 0;
}

void yellow_dex(int x, int y) {
    char s[24], n[24], k[24];
    if (x == 15) {
        yellow_menu(x, y);
        for (int j = 3; j <= 15; j += 2)
            if (T(0, j) == 236) {
                yellow_field(s, 4, j, 10);
                yellow_detail(s);
            }
        return;
    }
    int at = y >= 3 && y <= 15 ? (y - 3) / 2 : 0, top = at > 3 ? at - 3 : 0;
    for (int i = top; i < top + 4; i++) {
        int sy = 3 + i * 2;
        yellow_field(s, 4, sy, 10);
        yellow_row(i - top, s, i == at);
        if (T(3, sy) == 0x72)
            righttext((i - top) * 8, "*", 0, i == at);
    }
    yellow_field(n, 1, 2 + at * 2, 3);
    yellow_field(k, 16, 5, 3);
    snprintf(s, sizeof s, "NO %.3s   OWN %.3s", n, k);
    yellow_detail(s);
}

void yellow_entry(void) {
    char s[24];
    yellow_field(s, 9, 2, 10);
    yellow_row(0, s, 0);
    if (T(13, 6) == 230 && T(1, 11) == 127) {
        // Seen-only entries have no description. Keep the silhouette
        // and the game-provided species classification in that space.
        yellow_sample_window(8, 8, 56, 56, 0, 8, 32, 32, 0);
        yellow_field(s, 4, 8, 3);
        text(34, 10, "NO", 1, 0);
        text(46, 10, s, 1, 0);
        yellow_field(s, 9, 4, 10);
        righttext(18, s, 1, 0);
        righttext(27, "SEEN", 1, 0);
        righttext(35, "A BACK", 1, 0);
        return;
    }
    if (T(18, 16) == 238)
        righttext(0, ">", 0, 0);
    char lines[3][20];
    bool compact = false;
    for (int i = 0; i < 3; i++) {
        yellow_field(lines[i], 1, 11 + i * 2, 18);
        if (strlen(lines[i]) > 12)
            compact = true;
    }
    for (int i = 0; i < 3; i++)
        text(0, (1 + i) * 8 + compact, lines[i], compact, 0);
    yellow_field(s, 9, 6, 8);
    if (T(14, 6) == 0x60)
        s[5] = 39;
    yellow_detail(s);
    yellow_field(s, 11, 8, 8);
    righttext(35, s, 1, 0);
}

static bool route_cell(int tile) {
    return tile == 0x65 || tile == 0x67 || (tile >= 0x6c && tile <= 0x6f);
}

static int mapx(int tx) {
    return 6 + (tx - 2) * 4;
}

static int mapy(int ty) {
    return 9 + (ty - 1) * 28 / 15;
}

void yellow_townmap(void) {
    int fly = yellow_word(0, 0, "To");
    char s[24];
    yellow_field(s, fly ? 3 : 1, 0, fly ? 15 : 18);
    yellow_row(0, s, 0);
    if (yellow_word(3, 9, "AREA UNKNOWN")) {
        yellow_row(2, "AREA UNKNOWN", 0);
        return;
    }
    // Trace the live route tiles. At this scale sampling the terrain in
    // greyscale erases thin roads, city markers and most water routes.
    for (int ty = 1; ty <= 16; ty++)
        for (int tx = 2; tx <= 17; tx++) {
            int id = T(tx, ty), x = mapx(tx), y = mapy(ty);
            if (!route_cell(id))
                continue;
            if (route_cell(T(tx + 1, ty)))
                rect(x, y, 4, 1, 0);
            if (route_cell(T(tx, ty + 1)))
                rect(x, y, 1, mapy(ty + 1) - y, 0);
            if (id == 0x65) {
                rect(x - 1, y - 1, 3, 3, 0);
                px(x, y, 1);
            }
            if (id == 0x6c)
                rect(x - 1, y - 1, 2, 2, 0);
        }
    if (strstr(s, "s NEST")) {
        // These blinking markers are individual 8x8 sprites. The stored
        // town coordinate still points to the player's location.
        for (int i = 0; i < 160; i += 4) {
            int x = g.oam[i + 1], y = g.oam[i];
            if (g.oam[i + 2] != 4 || x < 24 || x > 144 || y < 24 || y > 144)
                continue;
            x = mapx(x / 8 - 1);
            y = mapy(y / 8 - 2);
            rect(x - 2, y - 2, 5, 5, 1);
            rect(x - 1, y - 1, 3, 3, 0);
        }
    } else if (W(0xcee9) != 255) {
        int x = mapx((W(0xcee9) & 15) + 2), y = mapy((W(0xcee9) >> 4) + 1);
        rect(x - 3, y - 3, 7, 7, 1);
        rect(x - 2, y - 2, 5, 5, 0);
        rect(x - 1, y - 1, 3, 3, 1);
        px(x, y, 0);
    }
}

void yellow_level_stats(void) {
    char label[20], value[20];
    for (int i = 0; i < 4; i++) {
        yellow_field(label, 11, 3 + i * 2, 8);
        yellow_field(value, 11, 4 + i * 2, 8);
        text(0, i * 8, label, 0, 0);
        righttext(i * 8, value, 0, 0);
    }
    yellow_field(label, 1, 16, 18);
    yellow_detail(label);
}
