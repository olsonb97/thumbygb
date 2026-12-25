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
	backup   string
	image    *device.Image
}

func (c *fakeClient) Find(*device.Board) (*device.Board, error) { b := c.board; return &b, nil }
func (c *fakeClient) Download(_ device.Board, path string, _ os.FileInfo, report device.Progress) error {
	c.download = path
	report("Reading save")
	return nil
}
func (c *fakeClient) Upload(_ device.Board, save []byte, pick device.SaveBackupPicker, report device.Progress) error {
	if pick != nil {
		path, err := pick()
		if err != nil {
			return err
		}
		if path == "" {
			return device.ErrBackupCanceled
		}
		c.backup = path
	}
	c.upload = save
	report("Uploaded")
	return nil
}
func (c *fakeClient) Flash(_ device.Board, im *device.Image, backups device.FlashBackups, report device.Progress) error {
	c.image, c.backup = im, backups.StockPath
	report("Verified")
	return nil
}

type dialogs struct {
	open, save, choice, question, dir string
	events, picks                     int
	lastPicker                        wr.SaveDialogOptions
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
		open: func(context.Context, wr.OpenDialogOptions) (string, error) { return d.open, nil },
		save: func(_ context.Context, options wr.SaveDialogOptions) (string, error) {
			d.picks++
			d.lastPicker = options
			return d.save, nil
		},
		emit: func(context.Context, string, ...interface{}) { d.events++ },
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
	if _, err := a.Flash(state.Revision, testSettings(100, false), false); !errors.Is(err, errDeviceChanged) {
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
	if _, err := a.Upload(rev); err != nil || c.upload != nil || !strings.Contains(d.question, "choose a backup file") {
		t.Fatal(err, d.question)
	}
	d.choice = "Yes"
	d.save = filepath.Join(d.dir, "old.sav")
	if msg, err := a.Upload(rev); err != nil || msg != "Uploaded" || !bytes.Equal(c.upload, save) || c.backup != d.save || d.lastPicker.Title != "Back up the current save" || d.events != 2 {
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
	if _, err := a.Flash(state.Revision, testSettings(100, false), false); err == nil || c.image != nil {
		t.Fatal("rejected ROM enabled flashing")
	}
	// A private test profile never enters the production list.
	game := *device.Profiles[0]
	game.Digest = fmt.Sprintf("%x", sha256.Sum256(make([]byte, game.Size)))
	a.game, a.path = &game, d.open
	c.board.Game = &game
	state, _ = a.Poll()
	if _, err := a.Flash(state.Revision, testSettings(110, true), false); err == nil {
		t.Fatal("zoom out of range")
	}
	if _, err := a.Flash(state.Revision, testSettings(50, true), false); err != nil || c.image != nil {
		t.Fatal("cancelled flash", err)
	}
	d.choice = "Yes"
	if err := os.WriteFile(a.path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Flash(state.Revision, testSettings(50, true), false); err == nil || c.image != nil {
		t.Fatal("stale cartridge accepted")
	}
	if err := os.WriteFile(a.path, make([]byte, game.Size), 0600); err != nil {
		t.Fatal(err)
	}
	if msg, err := a.Flash(state.Revision, testSettings(50, true), false); err != nil || msg != "Verified" || c.image == nil || c.image.Options != 0x505 {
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

func TestStockBackupPickerOnlyRunsForConfirmedBackup(t *testing.T) {
	for _, test := range []struct {
		name, confirm, filename string
		backup, flashed         bool
		picks                   int
	}{
		{"declined flash", "No", "restore", true, false, 0},
		{"canceled file picker", "Yes", "", true, false, 1},
		{"backup selected", "Yes", "restore", true, true, 1},
		{"skip backup", "Yes", "", false, true, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, c, d := setup(t)
			c.board.Stock = true
			c.board.Game, c.board.Seq = nil, 0
			state, err := a.Poll()
			if err != nil || !state.Stock {
				t.Fatal(state, err)
			}
			game := *device.Profiles[0]
			rom := make([]byte, game.Size)
			game.Digest = fmt.Sprintf("%x", sha256.Sum256(rom))
			a.game, a.path = &game, filepath.Join(d.dir, "game.gb")
			if err := os.WriteFile(a.path, rom, 0600); err != nil {
				t.Fatal(err)
			}
			d.choice = test.confirm
			if test.filename != "" {
				d.save = filepath.Join(d.dir, test.filename)
			}
			_, err = a.Flash(state.Revision, testSettings(100, false), test.backup)
			if err != nil || (c.image != nil) != test.flashed || d.picks != test.picks {
				t.Fatal(err, c.image != nil, d.picks)
			}
			if test.flashed && test.backup && (c.backup != d.save+".uf2" || !strings.HasSuffix(d.lastPicker.DefaultFilename, ".uf2")) {
				t.Fatal("invalid backup file or suggested name", c.backup, d.lastPicker)
			}
			if test.flashed && !test.backup && (c.backup != "" || !strings.Contains(d.question, "erases the original firmware and files")) {
				t.Fatal("unexpected skip backup handling", c.backup, d.question)
			}
		})
	}
}
