"""Run with python tools/test_profile_lab.py and native GCC, without a game."""

import csv
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

LAB = Path(__file__).resolve().with_name("profile_lab.py")


class ProfileLab(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="profile lab ")
        self.addCleanup(temp.cleanup)
        self.base = Path(temp.name)
        self.rom = self.base / "blank.gb"
        self.draft = self.base / "demo"
        rom = bytearray(32768)
        # Set the background palette to black and loop. Omitted rows stay zero.
        rom[0x100:0x106] = bytes.fromhex("3e ff e0 47 18 fe")
        rom[0x14D] = 0xE7
        self.rom.write_bytes(rom)
        self.cli("init", self.draft)

    def cli(self, mode, *args, error=None):
        result = subprocess.run(
            [sys.executable, "-B", LAB, mode, self.rom, *args],
            capture_output=True, text=True, timeout=60,
        )
        if error is None:
            self.assertEqual(result.returncode, 0, result.stderr)
        else:
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(error, result.stderr)

    def test_fresh_renderer_and_temporal_output(self):
        (self.draft / "adapter.c").write_text("""#include "pixels.h"
void draw(void) {
    static unsigned counter;
    g.view = ++counter;
    g.frame[10][0] ^= (counter & 1) << 4; // Only the sprite tag changes.
    shade_px(0, 0, false, 2);
}
""", encoding="utf8")
        out = self.base / "gallery"
        pad = self.base / "input.pad"
        pad.write_bytes(bytes(8))
        self.cli("review", "--out", out, "--draft", self.draft, "--temporal", "--pad", pad)
        report = json.loads((out / "report.json").read_text())
        self.assertEqual(report["layouts"], {str(i): 1 for i in range(1, 5)})
        self.assertTrue(report["raster_match"])
        with (out / "frames.csv").open(newline="") as trace:
            rows = list(csv.DictReader(trace))
        self.assertEqual([row["source_changed"] for row in rows], ["1", "0", "0", "0"])
        self.assertEqual({row["lit_subpixels"] for row in rows}, {"2"})

    def test_timing_difference_even_outside_gallery(self):
        hooks = self.draft / "profile_hooks.h"
        hooks.write_text(hooks.read_text().replace("return true;", "return y != 10;"))
        (self.draft / "adapter.c").write_text("""#include "pixels.h"
void draw(void) {
    if ((g.frame[10][0] & 3) && g.layout_frame != g.frames)
        g.hold_ticks = 2;
    g.layout_frame = g.frames;
}
""", encoding="utf8")
        out = self.base / "mismatch"
        self.cli("review", "--out", out, "--draft", self.draft, "--frames", "8",
                 "--start", "4", error="Raster mismatch at frame 2")
        self.assertFalse((out / "report.json").exists())

    def test_wrong_cartridge_metadata(self):
        entry = self.draft / "profile.json"
        game = json.loads(entry.read_text())
        game["sha256"] = "0" * 64
        entry.write_text(json.dumps(game))
        self.cli("review", "--out", self.base / "wrong", "--draft", self.draft,
                 error="profile.json does not match")
        self.assertFalse((self.base / "wrong").exists())


if __name__ == "__main__":
    unittest.main()
