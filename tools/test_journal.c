// gcc -O2 -Icore -Ivendor -Iprofiles/yellow tools/test_journal.c -o build/test_journal
#undef NDEBUG
#include <assert.h>
#include <stdio.h>
#define PROFILE_ROM_CRC 0x7d527d62u
#define THGB_ROM_BYTES 1048576
#include "../core/machine.c"
#include "../core/pixels.c"

void draw(void) {}

static uint8_t flash[0x200000];
#define XIP_BASE ((uintptr_t)flash)
static bool locked, irqs_off;

static void multicore_lockout_start_blocking(void) {
    assert(!locked);
    locked = true;
}

static void multicore_lockout_end_blocking(void) {
    assert(locked && !irqs_off);
    locked = false;
}

static uint32_t save_and_disable_interrupts(void) {
    assert(locked && !irqs_off);
    irqs_off = true;
    return 1;
}

static void restore_interrupts(uint32_t irq) {
    assert(locked && irqs_off && irq == 1);
    irqs_off = false;
}

static void flash_range_erase(uint32_t off, size_t len);
static void flash_range_program(uint32_t off, const uint8_t *data, size_t len);
#include "../device/save_journal.h"

static struct SaveJournal current;
static uint8_t previous[SAVE_SIZE];
static unsigned cuts, erases;
static enum { OK, BAD_PAYLOAD, BAD_HEADER } fault;

// Open a fresh journal at each possible reset without changing the writer.
static void reboot(bool sealed) {
    struct SaveJournal boot;
    bool usable = journal_open(&boot);
    cuts++;
    assert(boot.seq == current.seq + sealed);
    if (!boot.seq) {
        assert(boot.active == -1);
        assert(usable == (flash[SLOT(0) + 4096] == 0xff));
        return;
    }
    assert(usable && boot.active == (sealed ? current.active == 0 : current.active));
    assert(!memcmp(PAGE(boot.active) + 4096, sealed ? g.save : previous, SAVE_SIZE));
}

static void flash_range_erase(uint32_t off, size_t len) {
    assert(locked && irqs_off && off == SLOT(current.active == 0) && len == 4096 + SAVE_SIZE);
    erases++;
    for (unsigned n = 0; n < len; n += 256) {
        memset(flash + off + n, 0xff, 256);
        reboot(false);
    }
}

static void flash_range_program(uint32_t off, const uint8_t *data, size_t len) {
    assert(locked && irqs_off);
    bool header = len == 256;
    assert(off == SLOT(current.active == 0) + (header ? 0 : 4096));
    assert(header ? fault != BAD_PAYLOAD : len == SAVE_SIZE);
    for (unsigned i = 0; i < len; i++) {
        flash[off + i] &= data[i];
        if (header && fault == BAD_HEADER && i == 12)
            return;
        if (header || i % 128 == 127)
            reboot(header && i >= 19);
    }
    if (!header && fault == BAD_PAYLOAD)
        flash[off] ^= 1;
}

static void prepare(uint8_t fill) {
    if (current.active >= 0)
        memcpy(previous, PAGE(current.active) + 4096, SAVE_SIZE);
    memset(g.save, fill, SAVE_SIZE);
    memset(g.save + 0x2598, 0, 0x3524 - 0x2598);
    g.save[0x2598] = 80;
    g.save[0x3523] = 175;
    assert(valid_save(g.save));
}

int main(void) {
    memset(flash, 0xff, sizeof flash);
    assert(journal_open(&current) && !current.seq);
    for (unsigned n = 1; n <= 4; n++) {
        prepare(n);
        assert(journal_commit(&current, g.save) && current.seq == n && !locked);
    }
    for (fault = BAD_PAYLOAD; fault <= BAD_HEADER; fault++) {
        prepare(5);
        assert(!journal_commit(&current, g.save) && !locked);
        reboot(false);
    }
    fault = OK;
    assert(journal_commit(&current, g.save));
    // A latent error made the other slot our only intact save after boot.
    flash[SLOT(current.active) + 4096] ^= 1;
    unsigned before = erases;
    assert(!journal_commit(&current, g.save) && erases == before);
    assert(current.seq == 4 && current.active == 1);
    assert(!memcmp(previous, PAGE(current.active) + 4096, SAVE_SIZE));
    uint32_t h[5] = {0x31564754, PROFILE_ROM_CRC, UINT32_MAX, crc32(previous, SAVE_SIZE)};
    h[4] = crc32(h, 16);
    memcpy(flash + SLOT(current.active), h, sizeof h);
    assert(journal_open(&current) && current.seq == UINT32_MAX);
    assert(!journal_commit(&current, g.save) && erases == before);
    printf("Verified %u interrupted journal states\n", cuts);
}
