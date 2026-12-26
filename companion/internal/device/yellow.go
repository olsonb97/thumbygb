package device

import "bytes"

func validYellow(data []byte) bool {
	if len(data) != SaveSize || data[0x2f2c] > 6 || !bytes.Contains(data[0x2598:0x2598+11], []byte{80}) {
		return false
	}
	var sum byte
	for _, b := range data[0x2598:0x3524] {
		sum += b
	}
	return sum == 255
}
