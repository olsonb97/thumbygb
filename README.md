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

The Windows, macOS and Linux app identifies your game, lets you adjust its settings, and installs it on your Thumby. You can also transfer saves and back up or restore firmware.

![The companion with a game selected, firmware and profile settings on the left, and the connected device and supported games on the right](docs/screens/companion.png)

**Firmware settings** control sound and grayscale. Sound is off by default. **Dithered** uses patterns of black and white pixels. **Temporal** cycles through frames to show shades of gray. It’s experimental and may show flicker or banding.

**Profile settings** depend on the game. Overworld zoom defaults to **100% (integer)**, where each Game Boy pixel maps to one Thumby pixel. Zoom out in 10% steps to **0% (original)** for the full scene. Menus and dialogue stay the same size.

![The same scene at 0%, 50% and 100% overworld zoom](docs/screens/zoom.png)

## Game compatibility

The companion checks that your game file matches a supported ROM revision.

| Game | Language | ROM size | ROM CRC32 | Save size | Status |
| --- | --- | --- | --- | --- | --- |
| [Pokémon Yellow](profiles/yellow/) | English | 1 MiB | `7D527D62` | 32 KiB | 🟢 Supported |
| Pokémon Red | — | — | — | — | 🟡 Planned for 0.4 |
| Pokémon Blue | — | — | — | — | 🟡 Planned for 0.4 |

## Install

**Flashing replaces the stock firmware and files.** To keep a copy, use [Back up firmware](#firmware-backups) under **Your Thumby** before flashing. Firmware backups are manual in 0.3.0. If you’re upgrading from 0.2.0, keep your [Recovery folder](https://github.com/olsonb97/thumbygb/blob/v0.2.0/README.md#install).

Choose the ZIP for your platform from [GitHub Releases](https://github.com/olsonb97/thumbygb/releases/latest). Windows builds are unsigned. macOS builds are ad hoc signed and unnotarized.

| Platform | What you need |
| --- | --- |
| Windows x64 | Microsoft Edge WebView2 Runtime |
| macOS 13.1+, Apple silicon or Intel | Allow the app to access removable drives |
| Linux x64 | GTK 3, WebKitGTK 4.1, serial port access and USB drive automount |

1. Extract the ZIP and open ThumbyGB. On Linux, mark the extracted binary executable if needed.
2. Plug in your Thumby and turn it on. Close any serial monitor and disconnect other RP2040 boards.
3. Click **Choose file** to select your ROM. The companion identifies its profile automatically. Expand a row under **Supported games** to see the expected SHA-256.
4. Choose your **Firmware settings** and any **Profile settings**, then click **Flash to Thumby**. Leave USB connected until the app verifies the restarted device.

Reflash the same game to apply new settings or firmware updates. Your last in-game save carries over.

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

**Back up firmware** copies all 2 MiB of flash into a 4 MiB `.uf2` file. Keep this file private. It includes the installed game, files and saves. If a restart is needed, the companion asks first. Older ThumbyGB builds use a temporary reader in RAM, then return to the installed firmware.

**Restore firmware** replaces everything on your Thumby. Download your current save first if you want to keep it. Accept the overwrite warning, select a backup `.uf2`, then review the detected firmware before confirming.

The companion only restores recognized stock and ThumbyGB images. It can verify known builds offline. For unfamiliar stock builds it may fetch a reference image from TinyCircuits without uploading your backup. After a restore it verifies ThumbyGB and the active save. For stock firmware it checks that the device reconnects, so check your files on the Thumby.

For unknown firmware or an unresponsive device, follow the [Thumby recovery instructions](https://thumby.us/FAQ/) to enter bootloader mode. Once the `RPI-RP2` drive appears, you can back up the device or restore a recognized image.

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

Use `python` on Windows. The package is written to the repository’s `build/packages/` directory. Distribute the entire ZIP with the notices.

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
5. Confirm cancelling a flash or upload leaves the device untouched. Use [Restore firmware](#firmware-backups) with the matching backup file and verify the original menu boots.

### Firmware and legacy Windows client

The legacy C# reference app also needs .NET SDK 8+ and the .NET Framework 4.8 targeting pack. Run the Windows build script from the repository root with your SDK and toolchain paths.

```powershell
.\build.ps1 -PicoSdk C:\dev\pico-sdk -ArmBin C:\dev\arm\bin
```

Omit the paths if `PICO_SDK_PATH` is set and `arm-none-eabi-gcc` is on your `PATH`. To rebuild just the companion with the existing firmware, run `.\build.ps1 -ClientOnly`.

Include [`NOTICES.txt`](NOTICES.txt) when distributing `build/ThumbyGB.exe`.
