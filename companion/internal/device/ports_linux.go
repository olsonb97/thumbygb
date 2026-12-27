package device

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func endpoints() ([]endpoint, error) {
	return linuxEndpoints("/sys/class/tty")
}

// go-serial's Linux port listing opens unrelated UARTs. Read the kernel's
// USB attributes instead so background discovery never toggles their lines.
func linuxEndpoints(ttyDir string) ([]endpoint, error) {
	entries, err := os.ReadDir(ttyDir)
	if err != nil {
		return nil, err
	}
	var result []endpoint
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "ttyACM") && !strings.HasPrefix(name, "ttyUSB") {
			continue
		}
		device, err := filepath.EvalSymlinks(filepath.Join(ttyDir, name, "device"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		usb := filepath.Dir(device)
		vid, err := os.ReadFile(filepath.Join(usb, "idVendor"))
		if errors.Is(err, os.ErrNotExist) && strings.HasPrefix(name, "ttyUSB") {
			usb = filepath.Dir(usb)
			vid, err = os.ReadFile(filepath.Join(usb, "idVendor"))
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		vendor := strings.TrimSpace(string(vid))
		if !strings.EqualFold(vendor, "2E8A") {
			continue
		}
		pid, err := os.ReadFile(filepath.Join(usb, "idProduct"))
		if err != nil {
			return nil, err
		}
		serial, err := os.ReadFile(filepath.Join(usb, "serial"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		result = addUSBPort(result, "/dev/"+name, vendor, strings.TrimSpace(string(pid)), strings.TrimSpace(string(serial)))
	}
	return result, nil
}
