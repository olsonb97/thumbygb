package device

import "golang.org/x/sys/unix"

func moveNew(tmp, path string) error {
	return unix.RenamexNp(tmp, path, unix.RENAME_EXCL)
}
