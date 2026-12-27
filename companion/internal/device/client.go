package device

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"time"
)

// The desktop serializes operations. Tests replace these four hardware boundaries.
type Client struct {
	ports          func() ([]endpoint, error)
	open           func(string) (port, error)
	drives         func() ([]volume, error)
	sleep          func(time.Duration)
	bundle         fs.FS
	confirmedStock string
}

func New(bundle fs.FS) *Client {
	return &Client{ports: endpoints, open: openPort, drives: bootDrives, sleep: time.Sleep, bundle: bundle}
}

func (c *Client) single() (*endpoint, error) {
	candidates, err := c.ports()
	if err != nil {
		return nil, err
	}
	switch len(candidates) {
	case 0:
		return nil, nil
	case 1:
		return &candidates[0], nil
	default:
		return nil, errors.New("connect only one compatible board at a time")
	}
}

func (c *Client) Find(previous *Board) (*Board, error) {
	ep, err := c.single()
	if ep == nil || !ep.Stock || ep.USBSerial != c.confirmedStock {
		c.confirmedStock = ""
	}
	if err != nil {
		return nil, err
	}
	if ep == nil {
		drives, err := c.drives()
		if err != nil {
			return nil, err
		}
		switch len(drives) {
		case 0:
			return nil, nil
		case 1:
			return &Board{Boot: drives[0]}, nil
		default:
			return nil, errors.New("connect only one RP2040 boot drive at a time")
		}
	}
	if ep.Stock || ep.Other {
		return &Board{endpoint: *ep, StockConfirmed: c.confirmedStock != ""}, nil
	}
	// A probe restarts the 15-second exit timer on older RAM readers.
	if previous != nil && previous.endpoint == *ep && time.Now().Before(previous.readerUntil) {
		return previous, nil
	}
	p, err := c.open(ep.Name)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	b, err := connect(p).identifyPoll(*ep, previous)
	if errors.Is(err, errBackupReader) {
		b.readerUntil = time.Now().Add(20 * time.Second)
		return &b, nil
	}
	if err != nil {
		// Other Pico SDK apps can use the same USB product ID.
		return &Board{endpoint: *ep}, nil
	}
	return &b, nil
}

// Re-enumerate after file pickers and confirmations. A reused port name
// alone does not establish identity. The protocol checks the board again.
func (c *Client) session(b Board) (*link, error) {
	ep, err := c.single()
	if err != nil {
		return nil, err
	}
	if ep == nil || *ep != b.endpoint {
		return nil, errors.New("device changed or disconnected. Reconnect and try again")
	}
	p, err := c.open(ep.Name)
	if err != nil {
		return nil, err
	}
	return connect(p), nil
}

func (c *Client) Download(b Board, path string, previous *SaveSnapshot, report Progress) error {
	if !b.CanDownload() {
		return errors.New("no save available to download")
	}
	l, err := c.session(b)
	if err != nil {
		return err
	}
	defer l.Close()
	_, save, err := l.inspect(b, report)
	if err != nil {
		return err
	}
	if !b.Game.Valid(save) {
		return errors.New("invalid save")
	}
	return writeFile(path, save, previous)
}

// SaveBackupPicker is called only when the installed save would change.
// Returning an empty path cancels the transfer before the device reboots.
type SaveBackupPicker func() (string, error)

var ErrBackupCanceled = errors.New("backup canceled")

type transfer struct {
	image      *Image
	upload     []byte
	saveBackup SaveBackupPicker
}

func (c *Client) Flash(b Board, im *Image, saveBackup SaveBackupPicker, report Progress) error {
	if !im.validMetadata() {
		return errors.New("game image does not match a supported profile")
	}
	return c.transfer(b, transfer{image: im, saveBackup: saveBackup}, report)
}

func (c *Client) Upload(b Board, save []byte, chooseBackup SaveBackupPicker, report Progress) error {
	if !b.Ready() || len(save) != SaveSize || !b.Game.Valid(save) {
		return errors.New("invalid save or device not ready")
	}
	return c.transfer(b, transfer{upload: save, saveBackup: chooseBackup}, report)
}

