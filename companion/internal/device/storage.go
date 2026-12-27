package device

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// SaveSnapshot binds overwrite confirmation to a file and its contents.
// In-place save edits can leave both size and timestamp unchanged.
type SaveSnapshot struct {
	info   os.FileInfo
	digest []byte
}

func SaveDestination(path string) (*SaveSnapshot, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	name := filepath.Base(path)
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	digest, err := saveDigest(root, name, info)
	if err != nil {
		return nil, err
	}
	return &SaveSnapshot{info, digest}, nil
}

func saveDigest(root *os.Root, name string, info os.FileInfo) ([]byte, error) {
	if !info.Mode().IsRegular() {
		return nil, errors.New("choose a regular save file")
	}
	if info.Size() > FlashSize {
		return nil, errors.New("file is too large to be a Thumby save. Choose a different filename")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !sameSave(info, opened) {
		return nil, errors.New("the save changed while checking it. Choose the file again")
	}
	hash := sha256.New()
	if _, err := io.CopyN(hash, f, info.Size()); err != nil {
		return nil, err
	}
	after, err := root.Lstat(name)
	if err != nil || !sameSave(info, after) {
		return nil, errors.New("the save changed while checking it. Choose the file again")
	}
	return hash.Sum(nil), nil
}

func sameSave(previous, now os.FileInfo) bool {
	return now.Mode().IsRegular() && os.SameFile(previous, now) &&
		now.Size() == previous.Size() && now.ModTime().Equal(previous.ModTime())
}

func (previous *SaveSnapshot) unchanged(root *os.Root, name string) bool {
	now, err := root.Lstat(name)
	if err != nil || previous.info == nil || !sameSave(previous.info, now) {
		return false
	}
	digest, err := saveDigest(root, name, now)
	return err == nil && bytes.Equal(previous.digest, digest)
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

func writeFile(path string, data []byte, previous *SaveSnapshot) error {
	dir := filepath.Dir(path)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	// A boot drive can appear during a transfer. Even a temporary file
	// containing UF2 blocks could program it, regardless of the filename.
	// An unreadable or unfamiliar marker cannot rule out a bootloader.
	if _, err := root.Lstat(uf2Marker); err == nil {
		return errors.New("save the backup to your computer, outside the UF2 boot drive")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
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
		if !previous.unchanged(root, filepath.Base(path)) {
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
