// gcc -O2 -Icore -Ivendor -Itools/templates tools/test_machine.c -o build/test_machine
#undef NDEBUG
#include <assert.h>
#define THGB_ROM_BYTES 32768
#include "machine.h"
#include "profile_hooks.h"

// Exercise the firmware scanline path with a profile that needs no raster data.
#define profile_visible(y) false
#define PROFILE_CONFIGURE(options) assert(g.ram && g.vram && g.io && g.oam)
#include "../core/machine.c"
#include "../core/input.c"

void draw(void) {}

static void check_halt(bool lcd_off) {
    static uint8_t rom[ROM_SIZE];
    // Disable interrupt handling, select the stopped timer as the only wake
    // source, then wait. Writing to WRAM records when the guest resumes.
    const uint8_t program[] = {0xf3, 0x3e, 0x04, 0xea, 0xff, 0xff, 0xaf, 0xe0, 0x0f,
                               0xe0, lcd_off ? 0x40 : 0x07, 0x76,
                               0x3e, 0x5a, 0xea, 0x00, 0xc0, 0x18, 0xfe};
    memcpy(rom + 0x100, program, sizeof program);
    rom[0x14d] = 0xe7; // Header checksum for a blank 32 KiB cartridge.
    assert(machine_init(rom, NULL, 0) == 0);
    for (int i = 0; i < 4; i++)
        tick(0);
    assert(!g.fault && g.frames == 4 && g.pc == 0x10c);
    assert(lcd_off ? g.drawn == 0 : g.drawn > 0);
    g.io[0x0f] |= 4;
    tick(0);
    assert(!g.fault && g.ram[0] == 0x5a);
}

static void check_buttons(void) {
    const unsigned both = BTN_A | BTN_B;
    assert(chord(BTN_A, 0) == 0);
    assert(chord(BTN_A, 33) == 0);
    assert(chord(both, 50) == both);
    assert(chord(both, 67) == both);
    assert(chord(0, 84) == 0);

    assert(chord(BTN_B, 100) == 0);
    assert(chord(both, 148) == 0);
    assert(chord(0, 165) == START);
    assert(chord(0, 182) == START);
    assert(chord(0, 199) == START);
    assert(chord(0, 216) == 0);

    assert(chord(both, 250) == 0);
    assert(chord(both, 710) == SEL);
    assert(chord(BTN_A, 727) == SEL);
    assert(chord(0, 744) == SEL);
    assert(chord(0, 761) == 0);
}

int main(void) {
    check_halt(false);
    check_halt(true);
    check_buttons();
    return 0;
}
