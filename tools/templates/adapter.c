#include "pixels.h"

// View zero marks an unclassified screen. Begin with a native center crop.
void draw(void) {
    g.view = 0;
    for (int y = 0; y < HEIGHT; y++)
        for (int x = 0; x < WIDTH; x++) {
            unsigned shade = g.frame[52 + y][44 + x] & 3;
            shade_px(x, y, shade < 2, 3 - shade);
        }
}
