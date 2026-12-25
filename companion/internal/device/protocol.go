package device

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"strconv"
	"strings"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

type port interface {
	io.ReadWriteCloser
	ResetInputBuffer() error
}

type endpoint struct {
	Name, USBSerial string
	Stock           bool
}

func endpoints() ([]endpoint, error) {
	ports, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil, err
	}
	var result []endpoint
	for _, p := range ports {
		if !p.IsUSB || !strings.EqualFold(p.VID, "2E8A") {
			continue
		}
		switch strings.ToUpper(p.PID) {
		case "0005", "000A":
			result = append(result, endpoint{p.Name, p.SerialNumber, p.PID == "0005"})
		}
	}
	return result, nil
}

func openPort(name string) (port, error) {
	p, err := serial.Open(name, &serial.Mode{BaudRate: 115200, DataBits: 8, InitialStatusBits: &serial.ModemOutputBits{DTR: true}})
	if err != nil {
		return nil, fmt.Errorf("Cannot open %s. Check permissions and close other serial apps. %w", name, err)
	}
	if err = p.SetReadTimeout(3 * time.Second); err == nil {
		err = p.ResetInputBuffer()
	}
	if err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

// go-serial reports a read timeout as (0, nil). Convert it before buffering.
type timedReader struct{ io.Reader }

func (r timedReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if n == 0 && err == nil {
		err = errors.New("Thumby did not respond in time")
	}
	return n, err
}

type link struct {
	port
	in *bufio.Reader
}

func connect(p port) *link { return &link{p, bufio.NewReaderSize(timedReader{p}, 16384)} }
func (l *link) send(cmd string) error {
	n, err := io.WriteString(l.port, cmd)
	if err == nil && n != len(cmd) {
		return io.ErrShortWrite
	}
	return err
}
func (l *link) until(delim byte) (string, error) {
	b, err := l.in.ReadSlice(delim)
	if err != nil {
		return "", fmt.Errorf("Reading USB response: %w", err)
	}
	return string(b[:len(b)-1]), nil
}
func (l *link) ask(cmd string) (string, error) {
	request := "TGB " + cmd + "\n"
	if cmd == "?" {
		request = "TGB?\n"
	}
	if err := l.send(request); err != nil {
		return "", err
	}
	s, err := l.until('\n')
	return strings.TrimSpace(s), err
}

type Board struct {
	endpoint
	Serial         string
	Game           *Profile
	Seq            uint32
	Dirty, Stopped bool
}

func (b Board) Ready() bool   { return !b.Stock && b.Game != nil && !b.Dirty && !b.Stopped }
func (b Board) HasSave() bool { return b.Seq != 0 }

type metadata struct{ Firmware, GameID, Seq, Options, Checksum uint32 }

func number(s string, base int) (uint32, error) {
	if base == 16 && len(s) != 8 {
		return 0, errors.New("Invalid device identifier or checksum")
	}
	value, err := strconv.ParseUint(s, base, 32)
	if err != nil {
		return 0, errors.New("Malformed device response")
	}
	return uint32(value), nil
}

func (l *link) check() (metadata, error) {
	s, err := l.ask("CHECK")
	if err != nil {
		return metadata{}, err
	}
	fields := strings.Fields(s)
	if len(fields) != 6 || fields[0] != "CHECK" {
		return metadata{}, errors.New("Device check failed")
	}
	var m metadata
	for i, dst := range []*uint32{&m.Firmware, &m.GameID, &m.Seq, &m.Options, &m.Checksum} {
		base := 16
		if i == 2 || i == 3 {
			base = 10
		}
		*dst, err = number(fields[i+1], base)
		if err != nil {
			return metadata{}, err
		}
	}
	return m, nil
}

func (l *link) identify(ep endpoint) (Board, error) {
	b := Board{endpoint: ep}
	s, err := l.ask("?")
	if err != nil {
		return b, err
	}
	f := strings.Fields(s)
	if len(f) < 5 || f[0] != "THGB1" || len(f[1]) != 16 {
		return b, errors.New("Unexpected USB device")
	}
	if _, err = hex.DecodeString(f[1]); err != nil {
		return b, errors.New("Invalid board ID")
	}
	b.Serial = strings.ToUpper(f[1])
	kv := make(map[string]string)
	for _, field := range f[2:] {
		k, v, ok := strings.Cut(field, "=")
		if _, exists := kv[k]; exists || !ok || v == "" {
			return b, errors.New("Malformed device status")
		}
		kv[k] = v
	}
	for _, k := range []string{"dirty", "stopped"} {
		if kv[k] != "0" && kv[k] != "1" {
			return b, errors.New("Unknown device status")
		}
	}
	b.Dirty = kv["dirty"] == "1"
	b.Stopped = kv["stopped"] == "1"
	b.Seq, err = number(kv["seq"], 10)
	if err != nil {
		return b, err
	}
	var id uint32
	if game, ok := kv["game"]; ok {
		id, err = number(game, 16)
		if err != nil {
			return b, err
		}
	} else {
		// Older builds report the cartridge ID only through CHECK.
		m, e := l.check()
		if e != nil {
			return b, e
		}
		id = m.GameID
	}
	b.Game = profile(id)
	return b, nil
}

type Progress func(string)

func (l *link) readSave(m metadata, report Progress) ([]byte, error) {
	if m.Seq == 0 {
		return nil, nil
	}
	data := make([]byte, SaveSize)
	for i := 0; i < SaveSize/256; i++ {
		if i%16 == 0 {
			report(fmt.Sprintf("Reading save · %d%%", 100*i/128))
		}
		row, err := l.ask("READ " + strconv.Itoa(i))
		if err != nil {
			return nil, err
		}
		if len(row) != 512 {
			return nil, errors.New("Unexpected save response length")
		}
		if _, err = hex.Decode(data[i*256:], []byte(row)); err != nil {
			return nil, errors.New("Invalid USB save data")
		}
	}
	after, err := l.check()
	if err != nil {
		return nil, err
	}
	if after != m || crc32.ChecksumIEEE(data) != m.Checksum {
		return nil, errors.New("Save changed during transfer or checksum failed. Save in-game and retry")
	}
	return data, nil
}

func (l *link) inspect(b Board, report Progress) (metadata, []byte, error) {
	found, err := l.identify(b.endpoint)
	if err != nil {
		return metadata{}, nil, err
	}
	if !found.Ready() || found != b {
		return metadata{}, nil, errors.New("Device or save changed. Wait for saving to finish and reconnect")
	}
	report("Checking installed game…")
	m, err := l.check()
	if err != nil {
		return m, nil, err
	}
	if m.Seq != b.Seq || m.GameID != b.Game.ID {
		return m, nil, errors.New("Installed game or save changed")
	}
	data, err := l.readSave(m, report)
	if err == nil && data != nil && !b.Game.Valid(data) {
		err = errors.New("Device save failed validation")
	}
	return m, data, err
}
