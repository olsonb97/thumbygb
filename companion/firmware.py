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


def profile_names():
    names = sorted(config.parent.name for config in (ROOT / "profiles").glob("*/firmware.cmake"))
    if not names or any(not re.fullmatch(r"[a-z][a-z0-9_-]*", name) for name in names):
        raise SystemExit("Invalid firmware profile directory")
    return names


def read_firmware(folder, expected_sha256=None):
    manifest = (folder / MANIFEST).read_bytes()
    if expected_sha256 and hashlib.sha256(manifest).hexdigest() != expected_sha256.lower():
        raise SystemExit("Firmware manifest checksum mismatch")
    hashes = json.loads(manifest)
    names = [name + ".bin" for name in profile_names()] + [READBACK_READER]
    if set(hashes) != set(names) or {file.name for file in folder.iterdir()} != set(names) | {MANIFEST}:
        raise SystemExit("Firmware bundle does not match the configured profiles")
    binaries = {}
    for name in names:
        data = (folder / name).read_bytes()
        limit = 0x40000 if name == READBACK_READER else 0x6ffff
        if not 256 < len(data) <= limit or hashlib.sha256(data).hexdigest() != hashes[name]:
            raise SystemExit(f"Invalid firmware size or checksum for {name}")
        binaries[name] = data
    return binaries


def build_firmware(folder=FIRMWARE_DIR):
    if not os.environ.get("PICO_SDK_PATH"):
        raise SystemExit("Set PICO_SDK_PATH to the Pico SDK checkout before building.")
    folder.mkdir(parents=True, exist_ok=True)
    hashes = {}
    files = {}
    for profile in profile_names():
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
    for name, source in files.items():
        data = source.read_bytes()
        (folder / name).write_bytes(data)
        hashes[name] = hashlib.sha256(data).hexdigest()
    (folder / MANIFEST).write_text(json.dumps(hashes, indent=2) + "\n", encoding="utf-8")
    return read_firmware(folder)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=FIRMWARE_DIR)
    build_firmware(parser.parse_args().output)
