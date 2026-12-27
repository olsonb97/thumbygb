package device

import (
	"strings"
	"testing"
)

func TestLinuxVolumesPreserveUnicodeMountpoint(t *testing.T) {
	const path = "/media/Game\u00a0Boy/RPI-RP2"
	got, err := linuxVolumes(strings.NewReader("18 2 8:1 / " + path + " rw - vfat /dev/sda1 rw\n"))
	if err != nil || len(got) != 1 || got[0].Root != path {
		t.Fatalf("unexpected boot drive path %q, %v", got, err)
	}
}
