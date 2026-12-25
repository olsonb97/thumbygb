// Package device implements the desktop side of the ThumbyGB wire and flash formats.
package device

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
)

const (
	MetaOffset = 0x70000
	ROMOffset  = 0x80000
	GameEnd    = 0x180000
	SaveOffset = 0x1e0000
	FlashSize  = 0x200000
	SaveSize   = 32768
	MaxZoom    = 10
)

type Profile struct {
	ID                                uint32
	Title, Language, SaveName, Digest string
	Size                              int
	Sound                             bool
	Valid                             func([]byte) bool
}

var Profiles = []*Profile{{
	ID: 0x7d527d62, Title: "Pokémon Yellow", Language: "English", SaveName: "Pokemon Yellow.sav",
	Size: 0x100000, Sound: true,
	Digest: "8cbaa499397e4f1a679c992ea9382a2dd7942ab398b48c19829c2d9529de47bf",
	Valid:  validYellow,
}}

func profile(id uint32) *Profile {
	for _, game := range Profiles {
		if game.ID == id {
			return game
		}
	}
	return nil
}

func validYellow(data []byte) bool {
	if len(data) != SaveSize || data[0x2f2c] > 6 || !bytes.Contains(data[0x2598:0x2598+11], []byte{80}) {
		return false
	}
	var sum byte
	for _, b := range data[0x2598:0x3524] {
		sum += b
	}
	return sum == 255
}

func readSized(path string, size int) ([]byte, error) {
	// Opening a named pipe to inspect it can block forever on Unix.
	before, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() != int64(size) {
		return nil, fmt.Errorf("expected a regular file of %d bytes", size)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != int64(size) || !os.SameFile(before, info) {
		return nil, errors.New("file changed before it could be read")
	}
	p, err := io.ReadAll(io.LimitReader(f, int64(size+1)))
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if len(p) != size || info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) {
		return nil, errors.New("file changed while reading")
	}
	return p, nil
}

func (g *Profile) ReadROM(path string) ([]byte, error) {
	rom, err := readSized(path, g.Size)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(rom)) != g.Digest {
		return nil, fmt.Errorf("choose an unmodified %s (%s) .gb or .gbc file", g.Title, g.Language)
	}
	return rom, nil
}

func (g *Profile) ReadSave(path string) ([]byte, error) {
	save, err := readSized(path, SaveSize)
	if err != nil {
		return nil, err
	}
	if !g.Valid(save) {
		return nil, fmt.Errorf("invalid save for %s", g.Title)
	}
	return save, nil
}

type Image struct {
	Game    *Profile
	Data    []byte
	Options uint32
}

func (g *Profile) Package(firmware []byte, path string, zoom int, sound bool) (*Image, error) {
	rom, err := g.ReadROM(path)
	if err != nil {
		return nil, err
	}
	if len(firmware) == 0 || len(firmware) >= MetaOffset || len(rom) > GameEnd-ROMOffset || zoom < 0 || zoom > MaxZoom || sound && !g.Sound {
		return nil, errors.New("invalid firmware or cartridge settings")
	}
	options := uint32(1 | (MaxZoom-zoom)<<8)
	if sound {
		options |= 4
	}
	image := bytes.Repeat([]byte{255}, GameEnd)
	copy(image, firmware)
	meta := image[MetaOffset:]
	copy(meta, "THGB1001")
	put := binary.LittleEndian.PutUint32
	put(meta[8:], g.ID)
	put(meta[12:], uint32(len(rom)))
	put(meta[16:], options)
	put(meta[20:], crc32.ChecksumIEEE(meta[:20]))
	copy(image[ROMOffset:], rom)
	return &Image{g, image, options}, nil
}

func slots(g *Profile, save []byte) ([]byte, error) {
	data := bytes.Repeat([]byte{255}, FlashSize-SaveOffset)
	if save == nil {
		return data, nil
	}
	if g == nil || !g.Valid(save) {
		return nil, errors.New("invalid save. Upload cancelled")
	}
	put := binary.LittleEndian.PutUint32
	put(data, 0x31564754)
	put(data[4:], g.ID)
	put(data[8:], 1)
	put(data[12:], crc32.ChecksumIEEE(save))
	put(data[16:], crc32.ChecksumIEEE(data[:16]))
	copy(data[4096:], save)
	return data, nil
}

// The save slots are a separate, non-contiguous region. Never pad the gap.
func uf2(image, saves []byte) ([]byte, error) {
	if len(image)%4096 != 0 || len(image) > FlashSize || saves != nil && (len(saves) != FlashSize-SaveOffset || len(image) > SaveOffset) || len(image)+len(saves) == 0 {
		return nil, errors.New("invalid flash bounds")
	}
	n := (len(image) + len(saves)) / 256
	out := make([]byte, n*512)
	put := binary.LittleEndian.PutUint32
	block := 0
	for _, region := range []struct {
		base    uint32
		payload []byte
	}{{0, image}, {SaveOffset, saves}} {
		for offset := 0; offset < len(region.payload); offset += 256 {
			b := out[block*512:]
			put(b, 0x0a324655)
			put(b[4:], 0x9e5d5157)
			put(b[8:], 0x2000)
			put(b[12:], 0x10000000+region.base+uint32(offset))
			put(b[16:], 256)
			put(b[20:], uint32(block))
			put(b[24:], uint32(n))
			put(b[28:], 0xe48bff56)
			copy(b[32:288], region.payload[offset:offset+256])
			put(b[508:], 0x0ab16f30)
			block++
		}
	}
	return out, nil
}

func (im *Image) plan(installed *Profile, current []byte) (payload, expectedSave []byte, err error) {
	if len(im.Data) != GameEnd || im.Game == nil {
		return nil, nil, errors.New("invalid game image")
	}
	if current != nil && (installed == nil || !installed.Valid(current)) {
		return nil, nil, errors.New("device save failed validation")
	}
	if installed == im.Game {
		// Same-game updates leave the cartridge and BOTH save slots untouched.
		payload, err = uf2(im.Data[:ROMOffset], nil)
		return payload, current, err
	}
	empty, _ := slots(im.Game, nil)
	payload, err = uf2(im.Data, empty)
	return payload, nil, err
}
