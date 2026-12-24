# ThumbyGB

**A Game Boy on your keychain.** ThumbyGB brings Game Boy games to the original Thumby with custom layouts for its 72 × 40 screen.

[Games](#game-compatibility) · [Companion](#windows-companion) · [Install](#install) · [Add a game](PROFILES.md)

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

## Windows companion

The portable app installs one game at a time, transfers saves, and lets you set zoom and sound. After installation, the game runs entirely on your Thumby.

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
> Flashing replaces your Thumby’s firmware. The companion backs up the stock firmware to `Recovery/<device ID>/` beside the app. Keep that folder to [restore your Thumby](#restore-the-original-firmware).

1. Extract `ThumbyGB-Windows.zip` and run `ThumbyGB.exe` (requires .NET Framework 4.8).
2. Plug in your Thumby and turn it on.
3. Pick your game and click **Choose file…** to select the ROM.
4. Set zoom and sound, then click **Flash to Thumby**. Wait for verification before unplugging.

Zoom defaults to 100%. Sound is experimental and off by default. Reflashing the same game to change these settings preserves your last in-game save.

## Controls

- **Start** — Tap **A + B**.
- **Select** — Hold **A + B** for half a second.

## Saves

Save in-game first. You can transfer saves without selecting a ROM.

- **Download** copies your save to your PC.
- **Upload** replaces the save on your Thumby with a compatible `.sav` file and restarts the device.

**Switching games or restoring the original firmware erases your save.** Download it first.

## Restore the original firmware

1. With the Thumby plugged in, hold **Left + B** as you turn it on.
2. Copy the `.uf2` from your device’s recovery folder to the `RPI-RP2` drive. Wait for the Thumby to restart before unplugging.

## Limitations

Some scenes lose detail at the edges. Link cable multiplayer and the Game Boy Printer are unsupported.

## Build on Windows

Install CMake 3.20+, Ninja, Python 3, Arm GNU Toolchain 13.3, [Pico SDK 2.2.0](https://github.com/raspberrypi/pico-sdk/tree/2.2.0) with TinyUSB, .NET SDK 8+ and the .NET Framework 4.8 targeting pack.

Run the build script from the repository root with your SDK and toolchain paths.

```powershell
.\build.ps1 -PicoSdk C:\dev\pico-sdk -ArmBin C:\dev\arm\bin
```

Omit the paths if `PICO_SDK_PATH` is set and `arm-none-eabi-gcc` is on your `PATH`. To rebuild just the companion with the existing firmware, run `.\build.ps1 -ClientOnly`.

Include [`NOTICES.txt`](NOTICES.txt) when distributing `build/ThumbyGB.exe`.
