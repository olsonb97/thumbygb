package device

import (
	"fmt"
	"golang.org/x/sys/unix"
)

func volumes() ([]volume, error) {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil, err
	}
	mounts := make([]unix.Statfs_t, n+8)
	n, err = unix.Getfsstat(mounts, unix.MNT_NOWAIT)
	if err != nil {
		return nil, err
	}
	if n >= len(mounts) {
		return nil, fmt.Errorf("mounts changed while checking boot volume")
	}
	var out []volume
	for _, m := range mounts[:n] {
		if unix.ByteSliceToString(m.Fstypename[:]) != "msdos" {
			continue
		}
		out = append(out, volume{unix.ByteSliceToString(m.Mntonname[:]), fmt.Sprint(m.Fsid)})
	}
	return out, nil
}
