package device

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestProfilePackage(t *testing.T) {
	rom := []byte{1, 2, 3}
	path := filepath.Join(t.TempDir(), "test.gb")
	if err := os.WriteFile(path, rom, 0600); err != nil {
		t.Fatal(err)
	}
	yellow := *Profiles[0]
	yellow.Size, yellow.Digest = len(rom), fmt.Sprintf("%x", sha256.Sum256(rom))
	other := Profile{ID: 42, Title: "Test game", Firmware: "other", Size: len(rom), Digest: yellow.Digest}
	payloads := fstest.MapFS{
		"yellow.bin": {Data: bytes.Repeat([]byte{1}, 512)},
		"other.bin":  {Data: bytes.Repeat([]byte{2}, 768)},
	}
	gray := FirmwareSettings{TemporalGray: true}
	for _, tc := range []struct {
		game     *Profile
		settings Settings
		want     uint32
	}{
		{&yellow, Settings{}, 1},
		{&yellow, Settings{Firmware: gray, Profile: map[string]int{"overworldZoom": 70}}, 0x309},
		{&other, Settings{Firmware: gray}, 9},
	} {
		img, err := tc.game.Package(payloads, path, tc.settings)
		if err != nil {
			t.Fatal(err)
		}
		firmware := payloads[tc.game.Firmware+".bin"].Data
		if !bytes.Equal(img.Data[:len(firmware)], firmware) || img.Options != tc.want ||
			!bytes.Equal(img.Data[ROMOffset:ROMOffset+len(rom)], rom) || img.Game != tc.game {
			t.Fatalf("wrong payload for %s", tc.game.Title)
		}
	}
	for _, value := range []int{-10, 15, 110} {
		if _, err := yellow.Package(payloads, path, Settings{Profile: map[string]int{"overworldZoom": value}}); err == nil {
			t.Fatalf("accepted invalid zoom %d", value)
		}
	}
	if _, err := other.Package(payloads, path, Settings{Profile: map[string]int{"overworldZoom": 70}}); err == nil {
		t.Fatal("accepted a setting from a different profile")
	}
	if _, err := other.Package(payloads, path, Settings{Firmware: FirmwareSettings{Sound: true}}); err == nil {
		t.Fatal("accepted sound for an unsupported profile")
	}
	if _, err := other.Package(fstest.MapFS{"yellow.bin": payloads["yellow.bin"]}, path, Settings{}); err == nil {
		t.Fatal("substituted firmware from a different profile")
	}
	yellow.encode = func(map[string]int) uint32 { return firmwareGray }
	if _, err := yellow.Package(payloads, path, Settings{}); err == nil {
		t.Fatal("profile altered a shared firmware option")
	}
}
