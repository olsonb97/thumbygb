package device

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// Same size, different identity and save format.
func secondGame(t *testing.T) *Image {
	t.Helper()
	rom := bytes.Repeat([]byte{0x73}, yellowFixture.Size)
	g := &Profile{
		ID: crc32.ChecksumIEEE(rom), Title: "Second", Firmware: "second",
		Size: len(rom), Digest: fmt.Sprintf("%x", sha256.Sum256(rom)),
		Valid: func(b []byte) bool { return len(b) == SaveSize && b[0] == 0x73 },
	}
	original := Profiles
	Profiles = append(original[:len(original):len(original)], g)
	t.Cleanup(func() { Profiles = original })
	path := filepath.Join(t.TempDir(), "Yellow.gb")
	if err := os.WriteFile(path, rom, 0600); err != nil {
		t.Fatal(err)
	}
	selected, err := IdentifyROM(path)
	if err != nil || selected != g {
		t.Fatal("selected wrong cartridge", err)
	}
	program := append(bytes.Repeat([]byte{0x38}, 512), romTag+g.Digest+"\x00"...)
	bundle := fstest.MapFS{"second.bin": {Data: program}}
	image, err := selected.Package(bundle, path, Settings{})
	if err != nil {
		t.Fatal(err)
	}
	return image
}

func TestSwitchGames(t *testing.T) {
	s := newBoard(t, false)
	second := secondGame(t)
	original := sampleSave()
	original[25]++
	copy(s.flash[0x1f1000:], original)
	s.commit(0x1f0000, 8)
	before := bytes.Clone(s.flash)
	err := s.client.Flash(s.find(), second, func() (string, error) { return "", nil }, ignore)
	if !errors.Is(err, ErrBackupCanceled) || s.boot || s.writes != 0 || !bytes.Equal(before, s.flash) {
		t.Fatal("canceling the outgoing save backup changed the device", err)
	}
	firstPath := filepath.Join(t.TempDir(), "first.sav")
	if err := s.client.Flash(s.find(), second, func() (string, error) { return firstPath, nil }, ignore); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustRead(t, firstPath), original) || !bytes.Equal(s.flash[:GameEnd], second.Data) ||
		!bytes.Equal(before[GameEnd:SaveOffset], s.flash[GameEnd:SaveOffset]) ||
		!bytes.Equal(s.flash[SaveOffset:], bytes.Repeat([]byte{0xff}, FlashSize-SaveOffset)) {
		t.Fatal("wrong outgoing save, image, or flash bounds")
	}
	b := s.find()
	if b.Game != second.Game || b.HasSave() || s.client.Upload(b, original, nil, ignore) == nil {
		t.Fatal("previous cartridge's save was accepted by the new profile")
	}
	incoming := bytes.Repeat([]byte{0x73}, SaveSize)
	if err := s.client.Upload(b, incoming, nil, ignore); err != nil {
		t.Fatal(err)
	}
	protected := bytes.Clone(s.flash[ROMOffset:])
	clone := *second.Game
	second.Game = &clone
	if err := s.client.Flash(s.find(), second, nil, ignore); err != nil || !bytes.Equal(protected, s.flash[ROMOffset:]) {
		t.Fatal("copied profile did not preserve the cartridge and save slots", err)
	}
	secondPath := filepath.Join(t.TempDir(), "second.sav")
	if err := s.client.Flash(s.find(), testImage(1), func() (string, error) { return secondPath, nil }, ignore); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustRead(t, secondPath), incoming) || s.find().HasSave() || s.find().Game != yellowFixture {
		t.Fatal("switching back used the wrong profile or save")
	}
	if err := s.client.Upload(s.find(), mustRead(t, firstPath), nil, ignore); err != nil {
		t.Fatal(err)
	}
	if _, saved := s.active(yellowFixture.ID); !bytes.Equal(saved, original) {
		t.Fatal("the original save did not survive the round trip")
	}
}

func TestSwitchWithoutSave(t *testing.T) {
	s := newBoard(t, false)
	copy(s.flash[SaveOffset:], bytes.Repeat([]byte{0xff}, FlashSize-SaveOffset))
	second := secondGame(t)
	if err := s.client.Flash(s.find(), second, nil, ignore); err != nil || s.find().Game != second.Game || s.find().HasSave() {
		t.Fatal("switching an empty cartridge should not require a backup", err)
	}
}

func TestSwitchFailure(t *testing.T) {
	s := newBoard(t, false)
	second := secondGame(t)
	path := filepath.Join(t.TempDir(), "previous.sav")
	pick := func() (string, error) { return path, nil }
	second.Data[MetaOffset+8] ^= 1
	if err := s.client.Flash(s.find(), second, pick, ignore); err == nil || s.boot || s.writes != 0 {
		t.Fatal("mismatched game metadata reached the bootloader")
	}
	second.Data[MetaOffset+8] ^= 1
	s.fault = "firmware"
	if err := s.client.Flash(s.find(), second, pick, ignore); err == nil || s.writes != 1 ||
		!bytes.Equal(mustRead(t, path), sampleSave()) {
		t.Fatal("a bad switch went undetected or lost the backup", err)
	}
}

func TestProfileStatus(t *testing.T) {
	s := newBoard(t, false)
	second := secondGame(t)
	previous := s.find()
	// A different firmware can reconnect on the same port between polls.
	s.fault = "legacy"
	copy(s.flash, second.Data)
	got, err := s.client.Find(&previous)
	if err != nil || got == nil || got.Game != second.Game {
		t.Fatal("legacy status reused the previous firmware's game", err)
	}
	for _, capability := range []string{"dump=2", "guard=bad"} {
		p := &transcript{}
		fmt.Fprintf(&p.in, "THGB1 %s seq=0 dirty=0 stopped=0 game=%08x %s\n", s.id, second.Game.ID, capability)
		if _, err := connect(p).identify(s.ep); err == nil {
			t.Fatal("accepted malformed status", capability)
		}
	}
}
