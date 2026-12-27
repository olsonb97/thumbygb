// gcc -O2 -Icore -Ivendor -Itools/templates tools/test_machine.c -o build/test_machine
#undef NDEBUG
#include <assert.h>
#define THGB_ROM_BYTES 1048576
#include "machine.h"
#include "profile_hooks.h"

// Exercise the firmware scanline path with a profile that needs no raster data.
#define profile_visible(y) false
#define PROFILE_CONFIGURE(options) assert(g.ram && g.vram && g.io && g.oam)
#include "../core/machine.c"
#include "../core/input.c"

void draw(void) {}

static uint8_t rom[ROM_SIZE];

static int cartridge(uint8_t type, uint8_t size, uint8_t ram) {
    rom[0x147] = type;
    rom[0x148] = size;
    rom[0x149] = ram;
    rom[0x14d] = 0xe7 - type - size - ram; // Rest of the header is zero.
    return machine_init(rom, NULL, 0);
}

static void check_cartridges(void) {
    assert(cartridge(1, 0xff, 0) == GB_INIT_CARTRIDGE_UNSUPPORTED);
    assert(cartridge(3, 5, 0xff) == GB_INIT_CARTRIDGE_UNSUPPORTED);
    assert(cartridge(1, 4, 0) == GB_INIT_CARTRIDGE_UNSUPPORTED); // Wrong profile size.
    assert(cartridge(0x1b, 5, 4) == GB_INIT_CARTRIDGE_UNSUPPORTED); // Too much SRAM.

    // MBC1 mode 1 switches the lower window too. The upper window keeps both bank bits.
    for (unsigned bank = 0; bank < 64; bank++)
        rom[bank * ROM_BANK_SIZE] = bank;
    assert(cartridge(3, 5, 3) == 0);
    __gb_write(&chip, 0x0000, 0x0a);
    __gb_write(&chip, 0x2000, 0);
    __gb_write(&chip, 0x4000, 1);
    assert(__gb_read(&chip, 0) == 0 && __gb_read(&chip, 0x4000) == 33);
    __gb_write(&chip, 0xa000, 0x12);
    __gb_write(&chip, 0x6000, 1);
    assert(__gb_read(&chip, 0) == 32 && __gb_read(&chip, 0x4000) == 33);
    __gb_write(&chip, 0xa000, 0x34);
    assert(g.save[0] == 0x12 && g.save[CRAM_BANK_SIZE] == 0x34);

    assert(cartridge(9, 5, 2) == 0); // ROM + RAM, no enable register.
    __gb_write(&chip, 0xa000, 0x56);
    assert(__gb_read(&chip, 0xa000) == 0x56);
    assert(cartridge(6, 5, 0) == 0); // MBC2 has internal 4-bit memory.
    __gb_write(&chip, 0x0000, 0x0a);
    __gb_write(&chip, 0xa001, 0x78);
    assert(__gb_read(&chip, 0xa201) == 0xf8);
}

static void check_rtc(void) {
    assert(cartridge(0x0f, 5, 0) == 0); // MBC3 timer without SRAM.
    __gb_write(&chip, 0x4000, 8);
    __gb_write(&chip, 0xa000, 0x15);
    assert(__gb_read(&chip, 0xa000) == 0xff && chip.rtc_real.reg.sec == 0);
    __gb_write(&chip, 0x0000, 0x0a);
    __gb_write(&chip, 0xa000, 0x15);
    __gb_write(&chip, 0x6000, 1);
    assert(__gb_read(&chip, 0xa000) == 0x15);
    for (int bank = 0x0d; bank <= 0xff; bank++) {
        __gb_write(&chip, 0x4000, bank);
        __gb_write(&chip, 0xa000, 0xaa);
        assert(__gb_read(&chip, 0xa000) == 0xff);
    }
    assert(cartridge(0x13, 5, 3) == 0); // MBC3 without a timer.
    __gb_write(&chip, 0x0000, 0x0a);
    __gb_write(&chip, 0x4000, 8);
    __gb_write(&chip, 0xa000, 0x15);
    assert(__gb_read(&chip, 0xa000) == 0xff && g.save[0] == 0xff);
}

static void check_scanline(void) {
    assert(cartridge(1, 5, 0) == 0);
    g.io[IO_LY] = 143;
    g.io[IO_LCDC] = LCDC_ENABLE | LCDC_OBJ_ENABLE;
    g.vram[0] = 0xff;
    // The eleventh sprite is leftmost but the scanline already has ten.
    for (int i = 0; i <= MAX_SPRITES_LINE; i++) {
        g.oam[i * 4] = 143 + 16;
        g.oam[i * 4 + 1] = 88 - 8 * i;
    }
    __gb_draw_line(&chip);
    assert(g.frame[143][0] == 0 && g.frame[143][80] == 3);
}

