"""Inspect a cartridge, seed an isolated desktop adapter, review a button trace.

See PROFILES.md. Inputs are read-only. The tool never opens a serial port.
Use only trusted local adapter code. Native code runs with your permissions.
"""

import argparse
import base64
import csv
import ctypes as c
import hashlib
import html
import json
from pathlib import Path
import shutil
import struct
import subprocess
import sys
import zlib

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
sys.path.insert(0, str(ROOT / "companion"))
from firmware import catalog_fields, profiles
# Conservative subset of the vendor core's gb_init tables. No RTC, special
# peripherals, rumble, or MBC2 half-byte SRAM in this starting configuration.
MAPPERS = {0: 0, 1: 1, 2: 1, 3: 1, 8: 0, 9: 0, 17: 3, 18: 3, 19: 3, 25: 5, 26: 5, 27: 5}
ROM_FIELDS = ("sha256", "crc32", "rom_bytes")
SOURCE_SHADES = bytes(255 - 85 * (i & 3) for i in range(256))


def cartridge(path):
    with path.open("rb") as stream:
        data = stream.read(8 * 1024 * 1024 + 1)
    if not 0x150 <= len(data) <= 8 * 1024 * 1024:
        raise ValueError("Expected a cartridge header and at most 8 MiB")
    kind, size, ram = data[0x147:0x14A]
    declared = 32768 << size if size <= 8 else None
    problems = []
    if ((-sum(data[0x134:0x14D]) - 25) & 255) != data[0x14D]:
        problems.append("Header checksum mismatch")
    if declared != len(data):
        problems.append("Unsupported bank code or incorrect file length")
    if len(data) > 1048576:
        problems.append("Beyond the current 1 MiB ROM region")
    if data[0x143] == 192:
        problems.append("Color-only cartridge")
    if kind not in MAPPERS:
        problems.append("Mapper or peripheral requires separate review")
    elif MAPPERS[kind] == 0 and (size or ram > 2):
        problems.append("An unbanked cartridge can address only 32 KiB ROM and 8 KiB RAM")
    if kind in (0, 1, 17, 25) and ram:
        problems.append("Cartridge type has no RAM but the header declares RAM")
    if ram not in (0, 1, 2, 3):
        problems.append("Unsupported RAM code or more than 32 KiB SRAM")
    info = dict(
        sha256=hashlib.sha256(data).hexdigest(),
        crc32=f"{zlib.crc32(data):08x}",
        rom_bytes=len(data),
        cartridge_type=f"{kind:02x}",
        mapper=MAPPERS.get(kind),
        ram_code=ram,
        color_flag=f"{data[0x143]:02x}",
        header_title=data[0x134:0x143].split(b"\0")[0].decode("ascii", "replace"),
        draft_blockers=problems,
    )
    return data, info


def initialize(folder, info):
    folder.mkdir(parents=True, exist_ok=False)
    for name in ("adapter.c", "profile_hooks.h"):
        shutil.copyfile(HERE / "templates" / name, folder / name)
    (folder / "identity.json").write_text(
        json.dumps(info, indent=2) + "\n", encoding="utf8"
    )
    entry = dict(title=info["header_title"], language="", renderer=folder.name,
                 save_name=folder.name + ".sav", save_format="", sound=False, changes=[])
    entry.update({field: info[field] for field in ROM_FIELDS})
    (folder / "profile.json").write_text(json.dumps(entry, indent=2) + "\n", encoding="utf8")
    (folder / "screens.csv").write_text(
        "view,screen,signal,trace,guest_frame,expected,observed,physical_check\n"
        "0,unclassified,default,boot,1,requires review,,\n",
        encoding="utf8",
    )


def registered_profile(info, key=None):
    for name, game in profiles().items():
        if key is not None and key != name:
            continue
        if all(game[k] == info[k] for k in ROM_FIELDS):
            return name, game
    raise ValueError(f"Cartridge does not match {key or 'any registered profile'}")


