package device

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const readbackBinary = "_readback.bin"

func readbackUF2(bundle fs.FS) ([]byte, error) {
	bin, err := fs.ReadFile(bundle, readbackBinary)
	if err != nil {
		return nil, fmt.Errorf("firmware backup reader unavailable: %w", err)
	}
	if len(bin) <= 256 || len(bin) > 0x40000 || !bytes.Contains(bin, []byte("THGB-BACKUP1\x00")) ||
		bytes.Contains(bin, []byte("THGB-ROM:")) {
		return nil, errors.New("invalid firmware backup reader")
	}
	data := make([]byte, (len(bin)+255)&^255)
	copy(data, bin)
	// This UF2 targets SRAM exclusively. It cannot program the flash chip.
	return encodeUF2(uf2Region{0x20000000, data}), nil
}

// Resolve both paths so mount aliases and Windows short names compare equally.
func resolvedFolder(path string) (string, error) {
	dir, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dir)
}

func (c *Client) checkBackupTarget(path string) error {
	if path == "" {
		return errors.New("choose a firmware backup file")
	}
	drives, err := c.drives()
	if err != nil {
		return err
	}
	if len(drives) != 0 {
		dir, err := resolvedFolder(filepath.Dir(path))
		if err != nil {
			return err
		}
		for _, drive := range drives {
			root, err := resolvedFolder(drive.Root)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, dir)
			if err == nil && filepath.IsLocal(rel) {
				return errors.New("save the backup to your computer. Copying a UF2 to RPI-RP2 flashes the device")
			}
		}
	}
	return nil
}

// A drive can be remounted or become a boot volume while we read the device.
func (c *Client) firmwareWriter(path string) (func([]byte) error, error) {
	if err := c.checkBackupTarget(path); err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	before, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() || !os.SameFile(before, before) {
		return nil, errors.New("choose an accessible backup folder")
	}
	return func(data []byte) error {
		if err := c.checkBackupTarget(path); err != nil {
			return err
		}
		if now, err := os.Stat(dir); err != nil || !os.SameFile(before, now) {
			return errors.New("the backup folder changed during the transfer")
		}
		return saveFirmware(path, data)
	}, nil
}

func (c *Client) BackupFirmware(b Board, path string, report Progress) error {
	if b.Stock {
		return c.BackupStock(b, path, report)
	}
	save, err := c.firmwareWriter(path)
	if err != nil {
		return err
	}
	switch {
	case b.Dump && b.Serial != "" && !b.Dirty:
		return c.backupInstalled(b, save, report)
	case b.Boot.Root != "" || b.Serial != "" && !b.Dirty:
		return c.backupWithReader(b, save, report)
	default:
		return errors.New("put your Thumby in the RP2040 bootloader to back up this firmware")
	}
}

func (c *Client) backupInstalled(b Board, save func([]byte) error, report Progress) error {
	l, err := c.session(b)
	if err != nil {
		return err
	}
	defer l.Close()
	if err := l.confirmBoard(b); err != nil {
		return err
	}
	data, err := l.readFlash(report)
	if err != nil {
		return err
	}
	if err := l.confirmBoard(b); err != nil {
		return err
	}
	return save(data)
}

func (l *link) readFlash(report Progress) ([]byte, error) {
	report("Reading firmware and saves…")
	header, err := l.ask("DUMP")
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(header)
	if len(fields) != 3 || fields[0] != "DUMP" || fields[1] != fmt.Sprint(FlashSize) {
		return nil, errors.New("the Thumby did not start a full firmware backup")
	}
	checksum, err := number(fields[2], 16)
	if err != nil {
		return nil, err
	}
	data := make([]byte, FlashSize)
	l.reader.deadline = time.Now().Add(90 * time.Second)
	for offset := 0; offset < len(data); offset += 32768 {
		if _, err := io.ReadFull(l.in, data[offset:offset+32768]); err != nil {
			return nil, fmt.Errorf("firmware backup ended early: %w", err)
		}
		if (offset+32768)%262144 == 0 {
			report(fmt.Sprintf("Reading firmware and saves · %d%%", 100*(offset+32768)/len(data)))
		}
	}
	if crc32.ChecksumIEEE(data) != checksum {
		return nil, errors.New("firmware backup checksum did not match the device")
	}
	return data, nil
}

