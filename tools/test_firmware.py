"""Check bundle reuse and cleanup without building a ROM or using the Pico SDK."""
import hashlib
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "companion"))
import firmware as fw


class FirmwareBundle(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name).resolve()
        self.out = root / "images"
        self.out.mkdir()
        config = patch.multiple(fw, ROOT=root, BASE=root / "companion", FIRMWARE_DIR=self.out)
        config.start()
        self.addCleanup(config.stop)
        self.renderer = root / "profiles/shared"
        self.renderer.mkdir(parents=True)
        (root / "CMakeLists.txt").write_bytes(b"source\n")
        (self.renderer / "profile_hooks.h").write_bytes(b"hooks\n")
        (self.renderer / "layout.c").write_bytes(b"layout\n")
        catalog = fw.BASE / "internal/device/catalog"
        catalog.mkdir(parents=True)
        self.binaries = {fw.READBACK_READER: bytes(300) + b"THGB-BACKUP1\0"}
        for key in ("first", "second"):
            digest = hashlib.sha256(key.encode()).hexdigest()
            game = dict(renderer="shared", rom_bytes=32768, crc32=digest[:8],
                        sha256=digest, save_name=key + ".sav")
            (catalog / (key + ".json")).write_text(json.dumps(game), encoding="utf8")
            self.binaries[key + ".bin"] = bytes(300) + b"THGB-ROM:" + digest.encode() + b"\0"
        for name, data in self.binaries.items():
            (self.out / name).write_bytes(data)
        games = fw.profiles()
        self.hashes = {"catalog": fw.catalog_digest(games), "source": fw.source_digest(games)}
        self.write_manifest()

    def write_manifest(self):
        for name in self.binaries:
            self.hashes[name] = hashlib.sha256((self.out / name).read_bytes()).hexdigest()
        (self.out / fw.MANIFEST).write_text(json.dumps(self.hashes), encoding="utf8")

    def test_renderer_changes_invalidate_both_profiles(self):
        source = self.renderer / "layout.c"
        source.write_bytes(b"layout\r\n")
        self.assertEqual(fw.read_firmware(self.out), self.binaries)
        source.write_bytes(b"new layout\n")
        with self.assertRaisesRegex(SystemExit, "source changed"):
            fw.read_firmware(self.out)

    def test_shared_renderer_still_requires_the_right_rom(self):
        (self.out / "first.bin").write_bytes(self.binaries["second.bin"])
        self.write_manifest()
        with self.assertRaisesRegex(SystemExit, "Wrong cartridge"):
            fw.read_firmware(self.out)

    def test_bundle_rejects_combined_programs(self):
        for other in ("second.bin", fw.READBACK_READER):
            (self.out / "first.bin").write_bytes(self.binaries[other] + self.binaries["first.bin"])
            self.write_manifest()
            with self.assertRaisesRegex(SystemExit, "Wrong cartridge"):
                fw.read_firmware(self.out)

    def test_custom_output_preserves_edited_files(self):
        path = self.out / "first.bin"
        edited = b"edited" + path.read_bytes()
        path.write_bytes(edited)
        with patch.object(fw, "FIRMWARE_DIR", self.out.parent / "managed"):
            with self.assertRaisesRegex(SystemExit, "Unexpected firmware file"):
                fw.prepare_output(self.out, self.binaries)
        self.assertEqual(path.read_bytes(), edited)

    def test_cleanup_preserves_unmanaged_files(self):
        remaining = ["first.bin", fw.READBACK_READER]
        unknown = self.out / "private.bin"
        unknown.write_bytes(b"keep")
        with self.assertRaises(SystemExit):
            fw.prepare_output(self.out, remaining)
        self.assertEqual(unknown.read_bytes(), b"keep")
        old = self.out / "second.bin"
        self.assertTrue(old.exists())
        unknown.unlink()
        fw.prepare_output(self.out, remaining)
        self.assertFalse(old.exists())
        with self.assertRaises(SystemExit):
            fw.build_firmware(fw.BASE / "firmware")


if __name__ == "__main__":
    unittest.main()
