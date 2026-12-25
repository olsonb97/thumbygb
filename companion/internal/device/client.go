package device

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"time"
)

// The desktop serializes operations. Tests replace these four hardware boundaries.
type Client struct {
	ports  func() ([]endpoint, error)
	open   func(string) (port, error)
	drives func() ([]volume, error)
	sleep  func(time.Duration)
}

func New() *Client { return &Client{endpoints, openPort, bootDrives, time.Sleep} }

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
		return nil, errors.New("Connect only one compatible board at a time")
	}
}

func (c *Client) Find() (*Board, error) {
	ep, err := c.single()
	if err != nil || ep == nil {
		return nil, err
	}
	if ep.Stock {
		return &Board{endpoint: *ep}, nil
	}
	p, err := c.open(ep.Name)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	b, err := connect(p).identify(*ep)
	if err != nil {
		return nil, err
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
		return nil, errors.New("Device changed or disconnected. Reconnect and try again")
	}
	p, err := c.open(ep.Name)
	if err != nil {
		return nil, err
	}
	return connect(p), nil
}

func (c *Client) Download(b Board, path string, replace bool, report Progress) error {
	if !b.Ready() || !b.HasSave() {
		return errors.New("No save available to download")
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
		return errors.New("Invalid save")
	}
	return writeFile(path, save, replace)
}

// A transfer is either an install/update or a save-only upload.
type transfer struct {
	image    *Image
	upload   []byte
	recovery string
}

func (c *Client) Flash(b Board, im *Image, recovery string, report Progress) error {
	if im == nil || len(im.Data) != GameEnd || im.Game == nil {
		return errors.New("Missing cartridge")
	}
	return c.transfer(b, transfer{image: im, recovery: recovery}, report)
}
func (c *Client) Upload(b Board, save []byte, report Progress) error {
	if !b.Ready() || !b.Game.Valid(save) {
		return errors.New("Invalid save or device not ready")
	}
	return c.transfer(b, transfer{upload: save}, report)
}

func (c *Client) transfer(b Board, t transfer, report Progress) error {
	if !b.Stock && !b.Ready() {
		return errors.New("Wait for the device to finish saving")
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
	if b.Stock {
		if t.recovery == "" {
			return errors.New("Missing recovery folder")
		}
		b.Serial, err = l.preserveStock(t.recovery, report, c.sleep)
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
	}
	if err != nil {
		return err
	}
	if err = c.noDrive(); err != nil {
		return err
	}
	report("Waiting for the Thumby boot drive…")
	if b.Stock {
		err = l.send("machine.bootloader()\x04")
	} else {
		last, e := l.check()
		if e != nil {
			return e
		}
		if last != before {
			return errors.New("The save changed. Save in-game and retry")
		}
		reply, e := l.ask("BOOT")
		if e != nil {
			return e
		}
		if reply != "BOOT" {
			return errors.New("Boot request declined. Wait for saving to finish")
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
	if err = c.verify(b.Serial, want, save, report); err != nil {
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

func (c *Client) verify(id string, want metadata, save []byte, report Progress) error {
	c.sleep(1600 * time.Millisecond)
	for i := 0; i < 60; i++ {
		c.sleep(350 * time.Millisecond)
		ep, err := c.single()
		if err != nil || ep == nil || ep.Stock {
			continue
		}
		p, err := c.open(ep.Name)
		if err != nil {
			continue
		}
		l := connect(p)
		b, err := l.identify(*ep)
		if err != nil || b.Serial != id {
			l.Close()
			continue
		}
		defer l.Close()
		if !b.Ready() || b.Game.ID != want.GameID {
			return errors.New("Device not ready after restart. Check the Thumby")
		}
		m, err := l.check()
		if err != nil {
			return err
		}
		if m.Firmware != want.Firmware || m.GameID != want.GameID || m.Options != want.Options || m.Seq != b.Seq {
			return fmt.Errorf("Firmware verification failed for board %s", id)
		}
		check, err := l.readSave(m, report)
		if err != nil {
			return err
		}
		if !bytes.Equal(check, save) {
			return errors.New("Save verification failed. Check the Thumby")
		}
		return nil
	}
	return errors.New("Could not verify the original Thumby after restart. Check the device before retrying")
}
