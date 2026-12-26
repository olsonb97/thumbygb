#pragma once
#include "pixels.h"
#include "views.h"
#include <string.h>

#define PROFILE_CONFIGURE yellow_configure

static inline void yellow_configure(unsigned options) {
    // Zero in this field is the original 100% zoom default.
    unsigned zoom_out = (options >> 8) & 15;
    init_field_view(zoom_out <= 10 ? 10 - zoom_out : 10, 72, 68);
}

// Yellow UE only. Keep guest addresses and screen policy out of the emulator.
static inline bool follower_scene(void) {
    if (g.ram[0x135d] == 90)
        return g.ram[0x15f9] == 1 && !(g.ram[0x1492] & 128);
    return g.ram[0x135d] == 88 && !g.ram[0x1660] && g.ram[0x1449] == 0x3c && g.ram[0x144b] == 0x65 &&
           g.ram[0x144a] >= 7 && g.ram[0x144a] <= 11;
}

static inline bool rocket_scene(void) {
    if (g.ram[0xd6b] < 252)
        return false;
    switch (g.ram[0x135d]) {
        case 61:
            return g.ram[0x1606] >= 6 && g.ram[0x1606] <= 12;
        case 148:
            return g.ram[0x162f] >= 1 && g.ram[0x162f] <= 7;
        case 202:
            return g.ram[0x1633] >= 4 && g.ram[0x1633] <= 10;
        case 235:
            return g.ram[0x1658] >= 5 && g.ram[0x1658] <= 11;
        default:
            return false;
    }
}

// Yellow's four alert tiles normally sit just above another actor. In
// the centered field crop they may be offscreen or cover the player.
static inline bool field_alert(void) {
    return g.oam[2] == 248 && g.oam[6] == 249 && g.oam[10] == 250 && g.oam[14] == 251 && g.oam[0] &&
           g.oam[0] < 160 && g.oam[1] && g.oam[1] < 168 && !g.ram[0x1056] && g.ram[0xd4f] &&
           g.ram[0xd4f] < 16 && (g.io[0x40] & 2) && !follower_scene();
}

#define profile_first_sprite() (field_alert() ? 4 : 0)

