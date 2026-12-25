package device

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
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
		return errors.New("File verification failed. Stopping")
	}
	return nil
}

func writeFile(path string, data []byte, replace bool) error {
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
	if replace {
		err = os.Rename(tmp, path)
	} else {
		// Create exclusively, including on FAT/exFAT where hard links are unavailable.
		var dst *os.File
		dst, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		if _, err = io.Copy(dst, bytes.NewReader(data)); err == nil {
			err = dst.Sync()
		}
		closeErr = dst.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(path)
			return err
		}
	}
	if err != nil {
		return err
	}
	return verifyFile(path, data)
}

func backup(root, id string, data []byte) error {
	if len(data) != FlashSize {
		return errors.New("Incomplete original firmware")
	}
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	base := filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256(data)))
	restore, err := uf2(data, nil)
	if err != nil {
		return err
	}
	for ext, payload := range map[string][]byte{".bin": data, ".uf2": restore} {
		path := base + ext
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			if err = writeFile(path, payload, false); err != nil {
				return err
			}
		}
		if err = verifyFile(path, payload); err != nil {
			return fmt.Errorf("Recovery backup differs at %s. %w", path, err)
		}
	}
	return nil
}
