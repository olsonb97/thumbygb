package device

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type volume struct{ Root, ID string }

func bootDrives() ([]volume, error) {
	all, err := volumes()
	if err != nil {
		return nil, err
	}
	var drives []volume
	for _, v := range all {
		path := filepath.Join(v.Root, "INFO_UF2.TXT")
		info, err := os.Lstat(path)
		// Unrelated FAT volumes (e.g. /boot/efi) can be inaccessible.
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("Cannot inspect boot volume %s: %w", v.Root, err)
		}
		if !info.Mode().IsRegular() || info.Size() > 4096 {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if isRP2040(string(data)) {
			drives = append(drives, v)
		}
	}
	return drives, nil
}

func isRP2040(info string) bool {
	for _, line := range strings.Split(info, "\n") {
		if strings.TrimSpace(line) == "Board-ID: RPI-RP2" {
			return true
		}
	}
	return false
}

func (c *Client) noDrive() error {
	drives, err := c.drives()
	if err != nil {
		return err
	}
	if len(drives) != 0 {
		return errors.New("Disconnect existing RPI-RP2 drives and start the Thumby normally")
	}
	return nil
}

// A full write may be followed by a flush error when the board resets.
// Keep the error for diagnostics if readback also fails.
type flushError struct{ error }

func (c *Client) writeUF2(payload []byte, report Progress) error {
	var found []volume
	var err error
	for i := 0; i < 80; i++ {
		c.sleep(250 * time.Millisecond)
		found, err = c.drives()
		if err == nil && len(found) > 0 {
			break
		}
	}
	if err != nil {
		return err
	}
	if len(found) != 1 {
		return errors.New("Expected one RPI-RP2 drive. Check that USB storage mounted and retry")
	}
	c.sleep(500 * time.Millisecond)
	again, err := c.drives()
	if err != nil {
		return err
	}
	if len(again) != 1 || again[0] != found[0] {
		return errors.New("Boot drive changed. No data written")
	}
	report("Writing to Thumby. Keep USB connected…")
	f, err := os.OpenFile(filepath.Join(found[0].Root, "THUMBY.UF2"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	n, err := f.Write(payload)
	if err == nil && n != len(payload) {
		err = io.ErrShortWrite
	}
	if err != nil {
		f.Close()
		return fmt.Errorf("UF2 write failed. Check the device before retrying: %w", err)
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return &flushError{err}
	}
	return nil
}
