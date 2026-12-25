package device

import (
	"strings"
	"testing"
)

func TestLinuxVolumes(t *testing.T) {
	got, err := linuxVolumes(strings.NewReader("18 2 8:1 / /run/media/a\\040b/RPI-RP2 rw - vfat /dev/sda1 rw\n" +
		"19 2 8:2 / /boot rw - ext4 /dev/sda2 rw\n" +
		"20 2 8:1 /sub /media/bind rw - vfat /dev/sda1 rw\n"))
	if err != nil || len(got) != 1 || got[0].Root != "/run/media/a b/RPI-RP2" {
		t.Fatal(got, err)
	}
}
