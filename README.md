# ThumbyGB

**A Game Boy on your keychain.** ThumbyGB brings Game Boy games to the original Thumby with custom layouts for its 72 × 40 screen.

[Games](#game-compatibility) · [Companion](#desktop-companion) · [Install](#install) · [Add a game](PROFILES.md)

![A Pokémon Yellow battle against Flareon on Game Boy, alongside ThumbyGB’s attack view and command menu with FIGHT selected](docs/screens/battle.png)

ThumbyGB switches between two views during battle. Both HP bars stay visible while you choose a command, then the attack fills the screen.

> **AI disclosure** · OpenAI Codex contributed substantially to development, testing, and documentation.

## How it works

[Peanut-GB](https://github.com/deltabeard/Peanut-GB) emulates the original game. Each game’s profile switches layouts automatically as you explore, open menus, and battle.

![Move selection, party, inventory, Town Map, Game Corner slots and Pikachu’s Beach on Thumby](docs/screens/gameplay.png)

Even the minigames have custom layouts. The Game Corner fits all three reels beside your balance and payout. Pikachu’s Beach keeps the next wave in view.

<details>
<summary>How dialogue fits on the screen</summary>

Text fills the screen while you read. Press **A** to advance and the game switches back to the action automatically.

![The same Pokémon Yellow encounter on Game Boy and ThumbyGB, with “Wild RATTATA appeared!” filling the Thumby screen](docs/screens/dialogue.png)

</details>

## Desktop companion

The Windows, macOS and Linux app installs one game at a time, transfers saves, and lets you set zoom and sound. After installation, the game runs entirely on your Thumby.

<p align="center"><img src="docs/screens/companion.png" width="660" alt="ThumbyGB Companion with game selection, save transfers, sound, Overworld zoom and controls"></p>

**Overworld zoom** changes how much of the map you see. At **100% (integer)**, each Game Boy pixel maps to one Thumby pixel. Zoom out in 10% steps to **0% (original)** for the full scene. Menus and dialogue stay the same size.

![The same scene at 0%, 50% and 100% overworld zoom](docs/screens/zoom.png)

## Game compatibility

Bring your own unmodified `.gb` or `.gbc` file. The companion checks the ROM version automatically.

| Game | Language | ROM size | ROM CRC32 | Save size | Status |
| --- | --- | --- | --- | --- | --- |
| [Pokémon Yellow](profiles/yellow/) | English | 1 MiB | `7D527D62` | 32 KiB | 🟢 Supported |
| Pokémon Red | — | — | — | — | 🟡 In development |
| Pokémon Blue | — | — | — | — | 🟡 In development |

## Install

> [!IMPORTANT]
> Flashing replaces the original firmware. The companion reads the complete device twice and saves a verified backup before installing. Keep both recovery files for [restoring the original firmware](#restore-the-original-firmware).

Choose the ZIP for your computer in the [Companion builds](https://github.com/olsonb97/thumbygb/actions/workflows/companion.yml). Sign in to GitHub to download a build artifact. These test builds are unsigned on Windows and ad hoc signed on macOS. They have no Apple notarization.

| Platform | What you need | Recovery folder |
| --- | --- | --- |
| Windows x64 | Microsoft Edge WebView2 Runtime and a writable extraction folder | `Recovery` beside the executable |
| macOS 13+, Apple silicon or Intel | Allow the app to access removable drives | `~/Library/Application Support/ThumbyGB/Recovery` |
| Linux x64 | GTK 3, WebKitGTK 4.1, serial port access and USB drive automount | `$XDG_CONFIG_HOME/ThumbyGB/Recovery` or `~/.config/ThumbyGB/Recovery` |

1. Extract the ZIP and open the versioned ThumbyGB app. On Linux, mark the extracted binary executable if your archive manager dropped its permissions.
2. Connect one original Thumby with a USB data cable and turn it on normally. Close any serial monitor and disconnect other RP2040 boards.
3. Pick a game and select your ROM. Use **Choose file…** to change the selection.
4. Set zoom and sound, then click **Flash to Thumby**. Leave the USB cable connected until the app verifies the restarted device.

Zoom defaults to 100%. Sound is experimental and off by default. Reflashing the same game to change these settings preserves your last in-game save.

## Controls

- **Start** — Tap **A + B**.
- **Select** — Hold **A + B** for half a second.

## Saves

Save in-game first. You can transfer saves without selecting a ROM.

- **Download** copies your save to your computer.
- **Upload** replaces the save on your Thumby with a compatible `.sav` file and restarts the device.

**Switching games or restoring the original firmware erases your save.** Download it first.

## Restore the original firmware

1. Find the folder named for your device ID inside the recovery folder listed above.
2. With the Thumby plugged in, hold **Left + B** as you turn it on.
3. Copy the `.uf2` from your device’s recovery folder to the `RPI-RP2` drive. Wait for the Thumby to restart before unplugging.

## Limitations

Some scenes lose detail at the edges. Link cable multiplayer and the Game Boy Printer are unsupported.

## Build the companion

The desktop app uses Go, Wails v2, the system webview and a small TypeScript frontend. It embeds the original released firmware. No Pico SDK, .NET runtime or ROM is needed to build the app.

**Versioning** — Change only `info.productVersion` in [companion/wails.json](companion/wails.json). Use a numeric `major.minor.patch`. The window title, platform metadata, executable, macOS bundle and ZIP names use that value. The firmware reference stays pinned independently.

For a local build use Go 1.27, Node 24 with npm, Python 3.12 and the [Wails build prerequisites](https://wails.io/docs/gettingstarted/installation/). On Ubuntu 24.04 install `build-essential libgtk-3-dev libwebkit2gtk-4.1-dev`. macOS builds use the Xcode command line tools. Put Go’s bin directory on your PATH. Run in Bash or Git Bash on the target OS.

```bash
cd companion
go install "github.com/wailsapp/wails/v2/cmd/wails@$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v2)"
python3 build.py
```

Use `python` on Windows. The package is written to the repository’s `build/packages/` directory. Distribute the entire ZIP with the notices. The first build downloads the original Windows release and verifies both the archive and the firmware resource. For a local copy use `python3 build.py --archive /path/to/ThumbyGB-Windows.zip`. The desktop app itself runs offline.

### Compatibility checks

After building, run `go test -tags webkit2_41 ./...` from `companion/`. The simulated device exercises the stock backup, install, settings changes, save transfers and failure paths without using USB. For the byte-for-byte comparison with the original Windows code, use the .NET 10 SDK and run the following in Bash on Linux.

```bash
dotnet run --project compat/Reference.csproj -- compat/out
THUMBYGB_REFERENCE="$PWD/compat/out" go test -race -v ./internal/...
```

The [build workflow](.github/workflows/companion.yml) runs the reference tests before packaging. They use synthetic data. Before a public release, verify first install, in-game saving, download, upload, changing settings and recovery on hardware.

### Firmware and legacy Windows client

Install CMake 3.20+, Ninja, Python 3, Arm GNU Toolchain 13.3, [Pico SDK 2.2.0](https://github.com/raspberrypi/pico-sdk/tree/2.2.0) with TinyUSB, .NET SDK 8+ and the .NET Framework 4.8 targeting pack.

The original Windows build script builds the firmware and legacy C# reference app. It does not change the firmware pinned by the cross-platform build. Run it from the repository root with your SDK and toolchain paths.

```powershell
.\build.ps1 -PicoSdk C:\dev\pico-sdk -ArmBin C:\dev\arm\bin
```

Omit the paths if `PICO_SDK_PATH` is set and `arm-none-eabi-gcc` is on your `PATH`. To rebuild just the companion with the existing firmware, run `.\build.ps1 -ClientOnly`.

Include [`NOTICES.txt`](NOTICES.txt) when distributing `build/ThumbyGB.exe`.
