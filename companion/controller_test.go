package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/olsonb97/thumbygb/companion/internal/device"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

var yellowFixture = device.ProfileByID(0x7d527d62)

type fakeClient struct {
	board    device.Board
	download string
	upload   []byte
	backup   string
	image    *device.Image
}

func (c *fakeClient) Find(*device.Board) (*device.Board, error) { b := c.board; return &b, nil }
func (c *fakeClient) Download(_ device.Board, path string, _ *device.SaveSnapshot, report device.Progress) error {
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
func (c *fakeClient) Flash(_ device.Board, im *device.Image, _ device.SaveBackupPicker, report device.Progress) error {
	c.image = im
	report("Verified")
	return nil
}

func (c *fakeClient) BackupFirmware(_ device.Board, path string, report device.Progress) error {
	c.backup = path
	report("Stock firmware backup saved.")
	return nil
}

func (c *fakeClient) RestoreFirmware(_ device.Board, _ *device.FirmwareBackup, _ device.Progress) error {
	return errors.New("unexpected restore")
}

type dialogs struct {
	open, save, choice, question, dir string
	events, picks                     int
	lastPicker                        wr.SaveDialogOptions
}

func setup(t *testing.T) (*App, *fakeClient, *dialogs) {
	t.Helper()
	c := &fakeClient{board: device.Board{Serial: "0123456789ABCDEF", Game: yellowFixture, Seq: 1}}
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
	if !stopped.CanDownload || stopped.Ready || stopped.Connected || stopped.CanBackup || stopped.CanRestore {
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
	d.save = filepath.Join(d.dir, "notes.txt")
	if _, err := a.Download(rev); err == nil || c.download != filepath.Join(d.dir, "save.sav") {
		t.Fatal("accepted a non-save download destination")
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
	d.open = filepath.Join(d.dir, "wrong.gb")
	if err := os.WriteFile(d.open, make([]byte, yellowFixture.Size), 0600); err != nil {
		t.Fatal(err)
	}
	a.game, a.path = yellowFixture, "previous.gb"
	choice, err := a.Choose()
	if err != nil || choice.Name != "wrong.gb" || choice.Problem == "" || a.game != nil || a.path != "" {
		t.Fatal("invalid ROM must show its filename and clear the previous selection", choice, err)
	}
	if _, err := a.Flash(state.Revision, testSettings(100, false)); err == nil || c.image != nil {
		t.Fatal("rejected ROM enabled flashing")
	}
	game := *yellowFixture
	game.Digest = fmt.Sprintf("%x", sha256.Sum256(make([]byte, game.Size)))
	func() {
		profiles := device.Profiles
		defer func() { device.Profiles = profiles }()
		device.Profiles = []*device.Profile{&game}
		if choice, err := a.Choose(); err != nil || choice.Problem == "" || choice.GameID != nil {
			t.Fatal("accepted a catalog entry with the wrong cartridge CRC", choice, err)
		}
		game.ID = crc32.ChecksumIEEE(make([]byte, game.Size))
		choice, err := a.Choose()
		if err != nil || choice.GameID == nil || *choice.GameID != game.ID || a.game != &game || a.path != d.open {
			t.Fatal("ROM did not select its profile", choice, err)
		}
	}()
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
	if _, err := a.Flash(state.Revision, testSettings(50, true)); err == nil || c.image != nil || a.game != nil || a.path != "" {
		t.Fatal("stale cartridge accepted")
	}
	if err := os.WriteFile(d.open, make([]byte, game.Size), 0600); err != nil {
		t.Fatal(err)
	}
	a.game, a.path = &game, d.open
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

func TestStockBackupIsSeparateFromFlashing(t *testing.T) {
	a, c, d := setup(t)
	c.board.Stock = true
	c.board.Game, c.board.Seq = nil, 0
	stock, err := a.Poll()
	if err != nil || stock.Device != "MicroPython" || stock.Firmware == "stock" || !stock.CanBackup {
		t.Fatal(stock, err)
	}
	c.board.StockConfirmed = true
	stock, err = a.Poll()
	if err != nil || stock.Firmware != "stock" || stock.Device != "Stock Firmware" || !stock.CanBackup {
		t.Fatal(stock, err)
	}
	d.choice = "Yes"
	if result, err := a.BackupFirmware(stock.Revision); err != nil || result != "" || d.picks != 1 || c.backup != "" {
		t.Fatal("canceled backup touched the device", err)
	}
	d.save = filepath.Join(d.dir, "restore")
	d.choice = "Yes"
	if result, err := a.BackupFirmware(stock.Revision); err != nil || result != "Saved restore.uf2." || c.backup != d.save+".uf2" ||
		!strings.HasSuffix(d.lastPicker.DefaultFilename, ".uf2") || c.image != nil {
		t.Fatal(result, err, c.backup, d.lastPicker)
	}
	stock, _ = a.Poll()
	game := *yellowFixture
	rom := make([]byte, game.Size)
	game.Digest = fmt.Sprintf("%x", sha256.Sum256(rom))
	a.game, a.path = &game, filepath.Join(d.dir, "game.gb")
	if err := os.WriteFile(a.path, rom, 0600); err != nil {
		t.Fatal(err)
	}
	d.choice = "Yes"
	if _, err := a.Flash(stock.Revision, testSettings(100, false)); err != nil || c.image == nil || d.picks != 2 {
		t.Fatal("flash unexpectedly asked for a backup file", err)
	}
}

func TestLegacyFirmwareBackupRequiresRebootConfirmation(t *testing.T) {
	a, c, d := setup(t)
	d.save = filepath.Join(d.dir, "legacy.uf2")
	state, err := a.Poll()
	if err != nil || !state.CanBackup {
		t.Fatal(state, err)
	}
	if result, err := a.BackupFirmware(state.Revision); err != nil || result != "" || c.backup != "" || d.picks != 0 || !strings.Contains(d.question, "will restart") {
		t.Fatal(result, err, c.backup, d.question)
	}
	d.choice = "Yes"
	if result, err := a.BackupFirmware(state.Revision); err != nil || result != "Saved legacy.uf2." || c.backup != d.save {
		t.Fatal(result, err, c.backup)
	}
}

func TestRestoreConfirmsBeforeOpeningPicker(t *testing.T) {
	a, _, d := setup(t)
	state, err := a.Poll()
	if err != nil || !state.CanRestore {
		t.Fatal(state, err)
	}
	opens := 0
	a.ui.open = func(context.Context, wr.OpenDialogOptions) (string, error) {
		opens++
		return "", nil
	}
	if _, err := a.RestoreFirmware(state.Revision); err != nil || opens != 0 || d.question == "" {
		t.Fatal("declining restore must skip the file picker", opens, d.question, err)
	}
	d.choice = "Yes"
	if _, err := a.RestoreFirmware(state.Revision); err != nil || opens != 1 {
		t.Fatal("confirming restore must open the file picker", opens, err)
	}
}

func TestInstalledFirmwareStatusAndBackup(t *testing.T) {
	a, c, d := setup(t)
	c.board.Dump = true
	state, err := a.Poll()
	if err != nil || state.Device != c.board.Game.Title || state.Firmware != "profile" || state.Detail != "" || !state.Online || !state.CanBackup {
		t.Fatal(state, err)
	}
	d.save = filepath.Join(d.dir, "installed.uf2")
	if result, err := a.BackupFirmware(state.Revision); err != nil || result != "Saved installed.uf2." || c.backup != d.save {
		t.Fatal(result, err, c.backup)
	}
	c.board.Game, c.board.Dump = nil, false
	c.board.Serial = ""
	state, err = a.Poll()
	if err != nil || state.Device != "Unknown firmware" || state.Firmware != "unknown" || state.CanBackup || state.Ready || state.CanDownload || !strings.Contains(state.Detail, "bootloader") {
		t.Fatal(state, err)
	}
	if _, err := a.BackupFirmware(state.Revision); err == nil || !strings.Contains(err.Error(), "RP2040 bootloader") || d.picks != 1 {
		t.Fatal("unknown firmware should give bootloader instructions", err)
	}
}
