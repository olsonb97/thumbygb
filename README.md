# ThumbyGB

ThumbyGB brings Game Boy games to the original Thumby with custom layouts for its 72 × 40 screen.

[Download](https://github.com/olsonb97/thumbygb/releases/latest) · [Compatibility](#game-compatibility) · [Install](#install) · [Add a game](PROFILES.md)

> **AI disclosure** · OpenAI Codex contributed substantially to development, testing, and documentation.

## How it works

[Peanut-GB](https://github.com/deltabeard/Peanut-GB) emulates the original game. Each game’s profile switches layouts automatically as needed.

ThumbyGB can rearrange a screen or split it into separate views to make room for text, controls, and gameplay. Profiles can adapt menus, maps, and minigames individually.

![A Pokémon Yellow battle against Flareon on Game Boy, alongside ThumbyGB’s attack view and command menu with FIGHT selected](docs/screens/battle.png)

![Move selection, party, inventory, Town Map, Game Corner slots and Pikachu’s Beach on Thumby](docs/screens/gameplay.png)

Dialogue can use the full screen so the text stays readable. The profile returns to the scene when you dismiss the dialogue.

![The same Pokémon Yellow encounter on Game Boy and ThumbyGB, with “Wild RATTATA appeared!” filling the Thumby screen](docs/screens/dialogue.png)

## Desktop companion

The Windows, macOS and Linux app installs one game at a time, transfers saves, and lets you set zoom and sound. After installation, the game runs entirely on your Thumby.

![ThumbyGB Companion with game selection, save transfers, sound, overworld zoom, and controls](docs/screens/companion.png)

**Overworld zoom** changes how much of the map you see in games that support it. At **100% (integer)**, each Game Boy pixel maps to one Thumby pixel. Zoom out in 10% steps to **0% (original)** for the full scene. Menus and dialogue stay the same size.

![The same scene at 0%, 50% and 100% overworld zoom](docs/screens/zoom.png)

## Game compatibility

The companion checks that your game file matches a supported ROM revision.

| Game | Language | ROM size | ROM CRC32 | Save size | Status |
| --- | --- | --- | --- | --- | --- |
| [Pokémon Yellow](profiles/yellow/) | English | 1 MiB | `7D527D62` | 32 KiB | 🟢 Supported |
| Pokémon Red | — | — | — | — | 🟡 In development |
| Pokémon Blue | — | — | — | — | 🟡 In development |

## Install

Flashing a stock Thumby replaces its firmware and files. Use **Back up firmware** under **Your Thumby** to [save a copy](#firmware-backups) first.

Choose the ZIP for your platform from [GitHub Releases](https://github.com/olsonb97/thumbygb/releases/latest). Windows builds are unsigned. macOS builds are ad hoc signed and unnotarized.

| Platform | What you need |
| --- | --- |
| Windows x64 | Microsoft Edge WebView2 Runtime |
| macOS 13.1+, Apple silicon or Intel | Allow the app to access removable drives |
| Linux x64 | GTK 3, WebKitGTK 4.1, serial port access and USB drive automount |

1. Extract the ZIP and open the versioned ThumbyGB app. On Linux, mark the extracted binary executable if your archive manager dropped its permissions.
2. Plug in your Thumby and turn it on. Close any serial monitor and disconnect other RP2040 boards.
3. Pick a game and select your ROM. Use **Choose file…** to change the selection.
4. Choose your **Firmware settings** and any **Profile settings**, then click **Flash to Thumby**. Leave USB connected until the app verifies the restarted device.

Yellow’s overworld zoom defaults to 100%. Sound is off by default, and grayscale defaults to dithered. Temporal grayscale is experimental and can show flicker or bands depending on the OLED. Reflashing the same game to change these settings preserves your last in-game save.

## Controls

- **Start** — Tap **A + B**.
- **Select** — Hold **A + B** for half a second.

## Saves

Save in-game first. You can transfer saves without selecting a ROM.

- **Download** copies your save to your computer.
- **Upload** replaces the save on your Thumby with a compatible `.sav` file and restarts the device. Identical saves skip the write and restart.

Before replacing a different save, the companion asks where to store a verified `.sav` backup. Cancel the picker to keep the current save. To restore a backup, choose **Upload** and select that file.

If the device has stopped but still reports a committed save, **Download** can recover that save after validation. Flash and upload stay disabled. Progress that never finished saving may be missing.

## Firmware backups

**Back up firmware** saves the entire flash as a verified `.uf2`, including any game, files, and saved progress. Back up stock or current ThumbyGB firmware over USB in normal mode. A stock backup restarts the device.

For older ThumbyGB builds or unknown firmware, start the Thumby in RP2040 bootloader mode and wait for the `RPI-RP2` drive. The companion uses [Raspberry Pi picotool](https://github.com/raspberrypi/picotool#readme), which must be on your `PATH` with access to the bootloader USB interface. On Windows this may require a WinUSB driver for `RP2 Boot (Interface 1)`.

To restore a backup, start in bootloader mode and copy the `.uf2` to `RPI-RP2`. Hold **Left + B** while powering on a Thumby running ThumbyGB. For stock firmware, see the [Thumby recovery instructions](https://thumby.us/FAQ/). Restore replaces the entire flash. Download your current save first if you want to keep it.

## Limitations

Some scenes lose detail at the edges.

## Build the companion

The desktop app uses Go, Wails v2, the system webview and TypeScript. The build compiles and embeds the Thumby firmware from the same checkout. It needs no ROM.

**Versioning** — Set `info.productVersion` in [companion/wails.json](companion/wails.json) to a numeric `major.minor.patch`. The window title, platform metadata, executable, macOS bundle and ZIP names use that value.

Use Go 1.27, Node 24 with npm, Python 3.12, and the [Wails build prerequisites](https://wails.io/docs/gettingstarted/installation/). On Ubuntu 24.04 install `build-essential libgtk-3-dev libwebkit2gtk-4.1-dev`. macOS builds use the Xcode command line tools.

For the firmware, install CMake 3.20+, Ninja, Arm GNU Toolchain 13.3, and [Pico SDK 2.2.0](https://github.com/raspberrypi/pico-sdk/tree/2.2.0) with TinyUSB. Set `PICO_SDK_PATH` and put the Arm toolchain and Go’s bin directory on your PATH. Run in Bash or Git Bash on the target OS.

```bash
cd companion
go install "github.com/wailsapp/wails/v2/cmd/wails@$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v2)"
python3 build.py
```

Use `python` on Windows. The package is written to the repository’s `build/packages/` directory. Distribute the entire ZIP with the notices. The desktop app runs offline.

### Compatibility checks

After building, run `go test -tags webkit2_41 ./...` from `companion/`. The simulated device exercises the stock backup, install, settings changes, save transfers and failure paths without using USB. For the byte-for-byte comparison with the original Windows code, use the .NET 10 SDK and run the following in Bash on Linux.

```bash
dotnet run --project compat/Reference.csproj -- compat/out
THUMBYGB_REFERENCE="$PWD/compat/out" go test -race -v ./internal/...
```

The compatibility tests check the original game profile, 32,768 save mutations, and 68 image, UF2, and recovery comparisons using synthetic data. The device tests cover interrupted saves, drive changes, stale confirmations, and failed readback.

### Hardware test checklist

Use a disposable save when testing on a physical Thumby.

1. Confirm normal USB discovery. Use **Back up firmware** to save the stock firmware before the first install.
2. Save in-game, wait for completion, power-cycle, then download twice without selecting a ROM. Compare the files byte for byte.
3. Change zoom and sound, reflash, then verify the save still loads and downloads identically.
4. Upload a second valid save and choose a destination for the backup. Download the new save and compare the bytes. Restore the first save from your backup and confirm it loads.
5. Confirm cancelling a flash or upload leaves the device untouched. Test the [manual restore](#firmware-backups) with the matching backup file and verify the original menu boots.

### Firmware and legacy Windows client

The legacy C# reference app also needs .NET SDK 8+ and the .NET Framework 4.8 targeting pack. Run the Windows build script from the repository root with your SDK and toolchain paths.

```powershell
.\build.ps1 -PicoSdk C:\dev\pico-sdk -ArmBin C:\dev\arm\bin
```

Omit the paths if `PICO_SDK_PATH` is set and `arm-none-eabi-gcc` is on your `PATH`. To rebuild just the companion with the existing firmware, run `.\build.ps1 -ClientOnly`.

Include [`NOTICES.txt`](NOTICES.txt) when distributing `build/ThumbyGB.exe`.
