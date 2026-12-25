package device

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
)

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
	f, err := os.CreateTemp(filepath.Dir(path), ".thumbygb-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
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
		err = os.Rename(tmp, path)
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
