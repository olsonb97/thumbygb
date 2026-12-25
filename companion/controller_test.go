package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/olsonb97/thumbygb/companion/internal/device"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

type fakeClient struct {
	board    device.Board
	download string
	upload   []byte
	recovery string
	image    *device.Image
}

func (c *fakeClient) Find(*device.Board) (*device.Board, error) { b := c.board; return &b, nil }
func (c *fakeClient) Download(_ device.Board, path string, _ os.FileInfo, report device.Progress) error {
	c.download = path
	report("Reading save")
	return nil
}
func (c *fakeClient) Upload(_ device.Board, save []byte, dir string, report device.Progress) error {
	c.upload, c.recovery = save, dir
	report("Uploaded")
	return nil
}
func (c *fakeClient) Flash(_ device.Board, im *device.Image, dir string, report device.Progress) error {
	c.image, c.recovery = im, dir
	report("Verified")
	return nil
}

type dialogs struct {
	open, save, choice, question, dir string
	events                            int
}

func setup(t *testing.T) (*App, *fakeClient, *dialogs) {
	t.Helper()
	c := &fakeClient{board: device.Board{Serial: "0123456789ABCDEF", Game: device.Profiles[0], Seq: 1}}
	c.board.Name = "COM5"
	d := &dialogs{dir: t.TempDir(), choice: "No"}
	a := newApp()
	a.startup(context.Background())
	a.client = c
	a.ui = desktop{
		open:     func(context.Context, wr.OpenDialogOptions) (string, error) { return d.open, nil },
		save:     func(context.Context, wr.SaveDialogOptions) (string, error) { return d.save, nil },
		recovery: func() (string, error) { return d.dir, nil },
		emit:     func(context.Context, string, ...interface{}) { d.events++ },
		message: func(_ context.Context, o wr.MessageDialogOptions) (string, error) {
			if o.DefaultButton != "No" || o.CancelButton != "No" {
				t.Fatal("unsafe confirmation defaults")
			}
			if !a.beforeClose(a.ctx) {
				t.Fatal("active dialog not protected")
			}
			if _, err := a.Poll(); !errors.Is(err, errBusy) {
				t.Fatal("poll overlapped a dialog")
			}
			d.question = o.Message
			return d.choice, nil
		},
	}
	return a, c, d
}

func TestTargetChangeWhilePolling(t *testing.T) {
	a, c, d := setup(t)
	state, err := a.Poll()
	if err != nil || !state.Ready || !state.CanDownload || !state.Connected {
		t.Fatal(state, err)
	}
	stable, _ := a.Poll()
	if stable.Revision != state.Revision {
		t.Fatal("stable device invalidated selection")
	}
	c.board.Serial = "1111111111111111"
	changed, _ := a.Poll()
	if changed.Revision == state.Revision {
		t.Fatal("different board reused revision")
	}
	if _, err := a.Upload(state.Revision); !errors.Is(err, errDeviceChanged) {
		t.Fatal(err)
	}
	if _, err := a.Flash(state.Revision, testSettings(100, false)); !errors.Is(err, errDeviceChanged) {
		t.Fatal(err)
	}
	if _, err := a.Download(state.Revision); !errors.Is(err, errDeviceChanged) {
		t.Fatal(err)
	}
	if d.events > 0 {
		t.Fatal("stale click started a transfer")
	}
	c.board.Dirty = true
	saving, _ := a.Poll()
	if saving.Ready || saving.CanDownload || saving.Connected {
		t.Fatal(saving)
	}
	c.board.Stopped = true
	stopped, _ := a.Poll()
	if !stopped.CanDownload || stopped.Ready || stopped.Connected {
		t.Fatal(stopped)
	}
	c.board.Game = nil
	c.board.Stopped, c.board.Dirty, c.board.Stock = false, false, true
	stock, _ := a.Poll()
	if !stock.Connected || stock.Ready || stock.CanDownload {
		t.Fatal(stock)
	}
}

