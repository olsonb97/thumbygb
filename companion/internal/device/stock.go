package device

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Stock Thumby runs MicroPython. Enter its raw REPL only after confirmation.
func (l *link) raw(code string) (string, error) {
	if err := l.send(code + "\x04"); err != nil {
		return "", err
	}
	var ack [2]byte
	if _, err := io.ReadFull(l.in, ack[:]); err != nil || string(ack[:]) != "OK" {
		return "", errors.New("Stock console did not respond")
	}
	data, err := l.until(4)
	if err != nil {
		return "", err
	}
	stderr, err := l.until(4)
	if err != nil {
		return "", err
	}
	end, err := l.in.ReadByte()
	if err != nil || end != '>' || stderr != "" {
		return "", errors.New("Could not verify the original Thumby")
	}
	return strings.TrimSpace(data), nil
}

func (l *link) preserveStock(root string, report Progress, sleep func(time.Duration)) (string, error) {
	if err := l.send("\r\x03\x03"); err != nil {
		return "", err
	}
	sleep(200 * time.Millisecond)
	if err := l.ResetInputBuffer(); err != nil {
		return "", err
	}
	if err := l.send("\r\x01"); err != nil {
		return "", err
	}
	// An interrupted program can leave a friendly REPL prompt (>>>) first.
	for attempts := 0; ; attempts++ {
		prompt, err := l.until('>')
		if err == nil && strings.HasSuffix(prompt, "raw REPL; CTRL-B to exit\r\n") {
			break
		}
		if err != nil || attempts >= 4 {
			return "", errors.New("Could not enter the stock console. Restart the Thumby and retry")
		}
	}
	id, err := l.raw("import machine,os,ubinascii,uctypes,gc\nassert 'thumby.cfg' in os.listdir()\ngc.collect()\nprint(ubinascii.hexlify(machine.unique_id()).decode())")
	if err != nil {
		return "", err
	}
	if _, err = hex.DecodeString(id); err != nil || len(id) != 16 {
		return "", errors.New("Invalid stock board ID")
	}
	id = strings.ToUpper(id)
	data := make([]byte, FlashSize)
	var page [4096]byte
	for pass := 1; pass <= 2; pass++ {
		for i := 0; i < FlashSize; i += len(page) {
			if i%(8*len(page)) == 0 {
				report(fmt.Sprintf("Backing up original firmware · %d/2 · %d%%", pass, 100*i/FlashSize))
			}
			line, e := l.raw(fmt.Sprintf("print(ubinascii.hexlify(uctypes.bytes_at(%d,4096)).decode())", 0x10000000+i))
			if e != nil {
				return "", e
			}
			if len(line) != len(page)*2 {
				return "", errors.New("Incomplete stock firmware response")
			}
			if _, e = hex.Decode(page[:], []byte(line)); e != nil {
				return "", errors.New("Invalid stock firmware response")
			}
			if pass == 1 {
				copy(data[i:], page[:])
			} else if !bytes.Equal(page[:], data[i:i+len(page)]) {
				return "", errors.New("Stock backup reads differ. Stopping")
			}
		}
	}
	if err = backup(root, id, data); err != nil {
		return "", err
	}
	return id, nil
}
