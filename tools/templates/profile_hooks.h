#pragma once

// Desktop draft only. Replace these with evidence for this exact ROM.
// All scanlines first. Preserve line 143 because it completes a frame.
static inline bool profile_visible(unsigned y) {
    return true;
}

static inline unsigned profile_first_sprite(void) {
    return 0;
}

static inline void profile_before(unsigned buttons) {}

// Guest SRAM still works in RAM. Never mark an unknown format safe to persist.
static inline void profile_write(uint_fast32_t address) {}

static inline bool profile_save_writing(void) {
    return false;
}

static inline bool profile_valid(const uint8_t *save) {
    return false;
}
