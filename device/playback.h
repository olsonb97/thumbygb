#pragma once
#include <stdint.h>
uint8_t audio_read(uint16_t addr);
void audio_write(uint16_t addr, uint8_t value);
void playback_start(unsigned opts);
void playback_frame(void);
void playback_silence(void);
