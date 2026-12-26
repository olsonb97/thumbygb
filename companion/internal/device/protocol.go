package device

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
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
	Other           bool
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
		pid := strings.ToUpper(p.PID)
		if pid != "0003" && pid != "000F" {
			result = append(result, endpoint{
				Name: p.Name, USBSerial: p.SerialNumber, Stock: pid == "0005",
				Other: pid != "0005" && pid != "000A",
			})
		}
	}
	return result, nil
}

func openPort(name string) (port, error) {
	p, err := serial.Open(name, &serial.Mode{BaudRate: 115200, DataBits: 8, InitialStatusBits: &serial.ModemOutputBits{DTR: true}})
	if err != nil {
		return nil, fmt.Errorf("cannot open %s. Check permissions and close other serial apps. %w", name, err)
	}
	if err = p.SetReadTimeout(3 * time.Second); err == nil {
		err = p.ResetInputBuffer()
	}
	if err != nil {
		p.Close()
		return nil, err
	}
	return &timedPort{serialPort: p, timeout: 2500 * time.Millisecond}, nil
}

type serialPort interface {
	port
	ResetOutputBuffer() error
}

// go-serial's read timeout leaves writes unbounded. If a driver stops
// accepting commands, quarantine that handle until the write returns.
// In particular, never close/reuse a Windows handle during overlapped I/O.
type timedPort struct {
	serialPort
	timeout time.Duration
	expired bool
}

func (p *timedPort) Write(data []byte) (int, error) {
	if p.expired {
		return 0, os.ErrClosed
	}
	type result struct {
		n   int
		err error
	}
	done := make(chan result, 1)
	// Keep the driver's buffer independent of the caller on a timeout.
	b := bytes.Clone(data)
	go func() {
		n, err := p.serialPort.Write(b)
		done <- result{n, err}
	}()
	timer := time.NewTimer(p.timeout)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.n, r.err
	case <-timer.C:
		p.expired = true
		go func() {
			_ = p.serialPort.ResetOutputBuffer()
			<-done
			_ = p.serialPort.Close()
		}()
		return 0, fmt.Errorf("writing USB command: %w", os.ErrDeadlineExceeded)
	}
}

func (p *timedPort) Close() error {
	if p.expired {
		return nil
	}
	return p.serialPort.Close()
}

// go-serial reports a read timeout as (0, nil). Convert it before buffering.
type timedReader struct {
	io.Reader
	deadline time.Time
}

func (r *timedReader) Read(p []byte) (int, error) {
	if !r.deadline.IsZero() && time.Now().After(r.deadline) {
		return 0, os.ErrDeadlineExceeded
	}
	n, err := r.Reader.Read(p)
	if n == 0 && err == nil {
		err = errors.New("no response from Thumby before timeout")
	}
	return n, err
}

type link struct {
	port
	in     *bufio.Reader
	reader *timedReader
}

