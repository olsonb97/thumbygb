package device

import "strings"

type endpoint struct {
	Name, USBSerial string
	Stock           bool
	Other           bool
}

func addUSBPort(ports []endpoint, path, vid, pid, serial string) []endpoint {
	pid = strings.ToUpper(pid)
	if !strings.EqualFold(vid, "2E8A") || pid == "0003" || pid == "000F" {
		return ports
	}
	return append(ports, endpoint{
		Name: path, USBSerial: serial, Stock: pid == "0005",
		Other: pid != "0005" && pid != "000A",
	})
}
