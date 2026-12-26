#pragma once
#include <stdint.h>

void display_init(void);
void display_show(const uint8_t *mono, const uint8_t *planes);
void display_card(const uint8_t *mono);
