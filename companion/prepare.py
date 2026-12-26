"""Prepare the local firmware and icons for the desktop companion."""
import shutil
import struct

from firmware import BASE, FIRMWARE_DIR, MANIFEST, prepare_output, read_firmware


def prepare(firmware_dir=FIRMWARE_DIR, expected_sha256=None):
    binaries = read_firmware(firmware_dir, expected_sha256)
    destination = BASE / "firmware"
    manifest = prepare_output(destination, binaries)
    for name, data in binaries.items():
        (destination / name).write_bytes(data)
    manifest.parent.mkdir(parents=True, exist_ok=True)
    manifest.write_bytes((firmware_dir / MANIFEST).read_bytes())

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
            return binaries
    raise SystemExit("Missing 256px PNG in the companion icon.")


if __name__ == "__main__":
    prepare()
