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
	"io/fs"
	"os"
)

const (
	MetaOffset = 0x70000
	ROMOffset  = 0x80000
	GameEnd    = 0x180000
	SaveOffset = 0x1e0000
	FlashSize  = 0x200000
	SaveSize   = 32768
)

// SameGame identifies a cartridge revision even if its profile was copied.
func (g *Profile) SameGame(other *Profile) bool {
	return g != nil && other != nil && g.ID == other.ID && g.Digest == other.Digest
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

func IdentifyROM(path string) (*Profile, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	size := info.Size()
	var digest string
	var cartridgeID uint32
	for _, game := range Profiles {
		if !info.Mode().IsRegular() || size != int64(game.Size) {
			continue
		}
		if digest == "" {
			rom, err := readSized(path, game.Size)
			if err != nil {
				return nil, err
			}
			digest = fmt.Sprintf("%x", sha256.Sum256(rom))
			cartridgeID = crc32.ChecksumIEEE(rom)
		}
		if game.Digest == digest {
			if game.ID != cartridgeID {
				return nil, fmt.Errorf("the %s profile has an incorrect cartridge ID", game.Title)
			}
			return game, nil
		}
	}
	return nil, errors.New("this ROM does not match a supported version. See Supported games for the expected SHA-256")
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

func (im *Image) validMetadata() bool {
	if im == nil || len(im.Data) != GameEnd || im.Game == nil {
		return false
	}
	game := ProfileByID(im.Game.ID)
	if !game.SameGame(im.Game) || game.Size != im.Game.Size || !game.validOptions(im.Options) ||
		!game.matchesTag(im.Data[:MetaOffset]) {
		return false
	}
	meta := im.Data[MetaOffset : MetaOffset+24]
	read := binary.LittleEndian.Uint32
	return string(meta[:8]) == "THGB1001" && read(meta[8:]) == im.Game.ID &&
		int(read(meta[12:])) == im.Game.Size && read(meta[16:]) == im.Options &&
		read(meta[20:]) == crc32.ChecksumIEEE(meta[:20])
}

func (g *Profile) Package(bundle fs.FS, path string, settings Settings) (*Image, error) {
	options, _, err := g.settings(settings)
	if err != nil {
		return nil, err
	}
	firmware, err := g.readFirmware(bundle)
	if err != nil {
		return nil, err
	}
	rom, err := g.ReadROM(path)
	if err != nil {
		return nil, err
	}
	if len(rom) > GameEnd-ROMOffset {
		return nil, errors.New("cartridge exceeds flash space")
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
	if g == nil || len(save) != SaveSize || !g.Valid(save) {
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
	return encodeUF2(uf2Region{0x10000000, image}, uf2Region{0x10000000 + SaveOffset, saves}), nil
}

type uf2Region struct {
	base    uint32
	payload []byte
}

func encodeUF2(regions ...uf2Region) []byte {
	n := 0
	for _, region := range regions {
		n += len(region.payload) / 256
	}
	out := make([]byte, n*512)
	put := binary.LittleEndian.PutUint32
	block := 0
	for _, region := range regions {
		for offset := 0; offset < len(region.payload); offset += 256 {
			b := out[block*512:]
			put(b, 0x0a324655)
			put(b[4:], 0x9e5d5157)
			put(b[8:], 0x2000)
			put(b[12:], region.base+uint32(offset))
			put(b[16:], 256)
			put(b[20:], uint32(block))
			put(b[24:], uint32(n))
			put(b[28:], 0xe48bff56)
			copy(b[32:288], region.payload[offset:offset+256])
			put(b[508:], 0x0ab16f30)
			block++
		}
	}
	return out
}

func (im *Image) plan(installed *Profile, current []byte) (payload, expectedSave []byte, err error) {
	if len(im.Data) != GameEnd || im.Game == nil {
		return nil, nil, errors.New("invalid game image")
	}
	if current != nil && (installed == nil || !installed.Valid(current)) {
		return nil, nil, errors.New("device save failed validation")
	}
	if installed.SameGame(im.Game) {
		// Same-game updates leave the cartridge and BOTH save slots untouched.
		payload, err = uf2(im.Data[:ROMOffset], nil)
		return payload, current, err
	}
	empty, _ := slots(im.Game, nil)
	payload, err = uf2(im.Data, empty)
	return payload, nil, err
}
