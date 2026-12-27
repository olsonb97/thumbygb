package device

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

var yellowFixture = ProfileByID(0x7d527d62)

func TestCatalog(t *testing.T) {
	if catalogErr != nil || yellowFixture == nil {
		t.Fatal("invalid embedded catalog", catalogErr)
	}
	base, err := catalog.ReadFile("catalog/yellow.json")
	if err != nil {
		t.Fatal(err)
	}
	trial := func(changes map[string]any) ([]*Profile, error) {
		var data map[string]any
		if err := json.Unmarshal(base, &data); err != nil {
			t.Fatal(err)
		}
		data["crc32"], data["sha256"], data["save_name"] = "12345678", strings.Repeat("a", 64), "Other.sav"
		delete(data, "restore_digests")
		delete(data, "settings")
		for k, v := range changes {
			data[k] = v
		}
		other, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		return loadCatalog(fstest.MapFS{"catalog/other.json": {Data: other}, "catalog/yellow.json": {Data: base}})
	}
	games, err := trial(nil)
	if err != nil || len(games) != 2 || games[0].Firmware != "other" || len(games[0].Sliders) != 0 ||
		!games[1].SameGame(yellowFixture) || !games[0].Valid(sampleSave()) {
		t.Fatal("profiles cannot share a renderer with independent settings", err)
	}
	for key, value := range map[string]any{
		"sha256": yellowFixture.Digest, "crc32": "7d527d62", "save_name": strings.ToUpper(yellowFixture.SaveName),
		"rom_bytes": 99999, "settings": "bogus", "save_format": "bogus", "renderer": "../yellow",
		"restore_digests": yellowFixture.RestoreDigests, "typo": true,
	} {
		if _, err := trial(map[string]any{key: value}); err == nil {
			t.Errorf("accepted invalid %s", key)
		}
	}
}

func TestBundleRejectsWrongCartridge(t *testing.T) {
	fake := func(id string) *fstest.MapFile {
		return &fstest.MapFile{Data: append(make([]byte, 512), []byte("THGB-ROM:"+id+"\x00")...)}
	}
	files := fstest.MapFS{readbackBinary: {Data: append(make([]byte, 512), "THGB-BACKUP1\x00"...)}}
	for _, game := range Profiles {
		files[game.Firmware+".bin"] = fake(game.Digest)
	}
	if err := CheckFirmwareBundle(files); err != nil {
		t.Fatal(err)
	}
	reader := files[readbackBinary]
	files[readbackBinary] = files["yellow.bin"]
	if err := CheckFirmwareBundle(files); err == nil {
		t.Fatal("accepted game firmware as a RAM reader")
	}
	files[readbackBinary] = reader
	for _, other := range []*fstest.MapFile{reader, fake(strings.Repeat("0", 64))} {
		files["yellow.bin"] = &fstest.MapFile{Data: append(other.Data, fake(yellowFixture.Digest).Data...)}
		if err := CheckFirmwareBundle(files); err == nil {
			t.Fatal("accepted two programs in one firmware file")
		}
	}
	files["yellow.bin"] = fake(strings.Repeat("0", 64))
	if err := CheckFirmwareBundle(files); err == nil {
		t.Fatal("accepted firmware for the wrong cartridge")
	}
}

func TestPackedOptionsBelongToCartridge(t *testing.T) {
	im := secondGame(t)
	bundle := fstest.MapFS{"second.bin": {Data: bytes.TrimRight(im.Data[:MetaOffset], "\xff")}}
	for _, opts := range []uint32{0, 3, 5, 0x301, 0xffffffff} {
		im.Options = opts
		meta := im.Data[MetaOffset:]
		binary.LittleEndian.PutUint32(meta[16:], opts)
		binary.LittleEndian.PutUint32(meta[20:], crc32.ChecksumIEEE(meta[:20]))
		if im.validMetadata() {
			t.Errorf("accepted unsupported settings %#x for flash", opts)
		}
		if _, err := matchThumbyGB(im.Data, bundle); err == nil {
			t.Errorf("accepted unsupported settings %#x for restore", opts)
		}
	}
	if !yellowFixture.validOptions(0xa0d) || yellowFixture.validOptions(0xb01) {
		t.Fatal("bad overworld zoom boundary")
	}
}

func TestHistoricalFirmwareIdentity(t *testing.T) {
	im := secondGame(t)
	program := im.Data[:MetaOffset]
	bundle := fstest.MapFS{"second.bin": {Data: bytes.Clone(bytes.TrimRight(program, "\xff"))}}
	for _, tag := range []string{"", im.Game.Digest, yellowFixture.Digest} {
		clear(program)
		if tag != "" {
			copy(program, romTag+tag+"\x00")
		}
		// A misplaced historical digest cannot override a cartridge tag.
		im.Game.RestoreDigests = []string{fmt.Sprintf("%x", sha256.Sum256(program))}
		_, err := matchThumbyGB(im.Data, bundle)
		if (err == nil) != (tag == "" || tag == im.Game.Digest) {
			t.Fatalf("wrong historical firmware decision for tag %q: %v", tag, err)
		}
	}
}

func TestProfilePackage(t *testing.T) {
	rom := []byte{1, 2, 3}
	path := filepath.Join(t.TempDir(), "test.gb")
	if err := os.WriteFile(path, rom, 0600); err != nil {
		t.Fatal(err)
	}
	yellow := *yellowFixture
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
