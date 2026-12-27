#pragma once
#include "machine.h"

#define SLOT(i) (0x1e0000u + (i) * 0x10000u)
#define PAGE(i) ((const uint8_t *)(XIP_BASE + SLOT(i)))

struct SaveJournal {
    unsigned seq;
    int active;
};

static bool slot_erased(int i) {
    const uint8_t *page = PAGE(i);
    for (unsigned n = 0; n < 4096 + SAVE_SIZE; n++)
        if (page[n] != 0xff)
            return false;
    return true;
}

static bool journal_open(struct SaveJournal *j) {
    unsigned a = save_generation(PAGE(0), PROFILE_ROM_CRC);
    unsigned b = save_generation(PAGE(1), PROFILE_ROM_CRC);
    j->seq = b > a ? b : a;
    j->active = j->seq ? (b > a) : -1;
    return j->seq || (slot_erased(0) && slot_erased(1));
}

static bool journal_commit(struct SaveJournal *j, const uint8_t *save) {
    // Do not erase the fallback if the active slot went bad since startup.
    if (j->active >= 0 && save_generation(PAGE(j->active), PROFILE_ROM_CRC) != j->seq) {
        journal_open(j);
        return false;
    }
    if (j->seq == UINT32_MAX)
        return false; // Generation zero means no committed save.
    unsigned n = j->active == 0 ? 1 : 0;
    uint32_t h[64] = {0x31564754, PROFILE_ROM_CRC, j->seq + 1, crc32(save, SAVE_SIZE)};
    h[4] = crc32(h, 16);
    multicore_lockout_start_blocking();
    uint32_t irq = save_and_disable_interrupts();
    flash_range_erase(SLOT(n), 4096 + SAVE_SIZE);
    flash_range_program(SLOT(n) + 4096, save, SAVE_SIZE);
    restore_interrupts(irq);
    if (crc32(PAGE(n) + 4096, SAVE_SIZE) != h[3]) {
        multicore_lockout_end_blocking();
        return false;
    }
    irq = save_and_disable_interrupts();
    // Commit the header only after verifying the payload.
    flash_range_program(SLOT(n), (const uint8_t *)h, sizeof h);
    restore_interrupts(irq);
    multicore_lockout_end_blocking();
    if (save_generation(PAGE(n), PROFILE_ROM_CRC) != j->seq + 1)
        return false;
    j->seq++;
    j->active = n;
    return true;
}
