#pragma once
#include <stdio.h>
#include "hardware/regs/addressmap.h"
#include "pico/stdio.h"
#include "pico/stdio_usb.h"
#include "crc32.h"

static inline void stream_flash(void) {
    const char *flash = (const char *)XIP_BASE;
    const unsigned size = 0x200000;
    printf("DUMP %u %08x\n", size, (unsigned)crc32(flash, size));
    for (unsigned off = 0; off < size && stdio_usb_connected(); off += 4096)
        stdio_put_string(flash + off, 4096, false, false);
}
