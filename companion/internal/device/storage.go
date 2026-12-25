package device

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Windows keeps the original portable Recovery folder. Bundles and read-only
// application directories on Unix should never be used to store user data.
func RecoveryDir() (string, error) {
	if runtime.GOOS == "windows" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		return filepath.Join(filepath.Dir(exe), "Recovery"), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ThumbyGB", "Recovery"), nil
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

func recoveryPath(root, id string, data []byte) (string, error) {
	if _, err := hex.DecodeString(id); err != nil || len(id) != 16 || root == "" {
		return "", errors.New("missing recovery folder or invalid board ID")
	}
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("expected a recovery directory at %s", dir)
	}
	return filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256(data))), nil
}

func preserve(path string, data []byte) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return writeFile(path, data, nil)
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf("expected a regular recovery file at %s", path)
	}
	if err := verifyFile(path, data); err != nil {
		return fmt.Errorf("recovery backup differs at %s. %w", path, err)
	}
	return nil
}

func backup(root, id string, data []byte) error {
	if len(data) != FlashSize {
		return errors.New("incomplete original firmware")
	}
	base, err := recoveryPath(root, id, data)
	if err != nil {
		return err
	}
	restore, err := uf2(data, nil)
	if err != nil {
		return err
	}
	if err := preserve(base+".bin", data); err != nil {
		return err
	}
	return preserve(base+".uf2", restore)
}
