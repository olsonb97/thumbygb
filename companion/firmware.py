"""Build and validate the firmware bundle shared by all desktop packages."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

BASE = Path(__file__).resolve().parent
ROOT = BASE.parent
FIRMWARE_DIR = ROOT / "build" / "firmware-images"
MANIFEST = "sha256.json"
READBACK_READER = "_readback.bin"


def catalog_fields(pairs):
    # Go accepts case variants of a key, while CMake looks it up exactly.
    fields = {}
    for key, value in pairs:
        if key != key.lower() or key in fields:
            raise ValueError(f"Duplicate or non-lowercase profile field: {key}")
        fields[key] = value
    return fields


def profiles():
    result = {}
    keys = set()
    for path in sorted((BASE / "internal/device/catalog").glob("*.json")):
        game = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=catalog_fields)
        size = game.get("rom_bytes")
        if (not all(re.fullmatch(r"[a-z][a-z0-9_-]*", name)
                    for name in (path.stem, game.get("renderer", "")))
                or not re.fullmatch(r"[0-9a-f]{64}", game.get("sha256", ""))
                or not re.fullmatch(r"[0-9a-f]{8}", game.get("crc32", ""))
                or game["crc32"] == "00000000"
                or not isinstance(size, int) or not 32768 <= size <= 1048576 or size & (size - 1)):
            raise ValueError(f"Invalid profile identity in {path.name}")
        renderer = ROOT / "profiles" / game["renderer"]
        if not (renderer / "profile_hooks.h").is_file() or not any(renderer.glob("*.c")):
            raise ValueError(f"Missing renderer for {path.stem}")
        for key in ("crc32", "sha256", "save_name"):
            value = (key, game[key].casefold())
            if value in keys:
                raise ValueError(f"Duplicate {key} in {path.name}")
            keys.add(value)
        result[path.stem] = game
    if not result:
        raise ValueError("No game profiles found")
    return result


def catalog_digest(games):
    canonical = json.dumps(games, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(canonical.encode("ascii")).hexdigest()


def source_digest(games):
    # A renderer or core fix can leave the cartridge catalog unchanged.
    folders = {"core", "device", "vendor"} | {"profiles/" + g["renderer"] for g in games.values()}
    files = [ROOT / "CMakeLists.txt"]
    for folder in sorted(folders):
        files.extend(sorted((p for p in (ROOT / folder).rglob("*")
                             if p.suffix.lower() in {".c", ".h", ".inc", ".s"} and p.is_file()),
                            key=lambda p: p.as_posix()))
    digest = hashlib.sha256()
    for path in files:
        digest.update(path.relative_to(ROOT).as_posix().encode("utf-8") + b"\0")
        digest.update(hashlib.sha256(path.read_bytes().replace(b"\r\n", b"\n")).digest())
    return digest.hexdigest()


def read_firmware(folder, expected_sha256=None):
    manifest = (folder / MANIFEST).read_bytes()
    if expected_sha256 and hashlib.sha256(manifest).hexdigest() != expected_sha256.lower():
        raise SystemExit("Firmware manifest checksum mismatch")
    hashes = json.loads(manifest)
    games = profiles()
    if not isinstance(hashes, dict) or hashes.pop("catalog", None) != catalog_digest(games):
        raise SystemExit("Firmware catalog changed. Rebuild the firmware bundle.")
    if hashes.pop("source", None) != source_digest(games):
        raise SystemExit("Firmware source changed. Rebuild the firmware bundle.")
    names = [name + ".bin" for name in games] + [READBACK_READER]
    if set(hashes) != set(names) or {file.name for file in folder.iterdir()} != set(names) | {MANIFEST}:
        raise SystemExit("Firmware bundle does not match the configured profiles")
    binaries = {}
    for name in names:
        data = (folder / name).read_bytes()
        limit = 0x40000 if name == READBACK_READER else 0x6ffff
        if not 256 < len(data) <= limit or hashlib.sha256(data).hexdigest() != hashes[name]:
            raise SystemExit(f"Invalid firmware size or checksum for {name}")
        if name == READBACK_READER:
            if b"THGB-BACKUP1\0" not in data or b"THGB-ROM:" in data:
                raise SystemExit("Invalid RAM backup reader")
        else:
            tag = b"THGB-ROM:" + games[Path(name).stem]["sha256"].encode("ascii") + b"\0"
            if data.count(b"THGB-ROM:") != 1 or tag not in data or b"THGB-BACKUP1\0" in data:
                raise SystemExit(f"Wrong cartridge firmware in {name}")
        binaries[name] = data
    return binaries


def prepare_output(folder, names):
    folder = Path(os.path.abspath(folder))
    if folder.resolve() != folder:
        raise SystemExit(f"Choose a firmware output directory without links: {folder}")
    folder.mkdir(parents=True, exist_ok=True)
    manifest = BASE / "build/embedded-sha256.json" if folder == BASE / "firmware" else folder / MANIFEST
    if manifest.resolve() != manifest or manifest.exists() and (
            not manifest.is_file() or manifest.stat().st_nlink != 1 or manifest.stat().st_size > 1048576):
        raise SystemExit(f"Unexpected firmware manifest link: {manifest}")
    managed = folder in (FIRMWARE_DIR, BASE / "firmware")
    check = []
    for path in folder.iterdir():
        if path.is_symlink() or not path.is_file() or path.stat().st_nlink != 1:
            raise SystemExit(f"Unexpected firmware output entry: {path}")
        if path != manifest and (not managed or path.name not in names):
            check.append(path)
    if not check and (managed or not manifest.exists()):
        return manifest
    # Check obsolete builds before removing them. In a custom output folder
    # check even same-named files and never delete anything.
    previous = json.loads(manifest.read_bytes()) if manifest.is_file() else {}
    if not isinstance(previous, dict) or not previous.get("catalog"):
        raise SystemExit(f"Choose an empty directory or a previous firmware bundle: {folder}")
    for path in check:
        if ((not managed and path.name not in names)
                or (managed and not re.fullmatch(r"[a-z][a-z0-9_-]*\.bin", path.name))
                or not 256 < path.stat().st_size < 0x70000
                or previous.get(path.name) != hashlib.sha256(path.read_bytes()).hexdigest()):
            raise SystemExit(f"Unexpected firmware file. Move it before rebuilding: {path}")
    if managed:
        for path in check:
            path.unlink()
    return manifest


def build_firmware(folder=FIRMWARE_DIR):
    if folder.resolve() == BASE / "firmware":
        raise SystemExit("Use prepare.py to install a bundle into the companion.")
    if not os.environ.get("PICO_SDK_PATH"):
        raise SystemExit("Set PICO_SDK_PATH to the Pico SDK checkout before building.")
    games = profiles()
    hashes = {"catalog": catalog_digest(games), "source": source_digest(games)}
    files = {}
    for profile in games:
        build_dir = ROOT / "build" / "firmware" / profile
        subprocess.run([
            "cmake", "-S", ROOT, "-B", build_dir, "-G", "Ninja",
            "-DCMAKE_BUILD_TYPE=Release", f"-DTHUMBY_PROFILE={profile}",
        ], check=True)
        targets = ["ThumbyGB"]
        if READBACK_READER not in files:
            targets.append("ThumbyGBReadback")
            files[READBACK_READER] = build_dir / "ThumbyGBReadback.bin"
        subprocess.run(["cmake", "--build", build_dir, "--parallel", "--target", *targets], check=True)
        files[profile + ".bin"] = build_dir / "ThumbyGB.bin"
    manifest = prepare_output(folder, files)
    for name, source in files.items():
        data = source.read_bytes()
        (folder / name).write_bytes(data)
        hashes[name] = hashlib.sha256(data).hexdigest()
    manifest.write_text(json.dumps(hashes, indent=2) + "\n", encoding="utf-8", newline="\n")
    return read_firmware(folder)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=FIRMWARE_DIR)
    build_firmware(parser.parse_args().output)
