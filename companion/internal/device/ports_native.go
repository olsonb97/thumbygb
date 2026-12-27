//go:build !linux

package device

import "go.bug.st/serial/enumerator"

func endpoints() ([]endpoint, error) {
	ports, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil, err
	}
	var result []endpoint
	for _, p := range ports {
		if p.IsUSB {
			result = addUSBPort(result, p.Name, p.VID, p.PID, p.SerialNumber)
		}
	}
	return result, nil
}
