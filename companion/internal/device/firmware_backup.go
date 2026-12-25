package device

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func (c *Client) BackupFirmware(b Board, path string, report Progress) error {
	if path == "" {
		return errors.New("choose a firmware backup file")
	}
	drives, err := c.drives()
	if err != nil {
		return err
	}
	if len(drives) != 0 {
		dir, err := filepath.EvalSymlinks(filepath.Dir(path))
		if err != nil {
			return err
		}
		dir, err = filepath.Abs(dir)
		if err != nil {
			return err
		}
		for _, drive := range drives {
			rel, err := filepath.Rel(drive.Root, dir)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return errors.New("save the backup to your computer. Copying a UF2 to RPI-RP2 flashes the device")
			}
		}
	}
	switch {
	case b.Stock:
		return c.BackupStock(b, path, report)
	case b.Boot.Root != "":
		return c.backupBootDrive(b.Boot, path, report)
	case b.Dump && b.Serial != "" && !b.Dirty:
		return c.backupInstalled(b, path, report)
	default:
		return errors.New("put your Thumby in the RP2040 bootloader to back up this firmware")
	}
}

func (c *Client) backupInstalled(b Board, path string, report Progress) error {
	l, err := c.session(b)
	if err != nil {
		return err
	}
	defer l.Close()
	if err := l.confirmBoard(b); err != nil {
		return err
	}
	report("Reading firmware and saves…")
	header, err := l.ask("DUMP")
	if err != nil {
		return err
	}
	fields := strings.Fields(header)
	if len(fields) != 3 || fields[0] != "DUMP" || fields[1] != fmt.Sprint(FlashSize) {
		return errors.New("the Thumby did not start a full firmware backup")
	}
	checksum, err := number(fields[2], 16)
	if err != nil {
		return err
	}
	data := make([]byte, FlashSize)
	l.reader.deadline = time.Now().Add(90 * time.Second)
	for offset := 0; offset < len(data); offset += 32768 {
		if _, err := io.ReadFull(l.in, data[offset:offset+32768]); err != nil {
			return fmt.Errorf("firmware backup ended early: %w", err)
		}
		if (offset+32768)%262144 == 0 {
			report(fmt.Sprintf("Reading firmware and saves · %d%%", 100*(offset+32768)/len(data)))
		}
	}
	if crc32.ChecksumIEEE(data) != checksum {
		return errors.New("firmware backup checksum did not match the device")
	}
	if err := l.confirmBoard(b); err != nil {
		return err
	}
	return saveFirmware(path, data)
}

func saveFirmware(path string, data []byte) error {
	if len(data) != FlashSize {
		return errors.New("the backup must contain all 2 MiB of Thumby flash")
	}
	restore, err := uf2(data, nil)
	if err != nil {
		return err
	}
	return writeFile(path, restore, nil)
}

func (c *Client) backupBootDrive(boot volume, path string, report Progress) error {
	checkDrive := func() error {
		found, err := c.drives()
		if err != nil {
			return err
		}
		if len(found) != 1 || found[0] != boot {
			return errors.New("the RP2040 boot drive changed. Reconnect your Thumby and retry")
		}
		return nil
	}
	if err := checkDrive(); err != nil {
		return err
	}
	tool, err := exec.LookPath("picotool")
	if err != nil {
		return errors.New("install Raspberry Pi picotool and add it to PATH to read firmware in bootloader mode")
	}
	dir, err := os.MkdirTemp("", "thumbygb-readback-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	image := filepath.Join(dir, "flash.bin")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	// Select only RP2040 BOOTSEL targets. picotool refuses ambiguous devices.
	cmd := exec.CommandContext(ctx, tool, "save", "-r", "0x10000000", "0x10200000",
		"-v", image, "-t", "bin", "--vid", "0x2e8a", "--pid", "0x0003")
	hideToolWindow(cmd)
	report("Reading and verifying RP2040 flash…")
	output, err := cmd.CombinedOutput()
	if err != nil {
		if detail := strings.TrimSpace(string(output)); detail != "" {
			return fmt.Errorf("picotool could not read the bootloader: %s", detail)
		}
		return fmt.Errorf("picotool could not read the bootloader: %w", err)
	}
	if err := checkDrive(); err != nil {
		return err
	}
	data, err := readSized(image, FlashSize)
	if err != nil {
		return err
	}
	return saveFirmware(path, data)
}