static inline bool profile_visible(unsigned y) {
    if (y == 143)
        return true;
    // A menu can return to the field before the next layout is known.
    if (g.field.scaled && y >= g.field.y[0] && y < g.field.y[HEIGHT])
        return true;
    // Yellow changes the UI during a VBlank, so the last layout alone
    // cannot predict the first frame of an encounter or a move effect.
    if (g.ram[0x1056] == 1 || g.ram[0x1056] == 2)
        return y < 96;
    int map = g.ram[0x135d];
    // The rival starts walking in the middle of the first visible frame.
    // At these two approaches the control lock can arrive after scanline 0.
    if (y < 90 && ((map == 3 && g.ram[0x160e] <= 1 && g.ram[0x1360] <= 8) ||
                   (map == 96 && g.ram[0x1664] <= 1 && g.ram[0x1361] >= 35)))
        return true;
    // Automatic field shots sample the approach and departure, outside
    // the native field's 40 scanlines. Include their first presentation.
    if (g.view == VIEW_SCRIPT ||
        (g.ram[0xd6b] >= 240 && ((g.ram[0x1732] & 8) || map == 40 || map == 1 || map == 3 || map == 96 ||
                                 map == 33 || map == 143 || map == 212 || map == 235 || map == 120)) ||
        (map == 40 && (g.ram[0x15ef] <= 1 || g.ram[0x15ef] == 12 || g.ram[0x15ef] == 19)))
        return y < 136;
    if (g.view == VIEW_ROCKET ||
        (g.ram[0xd6b] >= 252 && (map == 61 || map == 148 || map == 202 || map == 235)))
        return y < 136;
    if (g.view == VIEW_BEACH_SCORE || (g.ram[0x135d] == 248 && g.ram[0x3a0 + 43] == 0x8f))
        return true;
    if (!g.ram[0x135d] && g.ram[0x15f0] >= 1 && g.ram[0x15f0] <= 3)
        return y >= 40;
    if (g.ram[0x135d] == 40 && g.ram[0x15ef] >= 6 && g.ram[0x15ef] <= 9)
        return y >= 28 && y < 96;
    if (g.ram[0x135d] == 88 && !g.ram[0x1660])
        return y >= 12 && y < 96;
    if (g.view == VIEW_HEAL || (g.view == VIEW_DIALOGUE && g.ram[0x1366] == 6))
        return y >= 16 && y < 90;
    if (g.view == VIEW_ITEM_EFFECT || (g.view == VIEW_DIALOGUE && g.ram[0xf90] >= 76 && g.ram[0xf90] <= 78))
        return y >= 44 && y < 90;
    if (g.view == VIEW_FOLLOWER || (map == 90 && g.ram[0x15f9] <= 1))
        return y >= 6 && y < 96;
    if (g.view == VIEW_SEPARATOR || (g.ram[0x135d] == 88 && g.ram[0x1660] >= 2 && g.ram[0x1660] <= 8))
        return y < 90;
    if (g.view == VIEW_SHIP || (g.ram[0x135d] == 94 && (g.ram[0x1802] & 0x14) == 4 && g.ram[0xd6b] == 255))
        return y >= 48;
    if (g.view == VIEW_SLOTS)
        return y >= 32 && y < 80;
    if (g.view == VIEW_BEACH) {
        if (g.ram[0x3a4] == 0xb6 && g.ram[0x3a5] == 0xb7)
            return y < 48;
        if (g.ram[0x3b5] == 0x3b && g.ram[0x3b6] == 0x40)
            return false;
        if (g.oam[0] != 151 || g.oam[2] < 208 || g.oam[2] > 217)
            return y >= 48 && y < 88;
        // The wave and HUD use game state. Only the animated rider needs
        // rasterized pixels. OAM entry 15 can switch ends during a flip.
        int top = 144;
        for (int i = 15; i < 24; i++) {
            int sy = g.oam[4 * i] - 16;
            if (g.oam[4 * i + 1] >= 72 && g.oam[4 * i + 1] <= 96 && sy < top)
                top = sy;
        }
        return y - (unsigned)top < 24u;
    }
    if (g.view == VIEW_FIELD) {
        if (g.ram[0x1435] || (g.ram[0x3a0 + 106] == 121 && g.ram[0x3a0 + 112] == 123))
            return y >= 40 && y < 95;
        return y >= 48 && y < 88;
    }
    if (g.view == VIEW_OPENING || g.view == VIEW_MOVIE) {
        // Check the current tilemap so a cut never uses the last shot's
        // bounds. Include the entire travel range of each moving camera.
        const uint8_t *t = g.ram + 0x3a0;
        if (t[142] == 96 && t[143] == 97)
            return false;
        if (t[143] == 106 && t[144] == 107)
            return (y >= 7 && y < 51) || (y >= 77 && y < 113);
        if (t[0] == 1 && t[143] == 127)
            return y >= 53 && y < 112;
        if (t[0] == 1 && t[143] == 0) {
            switch (g.ram[0x634]) {
                case 3:
                case 4:
                    return y >= 42 && y < 102;
                case 7:
                case 8:
                    return y < 99;
                case 9:
                case 10:
                    return y >= 48 && y < 98;
                case 11:
                case 12:
                    return y >= 43 && y < 130;
                case 13:
                case 14:
                    return y >= 47 && y < 112;
                default:
                    return y >= 52 && y < 92;
            }
        }
    }
    if (g.view == VIEW_DEX || g.view == VIEW_ENTRY) {
        if (g.ram[0x3a0] == 0x63 && g.ram[0x3a0 + 133] == 230)
            return y >= 8 && y < 64;
        return false;
    }
    if (g.view == VIEW_QUANTITY || g.view == VIEW_SAFARI)
        return false;
    if (g.view == VIEW_EVOLUTION)
        return y >= 14 && y < 74;
    if (g.view == VIEW_LEVEL_UP)
        return false;
    if (g.view == VIEW_EXPRESSION)
        return y >= 40 && y < 95;
    if (g.view == VIEW_DIALOGUE) {
        // Move effects and evolution play above a persistent dialogue box.
        // A dialogue can disappear on this very frame. Keep all 40 rows
        // of the field current, including the lower edge of the sprites.
        if (y >= 48 && y < 90)
            return true;
        if (y >= 30 && y < 48 && g.ram[0x135d] == 38 && g.ram[0x1087] == 1)
            return true;
        return y >= 14 && y < 74 && g.ram[0x3a0 + 47] < 96;
    }
    // Using an item can return straight to the field in a single VBlank.
    if (g.view == VIEW_INVENTORY || g.view == VIEW_MENU)
        return y >= 48 && y < 88;
    if (g.view >= VIEW_FIGHT && g.view < VIEW_MENU)
        return false;
    if (g.view == VIEW_BATTLE)
        return y < 96;
    return true;
}

static inline void profile_write(uint_fast32_t a) {
    // Bank zero is scratch space. A single save writes the main checksum three times.
    if (a >= 0x2000)
        g.stamp = g.frames;
    if (a == 0x3523)
        g.dirty = 1;
}

static inline bool profile_save_writing(void) {
    return g.stamp && g.frames - g.stamp < 5;
}

static inline void profile_before(unsigned buttons) {
    if (g.view == VIEW_FIELD && (buttons & 0xf0) && !g.ram[0xd6b])
        g.scene_start = 0;
}

static inline bool profile_valid(const uint8_t *p) {
    unsigned x = 0;
    for (unsigned i = 0x2598; i <= 0x3523; i++)
        x += p[i];
    return (x & 255) == 255 && p[0x2f2c] <= 6 && memchr(p + 0x2598, 0x50, 11) != NULL;
}