func (c *Client) transfer(b Board, t transfer, report Progress) (result error) {
	if !b.Stock && !b.Ready() {
		return errors.New("wait for the device to finish saving")
	}
	if err := c.noDrive(); err != nil {
		return err
	}
	l, err := c.session(b)
	if err != nil {
		return err
	}
	defer func() {
		if l != nil {
			l.Close()
		}
	}()
	var before metadata
	var current []byte
	stockConsole := false
	if b.Stock {
		b.Serial, err = l.identifyStock(b.USBSerial, c.sleep)
		stockConsole = err == nil
		defer func() {
			if stockConsole {
				result = errors.Join(result, l.restartStock())
			}
		}()
	} else {
		before, current, err = l.inspect(b, report)
	}
	if err != nil {
		return err
	}
	want := before
	var payload, save []byte
	if t.image != nil {
		payload, save, err = t.image.plan(b.Game, current)
		want.Firmware = crc32.ChecksumIEEE(t.image.Data)
		want.Options = t.image.Options
		want.GameID = t.image.Game.ID
		if !t.image.Game.SameGame(b.Game) {
			want.Seq = 0
		}
	} else {
		if bytes.Equal(current, t.upload) {
			report("The saves already match.")
			return nil
		}
		slot, e := slots(b.Game, t.upload)
		if e != nil {
			return e
		}
		payload, err = uf2(nil, slot)
		save = t.upload
		want.Seq = 1
	}
	if err != nil {
		return err
	}
	if current != nil && !bytes.Equal(current, save) {
		if t.saveBackup == nil {
			return errors.New("choose a backup file before replacing the current save")
		}
		path, err := t.saveBackup()
		if err != nil {
			return err
		}
		if path == "" {
			return ErrBackupCanceled
		}
		report("Backing up the current save…")
		if err := writeFile(path, current, nil); err != nil {
			return fmt.Errorf("could not back up the existing save. No data written to the Thumby: %w", err)
		}
	}
	if err = c.noDrive(); err != nil {
		return err
	}
	report("Waiting for the Thumby boot drive…")
	if b.Stock {
		stockConsole = false
		err = l.send("machine.bootloader()\x04")
	} else {
		last, e := l.check()
		if e != nil {
			return e
		}
		if last != before {
			return errors.New("the save changed. Save in-game and retry")
		}
		if err := l.confirmBoard(b); err != nil {
			return err
		}
		if err := l.rebootToBootloader(b); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	l.Close()
	l = nil
	writeErr := c.writeUF2(payload, report)
	var flush *flushError
	if writeErr != nil && !errors.As(writeErr, &flush) {
		return writeErr
	}
	report("Verifying firmware and save after restart…")
	if err = c.verify(b.Serial, want, save, nil, report); err != nil {
		return errors.Join(err, writeErr)
	}
	switch {
	case t.image == nil:
		report("Save uploaded and verified.")
	case save != nil:
		report("Installed and verified. Your save is on the Thumby.")
	default:
		report("Installed and verified. Ready for a new game.")
	}
	return nil
}

func (l *link) rebootToBootloader(b Board) error {
	cmd := "BOOT"
	if b.guardBoot {
		cmd = fmt.Sprintf("BOOT %d", b.Seq)
	}
	reply, err := l.ask(cmd)
	if err != nil {
		return err
	}
	if reply != "BOOT" {
		return errors.New("the save changed or is still being written. Check the Thumby and retry")
	}
	return nil
}

func (c *Client) verify(id string, want metadata, save, restoredFlash []byte, report Progress) error {
	c.sleep(1600 * time.Millisecond)
	deadline := time.Now().Add(25 * time.Second)
	for i := 0; i < 60 && time.Now().Before(deadline); i++ {
		c.sleep(350 * time.Millisecond)
		ep, err := c.single()
		if err != nil || ep == nil || ep.Stock || ep.Other {
			continue
		}
		p, err := c.open(ep.Name)
		if err != nil {
			continue
		}
		l := connect(p)
		b, err := l.identify(*ep)
		if err != nil || id != "" && b.Serial != id {
			l.Close()
			continue
		}
		defer l.Close()
		if !b.Ready() || b.Game.ID != want.GameID {
			return errors.New("device not ready after restart. Check the Thumby")
		}
		m, err := l.check()
		if err != nil {
			return err
		}
		if m.Firmware != want.Firmware || m.GameID != want.GameID || m.Options != want.Options {
			return fmt.Errorf("firmware verification failed for board %s", b.Serial)
		}
		if m.Seq != b.Seq || m.Seq != want.Seq {
			return errors.New("unexpected save generation after restart. Check the Thumby")
		}
		// CHECK covers only the program and active save. A full restore
		// also writes the fallback slot and the rest of flash.
		if restoredFlash != nil && b.Dump {
			if m.Checksum != crc32.ChecksumIEEE(save) {
				return errors.New("the Thumby did not load the expected save after restore")
			}
			actual, err := l.readFlash(report)
			if err != nil {
				return err
			}
			if !bytes.Equal(actual, restoredFlash) {
				return errors.New("restored flash does not match the backup. Keep the backup and check the Thumby")
			}
			return l.confirmBoard(b)
		}
		check, err := l.readSave(m, report)
		if err != nil {
			return err
		}
		if !bytes.Equal(check, save) {
			return errors.New("save verification failed. Check the Thumby")
		}
		return l.confirmBoard(b)
	}
	return errors.New("could not verify the original Thumby after restart. Check the device before retrying")
}