func connect(p port) *link {
	r := &timedReader{Reader: p}
	return &link{p, bufio.NewReaderSize(r, 16384), r}
}
func (l *link) send(cmd string) error {
	n, err := io.WriteString(l.port, cmd)
	if err == nil && n != len(cmd) {
		return io.ErrShortWrite
	}
	// A trickle of partial responses must not reset the timeout forever.
	l.reader.deadline = time.Now().Add(6 * time.Second)
	return err
}
func (l *link) until(delim byte) (string, error) {
	b, err := l.in.ReadSlice(delim)
	if err != nil {
		return "", fmt.Errorf("reading USB response: %w", err)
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
	StockConfirmed bool
	readerUntil    time.Time
	Serial         string
	Game           *Profile
	Seq            uint32
	Dirty, Stopped bool
	Dump           bool
	guardBoot      bool
	reportsGame    bool
	Boot           volume
}

func (b Board) BackupReader() bool { return !b.readerUntil.IsZero() }
func (b Board) CanBackup() bool    { return !b.Dirty && (b.Stock || b.Serial != "" || b.Boot.Root != "") }
func (b Board) Ready() bool        { return !b.Stock && b.Game != nil && !b.Dirty && !b.Stopped }
func (b Board) HasSave() bool      { return b.Seq != 0 }

// A halted firmware still serves READ for the last committed slot.
// It may never clear dirty after a failed in-game save.
func (b Board) CanDownload() bool {
	return !b.Stock && b.Game != nil && b.HasSave() && (b.Stopped || !b.Dirty)
}

type metadata struct{ Firmware, GameID, Seq, Options, Checksum uint32 }

func number(s string, base int) (uint32, error) {
	if base == 16 && len(s) != 8 {
		return 0, errors.New("invalid device identifier or checksum")
	}
	value, err := strconv.ParseUint(s, base, 32)
	if err != nil {
		return 0, errors.New("malformed device response")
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
		return metadata{}, errors.New("device check failed")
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
	if m.Seq == 0 && m.Checksum != 0 {
		return metadata{}, errors.New("inconsistent save status from Thumby")
	}
	return m, nil
}

func (l *link) identify(ep endpoint) (Board, error) {
	return l.identifyPoll(ep, nil)
}

var errBackupReader = errors.New("temporary backup reader")

func (l *link) identifyPoll(ep endpoint, previous *Board) (Board, error) {
	b := Board{endpoint: ep}
	s, err := l.ask("?")
	if err != nil {
		return b, err
	}
	if s == "THGB-BACKUP1" {
		return b, errBackupReader
	}
	f := strings.Fields(s)
	if len(f) < 5 || f[0] != "THGB1" || len(f[1]) != 16 {
		return b, errors.New("unexpected USB device")
	}
	if _, err = hex.DecodeString(f[1]); err != nil {
		return b, errors.New("invalid board ID")
	}
	b.Serial = strings.ToUpper(f[1])
	kv := make(map[string]string)
	for _, field := range f[2:] {
		k, v, ok := strings.Cut(field, "=")
		if _, exists := kv[k]; exists || !ok || v == "" {
			return b, errors.New("malformed device status")
		}
		kv[k] = v
	}
	for _, k := range []string{"dirty", "stopped", "dump", "guard"} {
		if _, present := kv[k]; !present && (k == "dump" || k == "guard") {
			continue
		}
		if kv[k] != "0" && kv[k] != "1" {
			return b, errors.New("unknown device status")
		}
	}
	b.Dirty = kv["dirty"] == "1"
	b.Stopped = kv["stopped"] == "1"
	b.Dump = kv["dump"] == "1"
	b.guardBoot = kv["guard"] == "1"
	b.Seq, err = number(kv["seq"], 10)
	if err != nil {
		return b, err
	}
	var id uint32
	if game, ok := kv["game"]; ok {
		b.reportsGame = true
		id, err = number(game, 16)
		if err != nil {
			return b, err
		}
	} else if previous != nil && !previous.reportsGame && previous.endpoint == ep && previous.Serial == b.Serial && previous.Game != nil {
		// Legacy status lacks the game ID. Avoid pausing gameplay to CRC the
		// full cartridge each poll. Transfer sessions never use this cache.
		b.Game = previous.Game
		return b, nil
	} else {
		// Older builds report the cartridge ID only through CHECK.
		m, e := l.check()
		if e != nil {
			return b, e
		}
		id = m.GameID
	}
	b.Game = ProfileByID(id)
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
			return nil, errors.New("unexpected save response length")
		}
		if _, err = hex.Decode(data[i*256:], []byte(row)); err != nil {
			return nil, errors.New("invalid USB save data")
		}
	}
	after, err := l.check()
	if err != nil {
		return nil, err
	}
	if after != m || crc32.ChecksumIEEE(data) != m.Checksum {
		return nil, errors.New("save changed during transfer or checksum failed. Save in-game and retry")
	}
	return data, nil
}

func (l *link) inspect(b Board, report Progress) (metadata, []byte, error) {
	found, err := l.identify(b.endpoint)
	if err != nil {
		return metadata{}, nil, err
	}
	if found != b || (!found.Ready() && !found.CanDownload()) {
		return metadata{}, nil, errors.New("device or save changed. Wait for saving to finish and reconnect")
	}
	report("Checking installed game…")
	m, err := l.check()
	if err != nil {
		return m, nil, err
	}
	if m.Seq != b.Seq || m.GameID != b.Game.ID {
		return m, nil, errors.New("installed game or save changed")
	}
	data, err := l.readSave(m, report)
	if err == nil && data != nil && !b.Game.Valid(data) {
		err = errors.New("device save failed validation")
	}
	if err == nil {
		err = l.confirmBoard(b)
	}
	return m, data, err
}

// CHECK describes flash. Only the status command reports pending saves,
// a stopped emulator and the identity of the board using this port.
func (l *link) confirmBoard(expected Board) error {
	got, err := l.identify(expected.endpoint)
	if err != nil {
		return err
	}
	if got != expected {
		return errors.New("device or save status changed. Check the Thumby and retry")
	}
	return nil
}
