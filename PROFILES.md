# Adding a game

Each supported ROM has a [catalog entry](companion/internal/device/catalog/) and its own firmware binary. The companion chooses the profile by ROM hash and installs one game at a time. Several entries can share a renderer, settings and save rules. Only the installed game uses the two save slots. Switching games backs up the outgoing save to a file you choose.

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

Use a new directory for each review. Keep ROMs, saves, inputs and generated galleries out of Git. To check the simulator with a synthetic cartridge, run `python tools/test_profile_lab.py`.

## Implement the display

| Draft file | Purpose |
| --- | --- |
| `identity.json` | ROM size, SHA-256, CRC32 and cartridge metadata |
| `profile.json` | Starter catalog entry with the exact cartridge identity |
| `adapter.c` | Replace the centered crop in `draw()` with screen-specific layouts |
| `profile_hooks.h` | Scanline and sprite selection, input handling and save checks |
| `screens.csv` | Record screen triggers, input sequences and hardware observations |

Start with [Yellow’s layout dispatcher](profiles/yellow/layout.c). Check the current ROM bank, stack, tiles, window registers and sprites together. Guest WRAM address `a` maps to `g.ram[a - 0xc000]`. The tile buffer can be one frame ahead of the visible image.

- Assign stable view IDs in the range 1–255. Zero marks an unclassified screen.
- Read the low two bits of `g.frame[y][x]` for the Game Boy shade. Draw through [pixels.h](core/pixels.h). Each OLED byte stores eight vertical pixels, least significant bit first.
- Repaint all 360 bytes on each presentation unless intentionally holding the last page. Check cropped edges, cursor movement, blinking prompts and scene cuts.
- Keep every scanline until the layouts work. The core always keeps scanline 143 to complete the frame. Include the first frame after each transition when reducing the rendered area. See [Yellow’s hooks](profiles/yellow/profile_hooks.h).
- Keep the physical button mapping in [input.c](core/input.c). Use `profile_before` for game-specific input behavior.
- Use `shade_px` for artwork where you have the original Game Boy shade. Supply the monochrome fallback and the OLED brightness from 0 (black) to 3 (white). Use `px` for solid text and UI, and `lcd_clear` when replacing a screen.
- If the profile has settings, define `PROFILE_CONFIGURE` as a function that accepts the packed options word. Yellow decodes overworld zoom there and passes its player anchor to `init_field_view()`. At 100%, draw the native crop. For other steps, call `draw_scaled_field()` and keep its source rows available on transitions.

## Review a sequence

A recording uses one byte per emulated frame. Combine the following bits or use zero to release all buttons.

| A | B | Select | Start | Right | Left | Up | Down |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 2 | 4 | 8 | 16 | 32 | 64 | 128 |

```powershell
python tools/profile_lab.py review $rom --draft drafts/mygame --pad drafts/intro.pad --start 600 --frames 750 --every 2 --out build/review-02
```

This replays from boot through frame 750 and starts sampling at frame 600. Omit `--pad` for an unattended run. With `--draft`, the tool checks the ROM against `identity.json` and, when present, the identity fields in `profile.json`. It compiles the C files in the draft folder. Omit `--draft` to detect a registered cartridge and use its catalog renderer, or require a specific match with `--profile yellow`.

Use `--save path/to/copy.sav` to start with a validated 32 KiB save. The simulator leaves the input unchanged. Add `--temporal` to compare all three display passes and preview their average brightness. Flicker still needs a hardware check. Use `--profile-bits 0x300` for 70% zoom with the overworld zoom setting.

The tool runs the renderer twice from a fresh start, once with all scanlines and once with the profile’s scanline selection. It checks every OLED update, including view IDs and presentation holds, even outside the gallery’s sampling interval. Both runs use the same sprite selection and layout logic, so a match alone cannot establish readability.

Review `screens.html` for legibility and `report.json` for the selected renderer, coverage and hashes. In `frames.csv`, `source_changed` tracks visible shades and `hold_ticks` counts extra display periods before the new page appears. A hold exceeding 65,535 ticks on one guest frame stops the review to catch drafts that keep requesting another hold.

## Integrate a profile

1. Put the renderer’s C files and headers in `profiles/<renderer>/`. The simulator and device compile every `.c` in that directory. Keep test programs elsewhere.
2. Complete the draft’s `profile.json` and copy it to `companion/internal/device/catalog/<key>.json`. The filename sets the firmware key. Use lowercase letters, digits, underscores and hyphens, starting with a letter. Follow [yellow.json](companion/internal/device/catalog/yellow.json) for the field names.
3. Use the generated `sha256`, `crc32` and `rom_bytes`. Each build supplies `PROFILE_ROM_SHA256`, `PROFILE_ROM_CRC` and `THGB_ROM_BYTES` to the C code. Give each revision a distinct `save_name`. Only add known older builds of the same cartridge to `restore_digests`, using SHA-256 of the firmware region padded with 0xff to offset 0x70000.
4. Match `save_format` to a validator in [catalog.go](companion/internal/device/catalog.go). Verify the game’s final save write, timing and checksum before reusing a format. Implement `profile_write`, `profile_save_writing` and `profile_valid` in the renderer. Test incomplete writes and recovery from the previous slot.
5. Set `sound` and list the visible adaptations in `changes`. Omit `settings` to show only firmware controls. Bits 0–7 belong to the firmware. Profile settings use bits 8–31. Define `encode` and `validProfileBits` together in [catalog.go](companion/internal/device/catalog.go) so flash and restore accept the same values. Decode them in `PROFILE_CONFIGURE`. For example, `overworldZoom` stores 0–10 steps out from 100% in bits 8–11.
6. From `companion/`, run `python build.py` and `go test -tags webkit2_41 ./...`. The tests cover two-way game switches, stale files, canceled backups, and recovery with synthetic data. The app checks each embedded firmware against its ROM identity.

   Rebuild the bundle after changing a catalog entry or firmware source. The manifest covers the full catalog, `CMakeLists.txt`, the core, device and vendor sources, and each selected renderer’s sources.

7. Before listing support, test both switch directions with disposable saves on a Thumby. Confirm the outgoing save is backed up, the new game starts empty, and a same-game settings change keeps the save. Check controls, restart verification, SRAM use and readability.

### Related editions

For Red and Blue, start with two private drafts and compare the memory addresses, bank numbers, menu triggers and save layout. If they match, use one renderer directory for both catalog entries. Isolate confirmed differences in a small table selected by `PROFILE_ROM_CRC`. Replay and test each edition separately. A raw save may be valid for more than one edition, so always check the destination game named in the upload dialog.

| Flash offset | Contents |
| --- | --- |
| `0x000000` | Firmware |
| `0x070000` | Cartridge metadata and options |
| `0x080000` | ROM |
| `0x1E0000`, `0x1F0000` | Alternating save slots |
