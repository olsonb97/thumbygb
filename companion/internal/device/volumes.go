package device

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

type volume struct{ Root, ID string }

const uf2Marker = "INFO_UF2.TXT"

func bootDrives() ([]volume, error) {
	all, err := volumes()
	if err != nil {
		return nil, err
	}
	var drives []volume
	for _, v := range all {
		match, err := checkVolume(v)
		// Unrelated FAT volumes (e.g. /boot/efi) can be inaccessible.
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("cannot inspect boot volume %s: %w", v.Root, err)
		}
		if match {
			drives = append(drives, v)
		}
	}
	return drives, nil
}

func checkVolume(v volume) (bool, error) {
	root, err := os.OpenRoot(v.Root)
	if err != nil {
		return false, err
	}
	defer root.Close()
	return checkMarker(root)
}

func checkMarker(root *os.Root) (bool, error) {
	info, err := root.Lstat(uf2Marker)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 {
		return false, nil
	}
	f, err := root.Open(uf2Marker)
	if err != nil {
		return false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil {
		return false, err
	}
	return len(data) <= 4096 && isRP2040(string(data)), nil
}

func isRP2040(info string) bool {
	found := false
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Board-ID:") {
			if found || line != "Board-ID: RPI-RP2" {
				return false
			}
			found = true
		}
	}
	return found
}

func (c *Client) noDrive() error {
	drives, err := c.drives()
	if err != nil {
		return err
	}
	if len(drives) != 0 {
		return errors.New("disconnect existing RPI-RP2 drives and start the Thumby normally")
	}
	return nil
}

// A full write may be followed by a flush error when the board resets.
// Keep the error for diagnostics if readback also fails.
type flushError struct{ error }

func (c *Client) waitBootDrive() (volume, error) {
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
		return volume{}, err
	}
	if len(found) != 1 {
		return volume{}, errors.New("expected one RPI-RP2 drive. Check that USB storage mounted and retry")
	}
	return found[0], nil
}

func (c *Client) writeUF2(payload []byte, report Progress) error {
	drive, err := c.waitBootDrive()
	if err != nil {
		return err
	}
	return c.writeBootUF2(drive, payload, func() { report("Writing to Thumby. Keep USB connected…") })
}

func (c *Client) writeBootUF2(drive volume, payload []byte, beforeWrite func()) error {
	// Hold this mount across the stability check and the write. A path
	// lookup after unmount could otherwise create a UF2 on the host disk.
	root, err := os.OpenRoot(drive.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	c.sleep(500 * time.Millisecond)
	again, err := c.drives()
	if err != nil {
		return err
	}
	if len(again) != 1 || again[0] != drive {
		return errors.New("boot drive changed. No data written")
	}
	ports, err := c.ports()
	if err != nil {
		return err
	}
	if len(ports) != 0 {
		return errors.New("a compatible serial device is still present in boot mode. No data written")
	}
	match, err := checkMarker(root)
	if err != nil {
		return fmt.Errorf("cannot recheck boot drive: %w", err)
	}
	if !match {
		return errors.New("boot drive identifier changed. No data written")
	}
	beforeWrite()
	f, err := root.OpenFile("THUMBY.UF2", os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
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