def load_host(dll, key, renderer):
    host = c.CDLL(str(dll.resolve()))
    host.peek.restype = c.c_void_p
    host.info.restype = c.c_uint
    host.machine_init.argtypes = (c.c_void_p, c.c_void_p, c.c_uint)
    host.use_full_raster.restype = host.lcd_subframes.restype = None
    host.profile_key = key
    host.renderer = renderer
    return host


def compile_host(out, info, draft, key=None, *, create_output=False):
    core = ROOT / "core"
    cmd = [
        "gcc",
        "-dynamiclib" if sys.platform == "darwin" else "-shared",
        "-O3",
        "-DSIMULATOR",
        "-DENABLE_SOUND=1",
        "-DMINIGB_APU_AUDIO_FORMAT_S16SYS=1",
        "-DAUDIO_SAMPLE_RATE=11946",
        "-DTHGB_ROM_BYTES=" + str(info["rom_bytes"]),
        "-DPROFILE_ROM_CRC=0x" + info["crc32"] + "u",
        '-DPROFILE_ROM_SHA256="' + info["sha256"] + '"',
        "-I" + str(core),
    ]
    if sys.platform != "win32":
        cmd.append("-fPIC")
    if draft:
        folder = draft.resolve()
        identity = json.loads((folder / "identity.json").read_text(encoding="utf8"),
                              object_pairs_hook=catalog_fields)
        if identity != info:
            raise ValueError("Wrong ROM revision or changed draft identity")
        entry = folder / "profile.json"
        if entry.exists():
            game = json.loads(entry.read_text(encoding="utf8"), object_pairs_hook=catalog_fields)
            if not isinstance(game, dict) or any(game.get(k) != info[k] for k in ROM_FIELDS):
                raise ValueError("Draft profile.json does not match this ROM")
        key = folder.name
    else:
        key, game = registered_profile(info, key)
        folder = ROOT / "profiles" / game["renderer"]
    cmd.extend(["-I" + str(folder), "-I" + str(ROOT / "vendor")])
    sources = sorted(path for path in folder.glob("*.c") if path.is_file())
    if not sources or not (folder / "profile_hooks.h").is_file():
        raise ValueError(f"Expected profile_hooks.h and C sources in {folder}")
    if create_output:
        out.mkdir(parents=True, exist_ok=False)
    dll = out.absolute() / "review.dll"
    subprocess.run(
        cmd
        + [
            str(core / "machine.c"),
            str(core / "pixels.c"),
            str(ROOT / "vendor" / "minigb_apu.c"),
            str(ROOT / "tools" / "simulator.c"),
            *map(str, sources),
            "-o",
            str(dll),
        ],
        check=True,
    )
    return load_host(dll, key, folder.name)


def png(w, h, pixels):
    def chunk(tag, b):
        return (
            struct.pack(">I", len(b)) + tag + b + struct.pack(">I", zlib.crc32(tag + b))
        )

    rows = b"".join(b"\0" + pixels[j : j + w] for j in range(0, w * h, w))
    raw = (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 0, 0, 0, 0))
        + chunk(b"IDAT", zlib.compress(rows))
        + chunk(b"IEND", b"")
    )
    return base64.b64encode(raw).decode("ascii")