// Store the flash digest twice in unused UF2 padding. The payload and all
// bootloader fields stay unchanged, even for a manual BOOTSEL restore.
const backupMarker = "THGBSUM1"

func backupTags(uf2 []byte) ([]byte, []byte) {
	const start = 32 + 256
	const end = start + len(backupMarker) + sha256.Size
	last := len(uf2) - 512
	return uf2[start:end], uf2[last+start : last+end]
}

func checkedBackup(data []byte) ([]byte, error) {
	if len(data) != FlashSize {
		return nil, errors.New("the backup must contain all 2 MiB of Thumby flash")
	}
	restore, err := uf2(data, nil)
	if err != nil {
		return nil, err
	}
	first, last := backupTags(restore)
	digest := sha256.Sum256(data)
	copy(first, backupMarker)
	copy(first[len(backupMarker):], digest[:])
	copy(last, first)
	return restore, nil
}

func saveFirmware(path string, data []byte) error {
	restore, err := checkedBackup(data)
	if err != nil {
		return err
	}
	return writeFile(path, restore, nil)
}

func (c *Client) backupWithReader(b Board, save func([]byte) error, report Progress) error {
	payload, err := readbackUF2(c.bundle)
	if err != nil {
		return err
	}
	drive := b.Boot
	var before metadata
	if drive.Root == "" {
		report("Restarting Thumby for backup…")
		before, err = c.rebootInstalled(b)
		if err != nil {
			return err
		}
		drive, err = c.waitBootDrive()
		if err != nil {
			return err
		}
	}
	writeErr := c.writeBootUF2(drive, payload, func() { report("Starting the backup reader…") })
	var flush *flushError
	if writeErr != nil && !errors.As(writeErr, &flush) {
		return writeErr
	}
	l, err := c.waitReadback()
	if err != nil {
		return errors.Join(err, writeErr)
	}
	data, err := l.readFlash(report)
	// Always give control back to the installed firmware. The RAM reader
	// also reboots on its own if the serial connection disappears.
	_ = l.send("TGB RUN\n")
	_ = l.Close()
	if err != nil {
		return err
	}
	if b.Serial != "" && crc32.ChecksumIEEE(data[:GameEnd]) != before.Firmware {
		return errors.New("the firmware read back differs from the Thumby that restarted")
	}
	if b.Serial != "" && b.Game != nil {
		seq, save, _ := activeSave(data, b.Game)
		if seq != before.Seq || crc32.ChecksumIEEE(save) != before.Checksum {
			return errors.New("the save read back differs from the Thumby that restarted")
		}
	}
	return save(data)
}

func (c *Client) rebootInstalled(b Board) (metadata, error) {
	if err := c.noDrive(); err != nil {
		return metadata{}, err
	}
	l, err := c.session(b)
	if err != nil {
		return metadata{}, err
	}
	defer l.Close()
	before, err := l.check()
	if err != nil {
		return metadata{}, err
	}
	if before.Seq != b.Seq || b.Game != nil && before.GameID != b.Game.ID {
		return metadata{}, errors.New("installed game or save changed before restart")
	}
	if err := l.confirmBoard(b); err != nil {
		return metadata{}, err
	}
	if err := l.rebootToBootloader(b); err != nil {
		return metadata{}, err
	}
	return before, nil
}

func (c *Client) waitReadback() (*link, error) {
	deadline := time.Now().Add(30 * time.Second)
	for i := 0; i < 100 && time.Now().Before(deadline); i++ {
		c.sleep(300 * time.Millisecond)
		ep, err := c.single()
		if err != nil {
			return nil, err
		}
		if ep == nil || ep.Stock || ep.Other || ep.USBSerial != "" && !strings.EqualFold(ep.USBSerial, "EEEEEEEEEEEEEEEE") {
			continue
		}
		p, err := c.open(ep.Name)
		if err != nil {
			continue
		}
		l := connect(p)
		if reply, err := l.ask("?"); err == nil && reply == "THGB-BACKUP1" {
			return l, nil
		}
		l.Close()
	}
	return nil, errors.New("the Thumby backup reader did not reconnect over USB")
}
