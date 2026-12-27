package device

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"strings"
	"time"
)

type FirmwareBackup struct {
	uf2      []byte
	flash    []byte
	Firmware string
	expected *metadata
	save     []byte
}

func (b *FirmwareBackup) IsStock() bool { return b.expected == nil }

func ReadFirmwareBackup(ctx context.Context, path string, bundle fs.FS) (*FirmwareBackup, error) {
	data, err := readSized(path, FlashSize*2)
	if err != nil {
		return nil, fmt.Errorf("could not read a full Thumby backup (4 MiB UF2): %w", err)
	}
	flash, err := decodeFlashUF2(data, FlashSize, true)
	if err != nil {
		return nil, err
	}
	// Legacy ThumbyGB backups left both tag areas entirely zeroed.
	first, last := backupTags(data)
	if bytes.Count(first, []byte{0}) != len(first) || bytes.Count(last, []byte{0}) != len(last) {
		digest := sha256.Sum256(flash)
		if !bytes.HasPrefix(first, []byte(backupMarker)) || !bytes.Equal(first, last) || !bytes.Equal(first[len(backupMarker):], digest[:]) {
			return nil, errors.New("firmware backup checksum mismatch. Choose an intact backup")
		}
	}
	if !bytes.HasPrefix(flash[MetaOffset:], []byte("THGB1001")) {
		if err := verifyStockProgram(ctx, flash); err != nil {
			return nil, err
		}
		return &FirmwareBackup{uf2: data, Firmware: "Stock firmware"}, nil
	}
	game, err := matchThumbyGB(flash, bundle)
	if err != nil {
		return nil, err
	}
	seq, save, valid := activeSave(flash, game)
	if !valid {
		return nil, errors.New("both save slots in the backup failed validation")
	}
	return &FirmwareBackup{
		uf2: data, flash: flash, Firmware: "ThumbyGB · " + game.Title, save: save,
		expected: &metadata{
			Firmware: crc32.ChecksumIEEE(flash[:GameEnd]), GameID: game.ID,
			Options: binary.LittleEndian.Uint32(flash[MetaOffset+16:]), Seq: seq,
		},
	}, nil
}

func decodeFlashUF2(data []byte, size int, complete bool) ([]byte, error) {
	if len(data) == 0 || len(data)%512 != 0 || len(data) > size*2 || complete && len(data) != size*2 {
		return nil, errors.New("invalid UF2 size")
	}
	flash := bytes.Repeat([]byte{0xff}, size)
	read := binary.LittleEndian.Uint32
	count := uint32(len(data) / 512)
	var next uint32
	for i := uint32(0); i < count; i++ {
		block := data[i*512 : (i+1)*512]
		offset := read(block[12:]) - 0x10000000
		if read(block) != 0x0a324655 || read(block[4:]) != 0x9e5d5157 || read(block[8:]) != 0x2000 ||
			offset%256 != 0 || offset < next || offset > uint32(size-256) || complete && offset != next ||
			read(block[16:]) != 256 || read(block[20:]) != i ||
			read(block[24:]) != count || read(block[28:]) != 0xe48bff56 || read(block[508:]) != 0x0ab16f30 {
			return nil, errors.New("invalid RP2040 UF2 block layout")
		}
		next = offset + 256
		copy(flash[offset:next], block[32:288])
	}
	return flash, nil
}

func matchThumbyGB(flash []byte, bundle fs.FS) (*Profile, error) {
	meta := flash[MetaOffset : MetaOffset+24]
	read := binary.LittleEndian.Uint32
	game := ProfileByID(read(meta[8:]))
	if game == nil || read(meta[12:]) != uint32(game.Size) || game.Size > GameEnd-ROMOffset ||
		read(meta[20:]) != crc32.ChecksumIEEE(meta[:20]) ||
		fmt.Sprintf("%x", sha256.Sum256(flash[ROMOffset:ROMOffset+game.Size])) != game.Digest {
		return nil, errors.New("the backup does not contain a verified ThumbyGB game")
	}
	firmware, err := game.readFirmware(bundle)
	if err != nil {
		return nil, err
	}
	program := bytes.Repeat([]byte{0xff}, MetaOffset)
	copy(program, firmware)
	saved := flash[:MetaOffset]
	if bytes.Contains(saved, []byte(romTag)) && !game.matchesTag(saved) {
		return nil, errors.New("the backup firmware targets a different cartridge")
	}
	if bytes.Equal(saved, program) {
		if !game.validOptions(read(meta[16:])) {
			return nil, errors.New("the backup contains invalid settings for this game")
		}
		return game, nil
	}
	// Earlier releases may predate ROM tags or support different options.
	digest := fmt.Sprintf("%x", sha256.Sum256(saved))
	for _, known := range game.RestoreDigests {
		if digest == known {
			return game, nil
		}
	}
	return nil, errors.New("the firmware does not match a known ThumbyGB build")
}