func TestSaveDialogsWithoutROM(t *testing.T) {
	a, c, d := setup(t)
	state, _ := a.Poll()
	rev := state.Revision
	d.save = filepath.Join(d.dir, "save")
	if _, err := a.Download(rev); err != nil || c.download != d.save+".sav" {
		t.Fatal(err, c.download)
	}
	d.save = filepath.Join(d.dir, "file.GBC")
	if err := os.WriteFile(d.save, []byte("game"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Download(rev); err == nil {
		t.Fatal("would overwrite ROM")
	}
	d.save = filepath.Join(d.dir, "recovery.UF2")
	if _, err := a.Download(rev); err == nil || c.download != filepath.Join(d.dir, "save.sav") {
		t.Fatal("would create a save with a firmware extension")
	}
	d.open = filepath.Join(d.dir, "save.sav")
	save := make([]byte, device.SaveSize)
	save[0x2598] = 80
	save[0x3523] = 175
	if err := os.WriteFile(d.open, save, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Upload(rev); err != nil || c.upload != nil || !strings.Contains(d.question, d.dir) {
		t.Fatal(err, d.question)
	}
	d.choice = "Yes"
	if msg, err := a.Upload(rev); err != nil || msg != "Uploaded" || !bytes.Equal(c.upload, save) || c.recovery != d.dir || d.events != 2 {
		t.Fatal(err, msg)
	}
	if _, err := a.Upload(rev); err == nil {
		t.Fatal("could upload twice without rediscovery")
	}
}

func testSettings(zoom int, sound bool) device.Settings {
	return device.Settings{
		Firmware: device.FirmwareSettings{Sound: sound},
		Profile:  map[string]int{"overworldZoom": zoom},
	}
}

func TestROMAndConfirmation(t *testing.T) {
	a, c, d := setup(t)
	if len(a.Games()) == 0 {
		t.Fatal("no games")
	}
	state, _ := a.Poll()
	if _, err := a.Choose(-1, false); err == nil {
		t.Fatal("invalid index")
	}
	d.open = filepath.Join(d.dir, "wrong.gb")
	if err := os.WriteFile(d.open, make([]byte, device.Profiles[0].Size), 0600); err != nil {
		t.Fatal(err)
	}
	a.game, a.path = device.Profiles[0], "previous.gb"
	choice, err := a.Choose(0, true)
	if err != nil || choice.Name != "wrong.gb" || choice.Problem == "" || a.game != nil || a.path != "" {
		t.Fatal("invalid ROM must show its filename and clear the previous selection", choice, err)
	}
	if _, err := a.Flash(state.Revision, testSettings(100, false)); err == nil || c.image != nil {
		t.Fatal("rejected ROM enabled flashing")
	}
	// A private test profile never enters the production list.
	game := *device.Profiles[0]
	game.Digest = fmt.Sprintf("%x", sha256.Sum256(make([]byte, game.Size)))
	a.game, a.path = &game, d.open
	c.board.Game = &game
	state, _ = a.Poll()
	if _, err := a.Flash(state.Revision, testSettings(110, true)); err == nil {
		t.Fatal("zoom out of range")
	}
	if _, err := a.Flash(state.Revision, testSettings(50, true)); err != nil || c.image != nil {
		t.Fatal("cancelled flash", err)
	}
	d.choice = "Yes"
	if err := os.WriteFile(a.path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Flash(state.Revision, testSettings(50, true)); err == nil || c.image != nil {
		t.Fatal("stale cartridge accepted")
	}
	if err := os.WriteFile(a.path, make([]byte, game.Size), 0600); err != nil {
		t.Fatal(err)
	}
	if msg, err := a.Flash(state.Revision, testSettings(50, true)); err != nil || msg != "Verified" || c.image == nil || c.image.Options != 0x505 {
		t.Fatal(msg, err)
	}
}

func TestPackagedAssets(t *testing.T) {
	if err := device.CheckFirmwareBundle(firmwareBundle()); err != nil {
		t.Fatal(err)
	}
	files, err := frontend.ReadDir("frontend/dist")
	if err != nil || len(files) != 3 {
		t.Fatal(files, err)
	}
	for _, name := range []string{"index.html", "app.js", "style.css"} {
		if b, err := frontend.ReadFile("frontend/dist/" + name); err != nil || len(b) == 0 {
			t.Fatal(name, err)
		}
	}
}
