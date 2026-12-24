#include "layout.h"

void yellow_page(int id) {
    if (g.view != id) {
        bool glimpse = (id == VIEW_FIELD || id == VIEW_PORTRAIT || id == VIEW_BATTLE);
        g.scene_start = (glimpse && g.view == VIEW_DIALOGUE) ? g.frames : 0;
    }
    g.view = id;
    g.layout_frame = g.frames;
    memset(g.lcd, 255, sizeof g.lcd);
}

static bool extend_scene(void) {
    if (!g.scene_start)
        return false;
    unsigned duration = g.frames - g.scene_start;
    g.scene_start = 0;
    // Double short scenes between dialogue pages without slowing free play.
    if (!duration || duration > 60)
        return false;
    g.hold_ticks = duration;
    return true;
}

void draw(void) {
    int x = -1, y = -1, battle = W(0xd056) == 1 || W(0xd056) == 2;
    bool box = T(0, 12) == 121 && T(19, 12) == 123 && T(0, 17) == 125;
    int line = box ? yellow_message() : 0;
    bool choice = false;
    // A nested question can leave the old list's solid cursor on screen.
    // Prefer the actual two-option question, then the active menu column.
    for (int i = 0; i < 360; i++)
        if (W(0xc3a0 + i) == 237) {
            int col = i % 20, row = i / 20;
            choice = line && yellow_binary_choice(col, row);
            if (x < 0 || choice || col == W(0xcc25)) {
                x = col;
                y = row;
            }
            if (choice || !line)
                break;
        }
    // Preserve the last readable screen while Paragraph waits for the
    // next line and while the PC or item picker restores its parent.
    if (g.view == VIEW_DIALOGUE && box && x >= 0 && !choice && g.frames - g.layout_frame <= 24 &&
        ((!line && (yellow_waiting_at(0x189c) || yellow_waiting_at(0x3c45))) ||
         (line && (yellow_waiting_at(0x5fa3) || yellow_waiting_at(0x5fa6) ||
                   (yellow_word(1, 14, "Accessed") && yellow_waiting_at(0x7d8a))))))
        return;
    if (g.view == VIEW_LEVEL_UP && !line && x < 0 && yellow_waiting_at(0x704f))
        return;
    if (W(0xd35d) == 88 && !battle && !line && yellow_separator())
        return;
    // During departure the player stands on the pier, above almost the
    // entire moving ship. Follow the scripted shot until walking resumes.
    if (W(0xd35d) == 94 && (W(0xd802) & 0x14) == 4 && W(0xcd6b) == 255 && !battle && !line) {
        yellow_page(VIEW_SHIP);
        yellow_sample_window(8, 58, 144, 80, 0, 0, 72, 40, 6);
        return;
    }
    if (T(0, 5) == 121 && T(19, 5) == 123 && yellow_word(2, 7, "Printer")) {
        yellow_page(VIEW_PRINTER);
        yellow_printer();
        return;
    }
    if (W(0xd35d) == 248 && yellow_word(3, 2, "Pikachu") && yellow_word(12, 6, "Points")) {
        yellow_page(VIEW_BEACH_SCORE);
        yellow_beach_score();
        return;
    }
    if (W(0xd35d) == 90 && T(0, 0) == 121 && yellow_word(9, 8, "ATTACK") && yellow_word(9, 9, "DEFENSE")) {
        yellow_page(VIEW_PRINTER);
        yellow_printer();
        return;
    }
    // These animations run behind an unchanged text box. Show the scene
    // while the ROM is in the animation and return for its result text.
    if (!battle && g.bank == 0x1c && yellow_waiting_at(0x6e25)) {
        yellow_page(VIEW_HEAL);
        yellow_crop(26, 20, 72, 40, 0, 0);
        return;
    }
    if (!battle && line && W(0xcf90) >= 76 && W(0xcf90) <= 78 && yellow_waiting_at(0x617e) &&
        !yellow_waiting_at(0x489a)) {
        yellow_page(VIEW_ITEM_EFFECT);
        yellow_crop(36, 44, 72, 40, 0, 0);
        return;
    }
    if (W(0xd35d) == 58 && g.bank == 0x3c && yellow_waiting_at(0x5df4)) {
        yellow_page(VIEW_EVENT);
        yellow_crop(36, 48, 72, 40, 0, 0);
        return;
    }
    bool treated = W(0xd07c) >= 240 && W(0xd07c) <= 247;
    if (x < 0 && (W(0xd07c) == 1 || treated) && W(0xd162) <= 6 && yellow_word(1, 14, "Use item")) {
        for (int i = 0; i < W(0xd162); i++)
            if (T(0, 1 + 2 * i) == 236) {
                yellow_page(VIEW_PARTY);
                yellow_party(i);
                return;
            }
    }
    if (x < 0 && !line && g.view == VIEW_PARTY && g.frames - g.layout_frame < 24 && treated)
        return;
    // On B the PC repaints the border, contents and cursor separately.
    if (g.view == VIEW_PRINTER && x < 0 && T(0, 0) == 121 && T(13, 0) == 123 &&
        g.frames - g.layout_frame <= 12)
        return;
    // Hidden windows leave stale text IDs, except on the Hall of Fame background.
    bool report = W(0xd35d) == 118 && yellow_word(1, 6, "PLAY TIME") && yellow_word(1, 9, "MONEY");
    if (g.view == VIEW_DIALOGUE && line && !battle && !report && g.io[0x4a] >= 144 && g.io[0xb0] >= 144)
        return;
    if (report && g.view == VIEW_HALL_REPORT && line && g.scene_start) {
        // The original card remains beside the report. Give it two
        // seconds on its own before the first full-screen text page.
        unsigned elapsed = g.frames - g.scene_start;
        g.scene_start = 0;
        if (elapsed < 120) {
            g.hold_ticks = 120 - elapsed;
            return;
        }
    }
    if (report && g.view == VIEW_DIALOGUE && !line)
        return;
    if (x < 0 && !line && g.frames - g.layout_frame <= 12) {
        if (g.view == VIEW_MENU &&
            ((T(4, 0) == 121 && T(19, 0) == 123 && !yellow_word(5, 2, "PLAYER")) || T(0, 0) == 127))
            return;
        if ((g.view == VIEW_INVENTORY || g.view == VIEW_MENU) && box && T(0, 0) == 121 &&
            (T(1, 2) == 236 || yellow_word(1, 1, "BUY") || yellow_word(2, 1, "BUY")))
            return;
    }
    // On return from Fly, Yellow restores the Start menu with its hollow
    // (inactive) cursor before closing it. Keep the normal list layout.
    if (x < 0 && !line && T(10, 0) == 121 && T(19, 0) == 123 && yellow_word(12, 2, "POKE")) {
        for (int j = 2; j <= 14; j += 2)
            if (T(11, j) == 236) {
                x = 11;
                y = j;
                break;
            }
    }
    // Start first paints an empty border over the field. Keep the last
    // complete field image until a menu entry can actually be selected.
    if (g.view == VIEW_FIELD && !battle && x < 0 && !line && T(10, 0) == 121 && T(19, 0) == 123 &&
        g.frames - g.layout_frame <= 32)
        return;
    // Several menus appear a frame before their cursor. Read the menu
    // engine's current row while it is still being transferred.
    if (x < 0 && !line && box && T(0, 0) == 121 && T(4, 2) != 121 && T(1, 2) == 127 && T(1, 4) == 127 &&
        T(2, 2) >= 128 && T(2, 2) < 154 && T(2, 4) >= 128 && T(2, 4) < 154) {
        // Also covers Bill's five-entry list when leaving an entry.
        int index = W(0xcc26);
        x = 1;
        y = index < 5 && T(2, 2 + 2 * index) >= 128 ? 2 + 2 * index : 2;
    }
    // While printing a list the game blanks its cursor and leaves pieces of
    // the old map visible. Do not switch to the overworld in that interval.
    bool listing = T(4, 2) == 121 && T(19, 2) == 123 && T(4, 12) == 125;
    bool amount = x < 0 && yellow_choosing_quantity(line);
    if (x < 0 && !line && !amount && g.frames - g.layout_frame <= 24 &&
        (listing || (yellow_word(12, 0, "COIN") && T(0, 2) == 121)))
        return;
    if (g.bank == 0x3a &&
        ((T(1, 10) == 236 && yellow_word(2, 10, "PRINT BOX")) || yellow_waiting_at(0x4d5c))) {
        yellow_page(VIEW_PRINTER);
        yellow_printer();
    } else if (W(0xd35d) == 130 && yellow_word(6, 2, "Diploma") && yellow_word(3, 4, "Player")) {
        yellow_page(VIEW_DIPLOMA);
        yellow_diploma();
    } else if (T(6, 4) == 121 && T(14, 4) == 123 && T(7, 5) == 0xb1 && T(13, 11) == 0xe1) {
        // Both museum fossils and fan club pictures cover the field.
        // The first transfer still has the previous field's scanlines.
        if (g.view != VIEW_PICTURE) {
            g.view = VIEW_PICTURE;
            return;
        }
        yellow_page(VIEW_PICTURE);
        yellow_sample_window(56, 40, 56, 56, 0, 0, 40, 40, 0);
        const char *name = yellow_waiting_at(0x5bee)   ? "AERODACTYL"
                           : yellow_waiting_at(0x5c04) ? "KABUTOPS"
                           : yellow_waiting_at(0x5c1a) ? "RAPIDASH"
                                                       : "FEAROW";
        char first[6];
        int split = strlen(name) == 6 ? 3 : 4;
        memcpy(first, name, split);
        first[split] = 0;
        text(42, 7, first, 0, 0);
        text(42, 16, name + split, strlen(name + split) > 5, 0);
        text(42, 31, "A NEXT", 1, 0);
    } else if (!line && !battle && (g.bank == 0x10 || g.bank == 0x1e || g.view == VIEW_TRADE) &&
               yellow_waiting_at(0x541a)) {
        if (box && g.view == VIEW_DIALOGUE)
            return;
        yellow_page(VIEW_TRADE);
        yellow_trade();
    } else if (g.bank == 0x1c && (T(0, 0) == 255 || yellow_waiting_at(0x4b0f)) && !box) {
        // The Elite Four also use the spiral that fills the center first.
        yellow_page(VIEW_FIELD);
        yellow_field_crop();
    } else if (W(0xd35d) == 248 &&
               ((T(4, 0) == 0xb6 && T(5, 0) == 0xb7) ||
                (T(0, 0) == 0 && T(19, 0) == 0 && g.oam[2] >= 208 && g.oam[2] <= 217 && g.oam[0] == 151))) {
        yellow_page(VIEW_BEACH);
        yellow_beach();
    } else if (W(0xd35d) == 135 && T(5, 0) == 2 && T(6, 0) == 3 && T(11, 0) == 6 &&
               ((T(14, 11) == 121 && T(16, 12) == 241) || yellow_word(1, 14, "Start!") || !line)) {
        yellow_page(VIEW_SLOTS);
        yellow_slots(y);
    } else if (T(0, 0) == 126 && T(19, 0) == 126 && T(0, 17) == 126 && W(0xd35d) == 118) {
        yellow_page(VIEW_CREDITS);
        yellow_credits();
    }
    // Rare Candy leaves the level panel behind LearnMoveFromLevelUp.
    // Its return at 0x704f spans the question, move list and result.
    else if (T(9, 2) == 121 && yellow_word(11, 3, "ATTACK") && yellow_word(11, 5, "DEFENSE") && x < 0 &&
             (!line || yellow_word(1, line + 2, "to level")) && !yellow_waiting_at(0x704f)) {
        yellow_page(VIEW_LEVEL_UP);
        yellow_level_stats();
    } else if (box && T(7, 2) < 96 &&
               ((yellow_waiting_at(0x5a70) && yellow_word(1, 16, "is evolving!")) ||
                (g.view == VIEW_EVOLUTION && !line && T(8, 2) + 7 == T(7, 2)))) {
        yellow_page(VIEW_EVOLUTION);
        yellow_sample_window(30, 14, 108, 60, 0, 0, 72, 40, 0);
        if (!W(0xccd4))
            text(0, 0, "B STOP", 1, 0);
    } else if (T(6, 5) == 121 && T(12, 5) == 123 && T(6, 11) == 125 && T(12, 11) == 126) {
        // Include all four edges of the follower's expression window.
        yellow_page(VIEW_EXPRESSION);
        yellow_sample_window(26, 40, 99, 55, 0, 0, 72, 40, 5);
    } else if (!battle && follower_scene() && !line && x < 0 && W(0xc1f2) != 255) {
        yellow_page(VIEW_FOLLOWER);
        yellow_sample_window(52, W(0xd35d) == 90 ? 16 : 22, 108, 60, 0, 0, 72, 40, 6);
    } else if (yellow_word(2, 6, "LEVEL/") && yellow_word(2, 8, "TYPE1/")) {
        yellow_page(VIEW_CHAMPION);
        yellow_champion();
    } else if (yellow_word(1, 1, "CONTENTS") && yellow_word(16, 1, "SEEN")) {
        // The list number remains while the name rows are being redrawn.
        if (g.view == VIEW_DEX && x == 0 && T(3, 14) >= 246 && T(4, 15) == 127 &&
            g.frames - g.layout_frame <= 4)
            return;
        yellow_page(VIEW_DEX);
        yellow_dex(x, y);
    } else if (T(0, 0) == 0x63 && T(19, 0) == 0x65 && yellow_word(9, 6, "HT")) {
        yellow_page(VIEW_ENTRY);
        yellow_entry();
    } else if (T(0, 1) == 0x66 && T(11, 1) == 0x66 && T(15, 1) == 0x68 && T(19, 1) == 0x64) {
        yellow_page(VIEW_MAP);
        yellow_townmap();
    } else if (battle && yellow_word(2, 14, "BALL") && yellow_word(14, 14, "BAIT")) {
        yellow_page(VIEW_SAFARI);
        yellow_safari(x, y);
    } else if (T(0, 4) == 121 && T(19, 4) == 123 && T(0, 14) == 125) {
        yellow_page(VIEW_NAMING);
        yellow_naming(x, y);
    } else if (amount) {
        yellow_page(VIEW_QUANTITY);
        yellow_quantity();
    } else if (battle && T(8, 12) == 121 && yellow_word(10, 14, "FIGHT")) {
        yellow_page(VIEW_FIGHT);
        yellow_fight(x, y);
    } else if (T(0, 8) == 121 && yellow_word(1, 9, "TYPE") && T(4, 13) == 124) {
        yellow_page(VIEW_MOVES);
        yellow_moves(y - 13);
    } else if (listing && x == 5) {
        yellow_page(VIEW_INVENTORY);
        yellow_list(y);
    } else if (x == 0 && y % 2 == 1 && y < 12 && W(0xd162) > 0 && W(0xd162) <= 6 && T(0, 12) == 121) {
        yellow_page(VIEW_PARTY);
        yellow_party(y / 2);
    } else if (yellow_word(2, 2, "TEXT SPEED")) {
        yellow_page(VIEW_OPTIONS);
        int opt[] = {2, 4, 6, 8, 10, 16}, top = y == 16 ? 2 : y == 10 ? 1 : 0;
        for (int i = 0; i < 4; i++) {
            char s[24];
            yellow_field(s, 2, opt[i + top], 17);
            yellow_row(i, s, opt[i + top] == y);
        }
        yellow_detail("LEFT/RIGHT  B BACK");
    } else if (yellow_word(5, 9, "PLAYER") && T(4, 7) == 121 && !box) {
        yellow_page(VIEW_PLAYER);
        yellow_data_card(1);
    } else if (yellow_word(5, 2, "PLAYER") && T(4, 0) == 121 && !line) {
        yellow_page(VIEW_PLAYER);
        yellow_data_card(5);
    } else if (yellow_word(1, 9, "ATTACK") && yellow_word(1, 11, "DEFENSE")) {
        yellow_page(VIEW_STATS);
        yellow_data_card(2);
    } else if (yellow_word(9, 3, "EXP POINTS")) {
        yellow_page(VIEW_EXPERIENCE);
        yellow_data_card(3);
    } else if (yellow_word(2, 4, "MONEY/")) {
        yellow_page(VIEW_TRAINER);
        yellow_data_card(4);
    } else if (battle && yellow_battle_motion()) {
        yellow_page(VIEW_BATTLE);
        yellow_battle_action();
    }
    // Shops and reference menus keep their solid cursor behind the reply.
    // ManualTextScroll stays on the stack even while its arrow blinks off.
    // The old menu also persists during the sound cue and the last
    // transfer of a field message before the map redraws.
    else if (line &&
             (x < 0 || y >= 12 || choice || x != W(0xcc25) ||
              (g.view == VIEW_DIALOGUE &&
               (yellow_waiting_at(0x28e5) || yellow_waiting_at(0x28fe) || yellow_waiting_at(0x290b))) ||
              T(18, line + 2) == 238 || yellow_waiting_at(0x389b) || yellow_waiting_at(0x1a2d) ||
              (g.pc >= 0x3852 && g.pc < 0x38a5) || (g.pc >= 0x38c8 && g.pc <= 0x3903) ||
              yellow_waiting_at(0x3878) || yellow_waiting_at(0x17b6) || yellow_waiting_at(0x3898) ||
              yellow_waiting_at(0x3881) || yellow_waiting_at(0x387c) || yellow_waiting_at(0x38ee))) {
        if (x < 0 && extend_scene())
            return;
        yellow_page(VIEW_DIALOGUE);
        yellow_dialog(y, x, line, choice);
    } else if (x >= 0 && x < 19 && T(x + 1, y) >= 128) {
        yellow_page(VIEW_MENU);
        yellow_menu(x, y);
    } else if (battle) {
        // A battle flag is set before the field fades. Do not stretch
        // scenery into fighter positions or sample a half-drawn grid.
        if (g.view == VIEW_FIELD && !box && g.io[0x4a] >= 144) {
            yellow_page(VIEW_FIELD);
            yellow_field_crop();
            return;
        }
        if ((g.view == VIEW_FIGHT || g.view == VIEW_MOVES || g.view == VIEW_INVENTORY ||
             g.view == VIEW_PARTY || g.view == VIEW_STATS || g.view == VIEW_EXPERIENCE ||
             g.view == VIEW_MENU) &&
            g.frames - g.layout_frame <= 24)
            return;
        yellow_page(VIEW_BATTLE);
        yellow_battle_action();
    } else if (!W(0xd087) && !W(0xd35d)) {
        yellow_page(VIEW_OPENING);
        yellow_opening();
    } else if (report) {
        bool first = g.view != VIEW_HALL_REPORT;
        yellow_page(VIEW_HALL_REPORT);
        yellow_hall_card();
        if (first)
            g.scene_start = g.frames;
    } else if (yellow_intro_portrait() || yellow_hall_portrait()) {
        yellow_page(VIEW_PORTRAIT);
        yellow_portrait(W(0xd35d) == 118);
    } else if (rocket_scene() && !line) {
        int map = W(0xd35d);
        yellow_page(VIEW_ROCKET);
        yellow_sample_window(map == 61 ? 16 : 8,
                             map == 61    ? 28
                             : map == 235 ? 56
                                          : 0,
                             144, 80, 0, 0, 72, 40, 6);
    } else if (!line && yellow_field_shot())
        return;
    else if (!W(0xd35d) && W(0xcd6b) == 255 && W(0xd5f0) >= 2 && W(0xd5f0) <= 3) {
        yellow_page(VIEW_SCRIPT);
        yellow_sample_window(0, 56, 144, 80, 0, 0, 72, 40, 6);
    } else if (W(0xd35d) == 40 && W(0xd5ef) >= 8 && W(0xd5ef) <= 9 && W(0xcd6b) == 255) {
        yellow_page(VIEW_SCRIPT);
        yellow_sample_window(0, 28, 108, 60, 0, 0, 72, 40, 6);
    } else if ((g.oam[0] == 76 && g.oam[1] == 72) || (g.oam[4] == 76 && g.oam[5] == 80) ||
               (T(0, 0) < 0x60 && T(19, 17) < 0x60 && T(0, 17) < 0x60 && T(19, 0) < 0x60)) {
        yellow_page(VIEW_FIELD);
        yellow_field_crop();
        yellow_boulder_edges();
        yellow_alert();
    }
    // A menu is erased and rebuilt over several frames while moving the
    // cursor or changing pages. Keep the last readable image during that
    // short interval. Always allow a new recognized layout immediately.
    else if (yellow_cleared())
        yellow_transition();
    else if (g.view >= VIEW_NAMING && g.view <= VIEW_MENU && g.frames - g.layout_frame <= 24) {
        return;
    } else if (box && !line && T(0, 0) < 96 && T(19, 0) < 96) {
        yellow_page(VIEW_FIELD);
        yellow_field_crop();
    }
    // During a trainer spiral or a return from capture, the old tiles
    // remain while all three palettes have already faded to a solid color.
    else if ((g.io[0x47] == 0 || g.io[0x47] == 255) && g.io[0x48] == g.io[0x47] &&
             g.io[0x49] == g.io[0x47]) {
        yellow_page(VIEW_FADE);
        if (g.io[0x47])
            memset(g.lcd, 0, sizeof g.lcd);
    } else {
        yellow_page(VIEW_ART);
        yellow_wide();
    }
}
