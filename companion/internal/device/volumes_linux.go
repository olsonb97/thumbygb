package device

import (
	"bufio"
	"io"
	"os"
	"strings"
)

func volumes() ([]volume, error) {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return linuxVolumes(f)
}

// Use live mounts (including desktops that choose a custom automount path).
func linuxVolumes(r io.Reader) ([]volume, error) {
	var out []volume
	unescape := strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\")
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 1024*1024)
	for scanner.Scan() {
		left, right, ok := strings.Cut(scanner.Text(), " - ")
		// mountinfo separates fields with ASCII spaces. Unicode spaces
		// are literal path bytes, so strings.Fields can truncate the mount.
		fields, fs := strings.Split(left, " "), strings.Split(right, " ")
		if !ok || len(fields) < 6 || len(fs) < 2 || fields[3] != "/" || (fs[0] != "vfat" && fs[0] != "msdos") || !strings.HasPrefix(fs[1], "/dev/") {
			continue
		}
		out = append(out, volume{unescape.Replace(fields[4]), fields[0] + ":" + fields[2]})
	}
	return out, scanner.Err()
}