static void check_sprite_priority(void) {
    assert(cartridge(1, 5, 0) == 0);
    g.io[IO_LY] = 143;
    g.io[IO_LCDC] = LCDC_ENABLE | LCDC_OBJ_ENABLE | LCDC_BG_ENABLE | LCDC_TILE_SELECT;
    __gb_write(&chip, 0xff47, 0xe0); // BG indices 0 and 1 both map to white.
    __gb_write(&chip, 0xff48, 0xe4);
    g.vram[14] = 0xff;
    g.vram[17] = 0xff;
    g.oam[0] = 159;
    g.oam[1] = 8;
    g.oam[2] = 1;
    g.oam[3] = OBJ_PRIORITY;
    __gb_draw_line(&chip);
    assert(g.frame[143][0] == LCD_PALETTE_BG);

    // The first sprite wins the tie, then its priority is tested against BG.
    __gb_write(&chip, 0xff47, 0xe4);
    g.vram[32] = g.vram[33] = 0xff;
    g.oam[4] = 159;
    g.oam[5] = 8;
    g.oam[6] = 2;
    __gb_draw_line(&chip);
    assert(g.frame[143][0] == (LCD_PALETTE_BG | 1));
    g.vram[14] = 0;
    __gb_draw_line(&chip);
    assert(g.frame[143][0] == 2);
}

static void check_audio_registers(void) {
    assert(cartridge(1, 5, 0) == 0);
    __gb_write(&chip, 0xff10, 0);
    assert(__gb_read(&chip, 0xff10) == 0x80);
    for (unsigned i = 0; i < 16; i++) {
        __gb_write(&chip, 0xff30 + i, i);
        assert(__gb_read(&chip, 0xff30 + i) == i);
    }
}

static void check_halt(bool lcd_off) {
    // Disable interrupt handling, select the stopped timer as the only wake
    // source, then wait. Writing to WRAM records when the guest resumes.
    const uint8_t program[] = {0xf3, 0x3e, 0x04, 0xea, 0xff, 0xff, 0xaf, 0xe0, 0x0f,
                               0xe0, lcd_off ? 0x40 : 0x07, 0x76,
                               0x3e, 0x5a, 0xea, 0x00, 0xc0, 0x18, 0xfe};
    memcpy(rom + 0x100, program, sizeof program);
    assert(cartridge(1, 5, 0) == 0);
    for (int i = 0; i < 4; i++)
        tick(0);
    assert(!g.fault && g.frames == 4 && g.pc == 0x10c);
    assert(lcd_off ? g.drawn == 0 : g.drawn > 0);
    g.io[0x0f] |= 4;
    tick(0);
    assert(!g.fault && g.ram[0] == 0x5a);
}

static void check_halt_timing(void) {
    assert(cartridge(1, 5, 0) == 0);
    chip.gb_halt = true;
    __gb_write(&chip, 0xff40, 0);
    tick(0);
    assert(chip.counter.lcd_off_count == 0);
    assert(chip.counter.div_count == LCD_FRAME_CYCLES % DIV_CYCLES);

    // A mode transition after four cycles must not delay a timer wakeup after 32 cycles.
    assert(cartridge(1, 5, 0) == 0);
    chip.gb_halt = true;
    chip.counter.lcd_count = 76;
    g.io[IO_STAT] = IO_STAT_MODE_OAM_SCAN;
    g.io[IO_IE] = TIMER_INTR;
    g.io[IO_TAC] = 5;
    g.io[IO_TIMA] = 0xfe;
    __gb_step_cpu(&chip);
    assert(g.io[IO_IF] & TIMER_INTR);
    assert(chip.counter.lcd_count == 108 && g.io[IO_TIMA] == 0);
}

static void check_joypad(void) {
    // Select buttons once, then sleep until a press. No further JOYP writes.
    const uint8_t program[] = {0xf3, 0x3e, 0x10, 0xe0, 0, 0xea, 0xff, 0xff, 0xaf, 0xe0, 0x0f, 0x76,
                               0xf0, 0, 0xea, 0, 0xc0, 0x18, 0xfe};
    memcpy(rom + 0x100, program, sizeof program);
    assert(cartridge(1, 5, 0) == 0);
    tick(0);
    tick(RIGHT);
    assert(chip.gb_halt && !(g.io[IO_IF] & CONTROL_INTR));
    tick(BTN_A);
    assert(!chip.gb_halt && g.ram[0] == 0xde && (g.io[IO_IF] & CONTROL_INTR));
    __gb_write(&chip, 0xff0f, 0);
    tick(BTN_A);
    tick(0);
    assert(!(g.io[IO_IF] & CONTROL_INTR) && g.io[IO_JOYP] == 0xdf);
    __gb_write(&chip, 0xff00, 0x30);
    tick(BTN_B | RIGHT);
    assert(g.io[IO_JOYP] == 0xff && !(g.io[IO_IF] & CONTROL_INTR));
    __gb_write(&chip, 0xff00, 0);
    assert(g.io[IO_JOYP] == 0xcc && (g.io[IO_IF] & CONTROL_INTR));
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
    check_cartridges();
    check_rtc();
    check_scanline();
    check_sprite_priority();
    check_audio_registers();
    check_halt(false);
    check_halt(true);
    check_halt_timing();
    check_joypad();
    check_buttons();
    return 0;
}