def capture(page, n, v, source, lcd):
    planes = [lcd[i:i+360] for i in range(0, len(lcd), 360)]
    oled = bytes(
        sum((plane[(y // 8) * 72 + x] >> (y % 8)) & 1 for plane in planes) * 255 // len(planes)
        for y in range(40)
        for x in range(72)
    )
    label = "Unclassified" if v == 0 else f"View {v}"
    page.write(
        f"<figure><b>Frame {n:,} · {label}</b>"
        f'<img width="320" alt="Source" src="data:image/png;base64,{png(160,144,source)}">'
        f'<img width="432" alt="OLED" src="data:image/png;base64,{png(72,40,oled)}"></figure>\n'
    )


def review(args, rom, info):
    available = args.pad.stat().st_size if args.pad else 600
    count = args.frames if args.frames is not None else available
    if count > 0xffffffff:
        raise ValueError("Frame count exceeds the simulator's 32-bit counter")
    if count < args.start:
        raise ValueError("No inputs at the requested start frame")
    buttons = None
    if args.pad:
        if available < count:
            raise ValueError("Input recording is shorter than the requested run")
        with args.pad.open("rb") as trace:
            buttons = trace.read(count)
        if len(buttons) != count:
            raise ValueError("Input recording changed while reading")
    save = None
    if args.save:
        with args.save.open("rb") as stream:
            save = stream.read(32769)
        if len(save) != 32768:
            raise ValueError("Expected a 32 KiB save")
    options = 1 | (8 if args.temporal else 0) | args.profile_bits
    planes = (c.c_ubyte * 1080)()
    out = args.out
    reference = compile_host(out, info, args.draft, args.profile, create_output=True)
    # machine_init resets the core, but each renderer may also have file-local
    # or function-local static state. Give both passes a fresh module.
    replay = out / "cropped.dll"
    shutil.copyfile(out / "review.dll", replay)
    cropped = load_host(replay, reference.profile_key, reference.renderer)
    views, sample, stale = {}, 0, 0
    inputs = hashlib.sha256()
    digest = hashlib.sha256()
    for full, host in ((True, reference), (False, cropped)):
        host.use_full_raster(int(full))
        if host.machine_init(rom, save, options):
            raise ValueError("Cartridge initialization failed")
        if save is not None and not host.info(7):
            raise ValueError("Save rejected by this profile")
        source, oled = host.peek(5), host.peek(6)
        draws, last, last_n, last_pic, last_lcd = 0, None, -args.every, None, None
        path = out / "reference.bin"
        with (out / "screens.html").open(
            "w" if full else "a", encoding="utf8"
        ) as page, (out / "frames.csv").open(
            "w" if full else "a", newline="", encoding="utf8"
        ) as trace, path.open(
            "wb" if full else "rb"
        ) as ref:
            if full:
                page.write(
                    '<!doctype html><meta charset="utf-8"><title>Profile review</title>'
                    "<style>body{background:#191c20;color:#eee;font:16px system-ui;max-width:820px;margin:2rem auto}"
                    "figure{margin:1rem 0;padding:1rem;background:#272c30}b{display:block;margin-bottom:1rem}"
                    "img{image-rendering:pixelated;vertical-align:middle;max-width:48%;height:auto;margin:1%}</style>"
                    "<h1>Profile review</h1>Game Boy source · Thumby output<br>"
                    + html.escape(info["header_title"])
                    + " · "
                    + info["sha256"][:12]
                )
                rows = csv.writer(trace)
                rows.writerow(
                    (
                        "frame",
                        "view",
                        "bank",
                        "pc",
                        "lit_subpixels" if args.temporal else "white_pixels",
                        "source_changed",
                        "oled_changed",
                        "sample",
                        "hold_ticks",
                    )
                )
            for n in range(1, count + 1):
                key = buttons[n - 1] if buttons is not None else 0
                if full:
                    inputs.update(bytes([key]))
                fault = host.run(1, key)
                if fault == -2:
                    raise ValueError(f"Presentation hold exceeded 65535 ticks at guest frame {n}")
                if fault:
                    raise ValueError(
                        f"CPU fault at guest frame {n}, PC {fault:04x}"
                    )
                if host.info(4) == draws:
                    continue
                draws += 1
                v = host.info(8)
                if v > 255:
                    raise ValueError(f"View ID must be in 0-255 at guest frame {n}")
                held = host.info(11)
                if args.temporal:
                    host.lcd_subframes(planes)
                    lcd = bytes(planes)
                else:
                    lcd = c.string_at(oled, 360)
                record = struct.pack("<IBH", n, v, held) + lcd
                if not full:
                    if record != ref.read(len(record)):
                        raise ValueError(f"Raster mismatch at frame {n}, view {v}, hold {held} ticks")
                    continue
                ref.write(record)
                digest.update(bytes([v]) + lcd)
                # Ignore BG/sprite tags that don't change the visible shade.
                pic = c.string_at(source, 23040).translate(SOURCE_SHADES)
                a, b = pic != last_pic, lcd != last_lcd
                stale += int(a and not b)
                views[v] = views.get(v, 0) + 1
                show = (
                    n >= args.start
                    and sample < args.limit
                    and (v != last or n - last_n >= args.every)
                )
                if show:
                    capture(page, n, v, pic, lcd)
                    last_n = n
                    sample += 1
                rows.writerow(
                    (
                        n,
                        v,
                        host.info(3),
                        f"{host.info(1):04x}",
                        sum(x.bit_count() for x in lcd),
                        int(a),
                        int(b),
                        int(show),
                        held,
                    )
                )
                last, last_pic, last_lcd = v, pic, lcd
            if not draws or host.info(0) != count or (not full and ref.read(1)):
                raise ValueError("Incomplete replay")
    if not sample:
        raise ValueError("No display update in the requested sampling interval")
    report = dict(
        profile=host.profile_key,
        renderer=host.renderer,
        draft=args.draft is not None,
        options=options,
        initial_save_sha256=hashlib.sha256(save).hexdigest() if save is not None else None,
        rom=info["sha256"],
        inputs=inputs.hexdigest(),
        frames=count,
        display_updates=draws,
        layouts=views,
        source_changed_oled_held=stale,
        samples=sample,
        raster_match=True,
        screen_sha256=digest.hexdigest(),
    )
    summary = json.dumps(report, indent=2)
    (out / "report.json").write_text(summary + "\n", encoding="utf8")
    # Keep failures for diagnosis. Successful comparisons only need the digest.
    path.unlink()
    print(summary)


def positive(s):
    n = int(s)
    if n <= 0:
        raise argparse.ArgumentTypeError("Use a positive count")
    return n


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    sub = cli.add_subparsers(dest="mode", required=True)
    for name in ("inspect", "init", "review"):
        p = sub.add_parser(name)
        p.add_argument("rom", type=Path)
        if name == "init":
            p.add_argument("folder", type=Path)
        if name == "review":
            group = p.add_mutually_exclusive_group()
            group.add_argument("--draft", type=Path)
            group.add_argument("--profile", help="Require a specific catalog key instead of auto-detection")
            group.add_argument("--yellow", dest="profile", action="store_const", const="yellow", help=argparse.SUPPRESS)
            p.add_argument("--temporal", action="store_true", help="Compare and preview all three OLED subframes")
            p.add_argument("--profile-bits", type=lambda s: int(s, 0), default=0, help="Packed settings in bits 8–31")
            p.add_argument("--save", type=Path, help="Start from a validated .sav without modifying it")
            p.add_argument("--out", type=Path, required=True)
            p.add_argument("--pad", type=Path)
            p.add_argument("--frames", type=positive)
            p.add_argument(
                "--start",
                type=positive,
                default=1,
                help="First frame eligible for the gallery",
            )
            p.add_argument("--every", type=positive, default=120)
            p.add_argument("--limit", type=positive, default=120)
    args = cli.parse_args()
    if args.mode == "review" and args.profile_bits & ~0xffffff00:
        cli.error("Profile bits must fit bits 8–31")
    data, info = cartridge(args.rom)
    if args.mode == "inspect":
        print(json.dumps(info, indent=2))
        return
    if info["draft_blockers"]:
        cli.error(" / ".join(info["draft_blockers"]))
    if args.mode == "init":
        initialize(args.folder, info)
    else:
        review(args, data, info)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, subprocess.CalledProcessError) as e:
        sys.exit(str(e))
