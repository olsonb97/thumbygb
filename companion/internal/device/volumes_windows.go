package device

import (
	"fmt"
	"golang.org/x/sys/windows"
)

func volumes() ([]volume, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	var out []volume
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		path := fmt.Sprintf("%c:\\", 'A'+i)
		root, _ := windows.UTF16PtrFromString(path)
		if windows.GetDriveType(root) != windows.DRIVE_REMOVABLE {
			continue
		}
		var serial uint32
		if windows.GetVolumeInformation(root, nil, 0, &serial, nil, nil, nil, 0) != nil {
			continue
		}
		out = append(out, volume{path, fmt.Sprint(serial)})
	}
	return out, nil
}
