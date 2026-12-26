package device

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

func SaveDestination(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	// On Windows Lstat defers looking up the file ID until SameFile.
	// Capture it before the overwrite dialog and the USB transfer.
	if !info.Mode().IsRegular() || !os.SameFile(info, info) {
		return nil, errors.New("choose a regular save file")
	}
	return info, nil
}

func verifyFile(path string, expected []byte) error {
	actual, err := readSized(path, len(expected))
	if err != nil {
		return err
	}
	if !bytes.Equal(expected, actual) {
		return errors.New("file verification failed. Stopping")
	}
	return nil
}

func writeFile(path string, data []byte, previous os.FileInfo) error {
	dir := filepath.Dir(path)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	// A boot drive can appear during a transfer. Even a temporary file
	// containing UF2 blocks could program it, regardless of the filename.
	boot, err := checkMarker(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if boot {
		return errors.New("save the backup to your computer, outside the RPI-RP2 boot drive")
	}
	name := ".thumbygb-" + rand.Text()
	f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, name)
	defer root.Remove(name)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	created, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if current, err := os.Lstat(tmp); err != nil || !os.SameFile(created, current) {
		return errors.New("the backup destination changed during the transfer")
	}
	if err = verifyFile(tmp, data); err != nil {
		return err
	}
	if previous != nil {
		// The file picker and USB transfer can both take a long time.
		// Never apply an old overwrite confirmation to a new destination.
		now, statErr := os.Lstat(path)
		if statErr != nil || !now.Mode().IsRegular() || !os.SameFile(previous, now) ||
			now.Size() != previous.Size() || !now.ModTime().Equal(previous.ModTime()) {
			return errors.New("destination changed during the download. Choose the file again")
		}
		err = root.Rename(name, filepath.Base(path))
	} else {
		// Publish the verified bytes in one step. A new file created by
		// another application while we read the save must win this race.
		err = moveNew(tmp, path)
	}
	if err != nil {
		return err
	}
	return verifyFile(path, data)
}
