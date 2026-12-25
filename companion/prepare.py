"""Reproduce the exact firmware payload of the published Windows companion."""
import hashlib
from io import BytesIO
from pathlib import Path
import shutil
import struct
import sys
import urllib.request
import zipfile

BASE = Path(__file__).resolve().parent
URL = "https://github.com/olsonb97/thumbygb/releases/download/v0.1.0/ThumbyGB-Windows.zip"
ZIP_HASH = "9f8f7e01da24379c3f2c9b84ee4202b92e37f5d603007b8596b2f22f7fe5cad7"
FIRMWARE_HASH = "41ca83dcece309de085285a3207c29f45dfb7b9aa67b1cdde9b24b81bba71558"


def prepare(archive=None):
    target = BASE / "firmware.bin"
    if archive or not target.exists() or hashlib.sha256(target.read_bytes()).hexdigest() != FIRMWARE_HASH:
        if archive:
            data = Path(archive).read_bytes()
        else:
            with urllib.request.urlopen(URL, timeout=60) as response:
                data = response.read()
        if hashlib.sha256(data).hexdigest() != ZIP_HASH:
            raise SystemExit("Unexpected v0.1.0 archive. Refusing to build.")
        # Fixed .NET manifest resource offset, valid only for the pinned archive.
        # Nothing from the archive is executed or unpacked to the filesystem.
        with zipfile.ZipFile(BytesIO(data)) as release:
            exe = release.read("ThumbyGB.exe")
        firmware = exe[46028:46028 + 145848]
        if hashlib.sha256(firmware).hexdigest() != FIRMWARE_HASH:
            raise SystemExit("Firmware resource mismatch.")
        target.write_bytes(firmware)
    print("Verified firmware.bin", FIRMWARE_HASH)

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
            return
    raise SystemExit("Missing 256px PNG in the companion icon.")


if __name__ == "__main__":
    prepare(*sys.argv[1:])
