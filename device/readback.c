#include <string.h>
#include "hardware/flash.h"
#include "hardware/watchdog.h"
#include "pico/stdlib.h"
#include "flash_dump.h"

#if !PICO_NO_FLASH
#error The backup reader must run entirely from RAM
#endif

int main(void) {
    // Configure XIP for reads from the installed flash while executing in SRAM.
    flash_start_xip();
    stdio_init_all();

    char command[16];
    unsigned length = 0;
    absolute_time_t expiry = make_timeout_time_ms(45000);
    while (!time_reached(expiry)) {
        int c = getchar_timeout_us(2000);
        if (c < 0 || c == '\r')
            continue;
        if (c != '\n') {
            if (length < sizeof command)
                command[length++] = c;
            continue;
        }
        if (length < sizeof command) {
            command[length] = 0;
            if (!strcmp(command, "TGB?")) {
                puts("THGB-BACKUP1");
            } else if (!strcmp(command, "TGB DUMP")) {
                stream_flash();
                // Polling must not keep a stranded reader alive.
                expiry = make_timeout_time_ms(15000);
            } else if (!strcmp(command, "TGB RUN")) {
                puts("RUN");
                stdio_flush();
                sleep_ms(80);
                break;
            }
        }
        length = 0;
    }
    watchdog_reboot(0, 0, 0);
    while (true)
        tight_loop_contents();
}
