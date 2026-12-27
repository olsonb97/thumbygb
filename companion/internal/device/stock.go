package device

import (
	"bytes"
	"crypto/sha256"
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
		return "", errors.New("stock console did not respond")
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
		return "", errors.New("could not verify the original Thumby")
	}
	return strings.TrimSpace(data), nil
}

func (l *link) identifyStock(usbSerial string, sleep func(time.Duration)) (serial string, err error) {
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
	defer func() {
		if err != nil {
			// Leave the raw console without rebooting an unverified board.
			err = errors.Join(err, l.send("\r\x02"))
		}
	}()
	// An interrupted program can leave a friendly REPL prompt (>>>) first.
	for attempts := 0; ; attempts++ {
		prompt, err := l.until('>')
		if err == nil && strings.HasSuffix(prompt, "raw REPL; CTRL-B to exit\r\n") {
			break
		}
		if err != nil || attempts >= 4 {
			return "", errors.New("could not enter the stock console. Restart the Thumby and retry")
		}
	}
	// MicroPython can optimize assertions away. Check explicitly instead.
	id, err := l.raw("import machine,os,ubinascii,uctypes,gc\ngc.collect()\nprint(ubinascii.hexlify(machine.unique_id()).decode() if 'thumby.cfg' in os.listdir('/') else 'unknown')")
	if err != nil {
		return "", err
	}
	if _, err = hex.DecodeString(id); err != nil || len(id) != 16 {
		return "", errors.New("could not identify a stock Thumby. Check thumby.cfg and restart the device")
	}
	if usbSerial != "" && !strings.EqualFold(usbSerial, id) {
		return "", errors.New("stock Thumby identifier does not match the USB serial. No firmware written")
	}
	return strings.ToUpper(id), nil
}

func (l *link) restartStock() error {
	if err := l.send("machine.reset()\x04"); err != nil {
		return fmt.Errorf("restart the Thumby to return to the stock menu: %w", err)
	}
	return nil
}

// BackupStock saves a verified image and restarts MicroPython in stock mode.
func (c *Client) BackupStock(b Board, path string, report Progress) (err error) {
	if !b.Stock || path == "" {
		return errors.New("connect a stock Thumby and choose a backup file")
	}
	save, err := c.firmwareWriter(path)
	if err != nil {
		return err
	}
	l, err := c.session(b)
	if err != nil {
		return err
	}
	defer l.Close()
	if _, err = l.identifyStock(b.USBSerial, c.sleep); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, l.restartStock()) }()
	data, err := l.stockBackup(report)
	if err != nil {
		return err
	}
	if err := save(data); err != nil {
		return fmt.Errorf("could not save the stock firmware backup: %w", err)
	}
	if knownStockProgram(sha256.Sum256(data[:stockProgramSize])) && stockFilesystem(data[stockProgramSize:]) {
		c.confirmedStock = b.USBSerial
	}
	report("Firmware backup saved.")
	return nil
}

// Read twice before creating a restorable UF2 from the entire device.
func (l *link) stockBackup(report Progress) ([]byte, error) {
	data := make([]byte, FlashSize)
	var page [4096]byte
	for pass := 1; pass <= 2; pass++ {
		for i := 0; i < FlashSize; i += len(page) {
			if i%(8*len(page)) == 0 {
				report(fmt.Sprintf("Backing up original firmware · %d/2 · %d%%", pass, 100*i/FlashSize))
			}
			line, e := l.raw(fmt.Sprintf("print(ubinascii.hexlify(uctypes.bytes_at(%d,4096)).decode())", 0x10000000+i))
			if e != nil {
				return nil, e
			}
			if len(line) != len(page)*2 {
				return nil, errors.New("incomplete stock firmware response")
			}
			if _, e = hex.Decode(page[:], []byte(line)); e != nil {
				return nil, errors.New("invalid stock firmware response")
			}
			if pass == 1 {
				copy(data[i:], page[:])
			} else if !bytes.Equal(page[:], data[i:i+len(page)]) {
				return nil, errors.New("stock backup reads differ. Stopping")
			}
		}
	}
	return data, nil
}
