#pragma once
#include "profile_hooks.h"
#include "pixels.h"

#define W(a) (g.ram[(a) - 0xc000])
#define T(x, y) W(0xc3a0 + (x) + 20 * (y))

// render.c
int yellow_be(unsigned a);
char yellow_letter(unsigned t);
void yellow_crop(int x, int y, int w, int h, int ox, int oy);
void yellow_tile(int id, int x, int y);
int yellow_waiting_at(int pc);

// The art has many single-pixel black contours on white. Preserve those
// even when only one sample lands on them, and stipple dark grey fills.
static inline int yellow_artwork(int a, int b, int c, int d, int x, int y) {
    a &= 3;
    b &= 3;
    c &= 3;
    d &= 3;
    int ink = (a == 3) + (b == 3) + (c == 3) + (d == 3);
    int sum = a + b + c + d;
    if (ink)
        return 0;
    return sum < 6 || ((x + y) & 1);
}

void yellow_sample_window(int x, int y, int w, int h, int ox, int oy, unsigned outw, unsigned outh,
                          int cutoff);
void yellow_window(int x, int y, int w, int h, int ox, int oy, unsigned outw, unsigned outh);
void yellow_wide(void);
bool yellow_word(int x, int y, const char *s);
void yellow_field(char *s, int x, int y, int max);
void yellow_row(int n, const char *s, int selected);
void yellow_detail(const char *s);
bool yellow_cleared(void);

// menus.c
const char *yellow_condition(unsigned flags, unsigned hp);
void yellow_party(int sel);
void yellow_list(int cy);
bool yellow_binary_choice(int x, int y);
void yellow_dialog(int cy, int cx, int line, bool alt);
void yellow_naming(int x, int y);
void yellow_menu(int x, int y);
void yellow_data_card(int mode);
void yellow_quantity(void);
bool yellow_choosing_quantity(int line);
int yellow_message(void);
void yellow_dex(int x, int y);
void yellow_entry(void);
void yellow_townmap(void);
void yellow_level_stats(void);

// battle.c
bool yellow_battle_motion(void);
void yellow_battle_action(void);
void yellow_fight(int x, int y);
void yellow_moves(int sel);
void yellow_safari(int x, int y);

// scenes.c
void yellow_opening(void);
void yellow_champion(void);
void yellow_hall_card(void);
bool yellow_intro_portrait(void);
bool yellow_hall_portrait(void);
void yellow_portrait(int hall);
void yellow_transition(void);
void yellow_credits(void);
void yellow_diploma(void);
void yellow_trade(void);
void yellow_printer(void);

// field.c
void yellow_alert(void);
void yellow_boulder_edges(void);
bool yellow_separator(void);
bool yellow_field_shot(void);
void yellow_field_crop(void);

// minigames.c
void yellow_slots(int y);
void yellow_beach(void);
void yellow_beach_score(void);

// layout.c
void yellow_page(int id);
