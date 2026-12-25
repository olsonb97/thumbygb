# Adding a game

A profile pairs an exact cartridge revision with a renderer and save rules. The desktop tool builds a draft without touching a Thumby. Only the English Yellow profile is currently wired into the firmware and desktop app.

## Inspect a cartridge

Use Python 3.10+ and a native GCC matching Python’s architecture. Work with a private copy of the ROM. The tool compiles and loads local C code, so use trusted drafts.

```powershell
$rom = Read-Host 'Path to your ROM copy'
python tools/profile_lab.py inspect $rom
python tools/profile_lab.py init $rom drafts/mygame
python tools/profile_lab.py review $rom --draft drafts/mygame --frames 1800 --every 60 --out build/review-01
Start-Process build/review-01/screens.html
```

The tool checks the header, cartridge type, mapper and memory requirements. The current layout allows up to 1 MiB of ROM and 32 KiB of cartridge RAM. Color-only games, unsupported mappers and special hardware need separate work.

Use a new directory for each review. Keep ROMs, saves, inputs and generated galleries out of Git.

## Implement the display

| Draft file | Purpose |
| --- | --- |
| `identity.json` | ROM size, SHA-256, CRC32 and cartridge metadata |
| `adapter.c` | Replace the centered crop in `draw()` with screen-specific layouts |
| `profile_hooks.h` | Scanline and sprite selection, input handling and save checks |
| `screens.csv` | Record screen triggers, input sequences and hardware observations |

Start with [Yellow’s layout dispatcher](profiles/yellow/layout.c). Check the current ROM bank, stack, tiles, window registers and sprites together. Guest WRAM address `a` maps to `g.ram[a - 0xc000]`. The tile buffer can be one frame ahead of the visible image.

- Assign stable view IDs in the range 1–255. Zero marks an unclassified screen.
- Read the low two bits of `g.frame[y][x]` for the Game Boy shade. Draw through [pixels.h](core/pixels.h). Each OLED byte stores eight vertical pixels, least significant bit first.
- Repaint all 360 bytes on each presentation unless intentionally holding the last page. Check cropped edges, cursor movement, blinking prompts and scene cuts.
- Keep every scanline until the layouts work. Scanline 143 completes a frame. Include the first frame after each transition when reducing the rendered area. See [Yellow’s hooks](profiles/yellow/profile_hooks.h).
- Keep the physical button mapping in [input.c](core/input.c). Use `profile_before` for game-specific input behavior.
- For overworld zoom, define `PROFILE_FIELD_X` and `PROFILE_FIELD_Y` at the player’s screen center in `profile_hooks.h`. Draw the native crop at 100% and call `draw_scaled_field()` when `g.field.scaled` is set. Keep the source rows from `g.field.y[0]` through `g.field.y[HEIGHT] - 1` available on transitions. Other layouts remain independent.

## Review a sequence

A recording uses one byte per emulated frame. Combine the following bits or use zero to release all buttons.

| A | B | Select | Start | Right | Left | Up | Down |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 2 | 4 | 8 | 16 | 32 | 64 | 128 |

```powershell
python tools/profile_lab.py review $rom --draft drafts/mygame --pad drafts/intro.pad --start 600 --frames 750 --every 2 --out build/review-02
```

This replays from boot through frame 750 and starts sampling at frame 600. Omit `--pad` for an unattended run. Use `--yellow` in place of `--draft drafts/mygame` to inspect the existing profile with the matching Yellow ROM.

The tool compares every OLED update with a second run that renders all scanlines. Review `screens.html` for legibility, `frames.csv` for scene changes and `report.json` for coverage and hashes. Both runs share the same layout logic, so a match alone cannot establish readability.

## Integrate a profile

1. Move the finished renderer into `profiles/<game>/`. Select its source files and include directory in [CMakeLists.txt](CMakeLists.txt). Build each profile separately and retain size optimization for the renderer.
2. Set `PROFILE_ROM_CRC` and `THGB_ROM_BYTES` for the exact ROM. Verify the emulator supports its mapper and RAM banking. Keep the game-specific rules outside [machine.c](core/machine.c).
3. Identify the final save write and distinguish scratch memory from persistent data. Update `profile_write`, `profile_valid` and the corresponding desktop validator. Confirm that an interrupted write leaves the previous slot readable.
4. Add a [desktop profile](companion/internal/device/image.go) with its SHA-256, CRC32, length, language, default save filename and validator. The cross-platform build currently pins one firmware image in [prepare.py](companion/prepare.py). A second game needs a separate verified firmware resource and a profile-specific selection in the packager. Keep the original compatibility fixtures for Yellow.
5. Verify both game-switch directions with disposable data. Check button chords, save round trips, same-game updates, restart verification, timing, SRAM use and readability on a physical Thumby before listing support.

| Flash offset | Contents |
| --- | --- |
| `0x000000` | Firmware |
| `0x070000` | Cartridge metadata and options |
| `0x080000` | ROM |
| `0x1E0000`, `0x1F0000` | Alternating save slots |
