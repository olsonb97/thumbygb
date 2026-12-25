"""Prepare the local firmware and icons for the desktop companion."""
import hashlib
from pathlib import Path
import shutil
import struct
import sys

BASE = Path(__file__).resolve().parent
FIRMWARE_PATH = BASE.parent / "build" / "firmware" / "ThumbyGB.bin"


def prepare(firmware_path=FIRMWARE_PATH, expected_sha256=None):
    firmware = Path(firmware_path).read_bytes()
    if not 256 < len(firmware) < 0x70000:
        raise SystemExit("The RP2040 firmware must fit before the cartridge metadata.")
    digest = hashlib.sha256(firmware).hexdigest()
    if expected_sha256 is not None and digest != expected_sha256.lower():
        raise SystemExit("The supplied firmware does not match its expected SHA-256.")
    (BASE / "firmware.bin").write_bytes(firmware)
    print("Prepared firmware.bin", digest)

    # Reuse the original Windows icon, including its embedded 256px PNG.
    icon = BASE.parent / "client" / "ThumbyGB.ico"
    build = BASE / "build"
    (build / "windows").mkdir(parents=True, exist_ok=True)
    shutil.copyfile(icon, build / "windows" / "icon.ico")
    ico = icon.read_bytes()
    for index in range(struct.unpack_from("<H", ico, 4)[0]):
        width, height, size, start = struct.unpack_from("<BB6xII", ico, 6 + 16 * index)
        if width == height == 0 and ico[start:start+4] == b"\x89PNG":
            (build / "appicon.png").write_bytes(ico[start:start+size])
            return firmware
    raise SystemExit("Missing 256px PNG in the companion icon.")


if __name__ == "__main__":
    prepare(*sys.argv[1:])