// Match the firmware's choice of the newest intact save, including a
// fallback to the older slot after an interrupted in-game write.
func activeSave(flash []byte, game *Profile) (seq uint32, data []byte, valid bool) {
	read := binary.LittleEndian.Uint32
	empty := true
	for offset := SaveOffset; offset < FlashSize; offset += 0x10000 {
		page := flash[offset:]
		if read(page) == 0xffffffff {
			// An interrupted write may leave intact data behind an erased header.
			const used = 4096 + SaveSize
			if bytes.Count(page[:used], []byte{0xff}) != used {
				empty = false
			}
			continue
		}
		empty = false
		save := page[4096 : 4096+SaveSize]
		if read(page) == 0x31564754 && read(page[4:]) == game.ID && read(page[8:]) > seq &&
			read(page[16:]) == crc32.ChecksumIEEE(page[:16]) && read(page[12:]) == crc32.ChecksumIEEE(save) && game.Valid(save) {
			seq, data = read(page[8:]), save
		}
	}
	return seq, data, empty || seq > 0
}

func (b Board) CanRestore() bool {
	return b.Stock || b.Boot.Root != "" || b.Serial != "" && !b.Dirty
}

func (c *Client) RestoreFirmware(b Board, backup *FirmwareBackup, report Progress) error {
	if backup == nil || len(backup.uf2) != FlashSize*2 {
		return errors.New("choose a complete Thumby firmware backup")
	}
	if !b.CanRestore() {
		return errors.New("connect a ready Thumby or start it in bootloader mode")
	}
	drive := b.Boot
	if drive.Root == "" {
		report("Restarting Thumby for restore…")
		if err := c.rebootForRestore(&b); err != nil {
			return err
		}
		var err error
		drive, err = c.waitBootDrive()
		if err != nil {
			return err
		}
	}
	writeErr := c.writeBootUF2(drive, backup.uf2, func() { report("Restoring firmware. Keep USB connected…") })
	var flush *flushError
	if writeErr != nil && !errors.As(writeErr, &flush) {
		return writeErr
	}
	if backup.expected != nil {
		report("Checking restored firmware and save…")
		if err := c.verify(b.Serial, *backup.expected, backup.save, backup.flash, report); err != nil {
			return errors.Join(err, writeErr)
		}
		report("Firmware and save verified after restart.")
		return nil
	}
	// Stock MicroPython has no readback protocol without interrupting the menu.
	report("Waiting for stock firmware to restart…")
	for i := 0; i < 80; i++ {
		c.sleep(300 * time.Millisecond)
		drives, err := c.drives()
		if err != nil || len(drives) != 0 {
			continue
		}
		ep, err := c.single()
		if err == nil && ep != nil && ep.Stock && (b.Serial == "" || strings.EqualFold(ep.USBSerial, b.Serial)) {
			if writeErr != nil {
				return fmt.Errorf("stock firmware reconnected, but the write could not be confirmed. Check the Thumby: %w", writeErr)
			}
			c.confirmedStock = ep.USBSerial
			report("Stock firmware reconnected. Check your files on the Thumby.")
			return nil
		}
	}
	return errors.Join(errors.New("could not confirm the stock firmware restarted. Check the Thumby before retrying"), writeErr)
}

func (c *Client) rebootForRestore(b *Board) error {
	if !b.Stock {
		_, err := c.rebootInstalled(*b)
		return err
	}
	if err := c.noDrive(); err != nil {
		return err
	}
	l, err := c.session(*b)
	if err != nil {
		return err
	}
	defer l.Close()
	b.Serial, err = l.identifyStock(b.USBSerial, c.sleep)
	if err != nil {
		return err
	}
	return l.send("machine.bootloader()\x04")
}
