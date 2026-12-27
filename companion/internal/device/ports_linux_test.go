package device

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLinuxUSBDiscovery(t *testing.T) {
	dir := t.TempDir()
	add := func(name, vendor, product, serial string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Join(path, "device"), 0700); err != nil {
			t.Fatal(err)
		}
		for key, value := range map[string]string{"idVendor": vendor, "idProduct": product, "serial": serial} {
			if value != "" {
				if err := os.WriteFile(filepath.Join(path, key), []byte(value+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	add("ttyS0", "2e8a", "0005", "uart")
	add("ttyHS0", "2e8a", "000a", "uart")
	add("ttyACM0", "2e8a", "000a", "ABCDEF0123456789")
	add("ttyACM1", "2E8A", "0005", "")
	add("ttyACM2", "2E8A", "000F", "bootloader")
	add("ttyACM3", "2E8A", "00ff", "third-party")
	add("ttyUSB0", "1234", "", "")
	want := []endpoint{
		{Name: "/dev/ttyACM0", USBSerial: "ABCDEF0123456789"},
		{Name: "/dev/ttyACM1", Stock: true},
		{Name: "/dev/ttyACM3", Other: true, USBSerial: "third-party"},
	}
	got, err := linuxEndpoints(dir)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
}
