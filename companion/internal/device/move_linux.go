package device

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func moveNew(tmp, path string) error {
	err := unix.Renameat2(unix.AT_FDCWD, tmp, unix.AT_FDCWD, path, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.EOPNOTSUPP) {
		// Filesystems without renameat2 may still support hard links.
		// The caller removes the temporary name.
		return os.Link(tmp, path)
	}
	return err
}
