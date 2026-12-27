package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/olsonb97/thumbygb/companion/internal/device"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Limit UI tests to the desktop and USB boundaries. Production binds only
// the App methods below, never paths or serial commands from JavaScript.
type deviceClient interface {
	Find(*device.Board) (*device.Board, error)
	Flash(device.Board, *device.Image, device.SaveBackupPicker, device.Progress) error
	BackupFirmware(device.Board, string, device.Progress) error
	RestoreFirmware(device.Board, *device.FirmwareBackup, device.Progress) error
	Upload(device.Board, []byte, device.SaveBackupPicker, device.Progress) error
	Download(device.Board, string, *device.SaveSnapshot, device.Progress) error
}

type desktop struct {
	open    func(context.Context, wr.OpenDialogOptions) (string, error)
	save    func(context.Context, wr.SaveDialogOptions) (string, error)
	message func(context.Context, wr.MessageDialogOptions) (string, error)
	emit    func(context.Context, string, ...interface{})
}

func newApp() *App {
	return &App{client: device.New(firmwareBundle()), ui: desktop{
		open: wr.OpenFileDialog, save: wr.SaveFileDialog, message: wr.MessageDialog,
		emit: wr.EventsEmit,
	}}
}

type App struct {
	ctx      context.Context
	client   deviceClient
	ui       desktop
	revision int
	// Each operation owns the selection and session until end(). Close
	// can interrupt background discovery, never a dialog or transfer.
	mu                         sync.Mutex
	closing, occupied, polling bool
	board                      *device.Board
	game                       *device.Profile
	path                       string
}

type Game struct {
	ID                      uint32
	Title, Language, Digest string
	ROMBytes                int
	Sound                   bool
	Sliders                 []device.Slider
	Changes                 []string
}
type State struct {
	Device, Firmware, Detail                         string
	Online, Connected, Ready, CanDownload, CanBackup bool
	CanRestore                                       bool
	Revision                                         int
}

func (a *App) startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()
}

func (a *App) beforeClose(context.Context) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.occupied && !a.polling {
		return true
	}
	a.closing = true
	return false
}

var errBusy = errors.New("another operation is in progress")

func (a *App) begin(polling bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ctx == nil || a.closing || a.occupied {
		return false
	}
	a.occupied, a.polling = true, polling
	return true
}

func (a *App) end() {
	a.mu.Lock()
	a.occupied, a.polling = false, false
	a.mu.Unlock()
}

func (a *App) Games() []Game {
	var games []Game
	for _, g := range device.Profiles {
		games = append(games, Game{
			ID: g.ID, Title: g.Title, Language: g.Language, Digest: g.Digest, ROMBytes: g.Size,
			Sound: g.Sound, Sliders: g.Sliders, Changes: g.Changes,
		})
	}
	return games
}

func (a *App) Poll() (State, error) {
	if !a.begin(true) {
		return State{}, errBusy
	}
	defer a.end()
	b, err := a.client.Find(a.board)
	if (a.board == nil) != (b == nil) || b != nil && a.board != nil && *a.board != *b {
		a.revision++
	}
	a.board = b
	if err != nil {
		return State{}, err
	}
	if b == nil {
		return State{Device: "Connect a powered Thumby", Revision: a.revision}, nil
	}
	state := State{
		Online: true, Connected: b.Stock || b.Ready(), Ready: b.Ready(), CanDownload: b.CanDownload(),
		CanBackup: b.CanBackup(), CanRestore: b.CanRestore(), Revision: a.revision, Device: "Unknown firmware", Firmware: "unknown",
	}
	details := []string{}
	switch {
	case b.BackupReader():
		state.Device = "Temporary backup reader"
		details = append(details, "Waiting for restart")
	case b.Stock && b.StockConfirmed:
		state.Device, state.Firmware = "Stock Firmware", "stock"
	case b.Stock:
		state.Device = "MicroPython"
		details = append(details, "Stock firmware unverified")
	case b.Game != nil:
		state.Device, state.Firmware = b.Game.Title, "profile"
	case b.Boot.Root != "":
		details = append(details, "RP2040 bootloader")
	case b.Serial == "":
		details = append(details, "Use bootloader mode to back up or restore.")
	}
	switch {
	case b.Stopped:
		details = append(details, "Stopped")
		if state.CanDownload {
			details = append(details, "Last save available")
		}
	case b.Dirty:
		details = append(details, "Saving…")
	}
	state.Detail = strings.Join(details, "  ·  ")
	return state, nil
}

type FileChoice struct {
	Name    string
	Problem string
	GameID  *uint32
}

func (a *App) Choose() (FileChoice, error) {
	if !a.begin(false) {
		return FileChoice{}, errBusy
	}
	defer a.end()
	path, err := a.ui.open(a.ctx, wr.OpenDialogOptions{
		Title:   "Choose a Game Boy ROM",
		Filters: []wr.FileFilter{{DisplayName: "Game Boy files", Pattern: "*.gb;*.gbc;*.GB;*.GBC"}},
	})
	if err != nil || path == "" {
		return FileChoice{}, err
	}
	choice := FileChoice{Name: filepath.Base(path)}
	game, err := device.IdentifyROM(path)
	if err != nil {
		a.game, a.path = nil, ""
		choice.Problem = err.Error()
		return choice, nil
	}
	choice.GameID = &game.ID
	a.game = game
	a.path = path
	return choice, nil
}

func (a *App) confirm(title, msg string) (bool, error) {
	// Wails v2's GTK message dialog passes this string as a printf format.
	if runtime.GOOS == "linux" {
		msg = strings.ReplaceAll(msg, "%", "%%")
	}
	choice, err := a.ui.message(a.ctx, wr.MessageDialogOptions{
		Type: wr.QuestionDialog, Title: title, Message: msg, Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No",
	})
	return choice == "Yes", err
}

const restart = "\n\nThe Thumby will restart. Unsaved progress will be lost. Keep USB connected."

var errDeviceChanged = errors.New("device or save changed since the last check. Review the connected Thumby and retry")

func (a *App) Flash(revision int, settings device.Settings) (string, error) {
	if !a.begin(false) {
		return "", errBusy
	}
	defer a.end()
	if revision != a.revision {
		return "", errDeviceChanged
	}
	if a.game == nil || a.board == nil || (!a.board.Stock && !a.board.Ready()) {
		return "", errors.New("connect a ready Thumby and choose a game file")
	}
	details, err := a.game.SettingsSummary(settings)
	if err != nil {
		return "", err
	}
	b := *a.board
	msg := fmt.Sprintf("Install %s?\n\n%s", a.game.Title, strings.Join(details, "\n"))
	var chooseSaveBackup device.SaveBackupPicker
	switch {
	case b.Stock:
		msg += "\nThis replaces the installed firmware and files. Use Back up firmware in Your Thumby to keep a copy."
	case b.HasSave() && !b.Game.SameGame(a.game):
		msg += "\nThis replaces " + b.Game.Title + " and its save. Choose a backup file before flashing."
		chooseSaveBackup = a.saveBackupPicker(b.Game.SaveName)
	case b.HasSave():
		msg += "\nYour current save will stay on the Thumby."
	}
	ok, err := a.confirm("Flash Thumby", msg+restart)
	if err != nil || !ok {
		return "", err
	}
	// Re-read and validate after the dialog, even when the same file was already checked.
	im, err := a.game.Package(firmwareBundle(), a.path, settings)
	if err != nil {
		a.game, a.path = nil, ""
		a.ui.emit(a.ctx, "selection-invalid", "Choose the game file again.")
		return "", err
	}
	a.board = nil
	var result string
	err = a.client.Flash(b, im, chooseSaveBackup, a.progress(&result))
	if errors.Is(err, device.ErrBackupCanceled) {
		return "", nil
	}
	return result, err
}

func (a *App) BackupFirmware(revision int) (string, error) {
	if !a.begin(false) {
		return "", errBusy
	}
	defer a.end()
	if revision != a.revision {
		return "", errDeviceChanged
	}
	if a.board == nil {
		return "", errors.New("connect your Thumby")
	}
	b := *a.board
	if b.Dirty {
		return "", errors.New("wait for the device to finish saving")
	}
	if !b.CanBackup() {
		return "", errors.New("restart your Thumby in RP2040 bootloader mode, then try again when the RPI-RP2 drive appears")
	}
	if b.Stock || !b.Dump {
		ok, err := a.confirm("Back up firmware", "Your Thumby will restart after you choose where to save the backup. Save any in-game progress first.")
		if err != nil || !ok {
			return "", err
		}
	}
	path, err := a.pickBackup("Save firmware backup", "Thumby firmware", ".uf2", firmwareBackupFilter)
	if err != nil || path == "" {
		return "", err
	}
	a.board = nil
	var status string
	if err = a.client.BackupFirmware(b, path, a.progress(&status)); err != nil {
		return status, err
	}
	return "Saved " + filepath.Base(path) + ".", nil
}

func (a *App) progress(last *string) device.Progress {
	return func(s string) { *last = s; a.ui.emit(a.ctx, "progress", s) }
}

func (a *App) RestoreFirmware(revision int) (string, error) {
	if !a.begin(false) {
		return "", errBusy
	}
	defer a.end()
	if revision != a.revision {
		return "", errDeviceChanged
	}
	if a.board == nil || !a.board.CanRestore() {
		return "", errors.New("connect a ready Thumby or start it in bootloader mode")
	}
	warning := "Restoring a backup replaces all firmware, files, and saves on your Thumby. You’ll confirm again after the file is checked. Keep USB connected."
	if a.board.Boot.Root != "" {
		warning += "\n\nBootloader mode cannot identify your board. Make sure the only RP2040 connected is your Thumby."
	}
	ok, err := a.confirm("Restore firmware", warning)
	if err != nil || !ok {
		return "", err
	}
	path, err := a.ui.open(a.ctx, wr.OpenDialogOptions{
		Title: "Choose a firmware backup", Filters: []wr.FileFilter{firmwareBackupFilter},
	})
	if err != nil || path == "" {
		return "", err
	}
	var status string
	report := a.progress(&status)
	report("Checking firmware backup…")
	backup, err := device.ReadFirmwareBackup(a.ctx, path, firmwareBundle())
	if err != nil {
		return "", err
	}
	verified := "Verified " + backup.Firmware + "."
	if backup.IsStock() {
		verified = "Stock firmware recognized. Individual files and saves cannot be verified."
	}
	msg := fmt.Sprintf("%s\n\nRestore %s to your Thumby now? This replaces all current files and saves.", verified, filepath.Base(path))
	ok, err = a.confirm("Verified firmware backup", msg)
	if err != nil || !ok {
		return "", err
	}
	b := *a.board
	a.board = nil
	if err = a.client.RestoreFirmware(b, backup, report); err != nil {
		return status, err
	}
	return status, nil
}

var saveFileFilter = wr.FileFilter{DisplayName: "Game Boy save", Pattern: "*.sav;*.SAV"}

var firmwareBackupFilter = wr.FileFilter{DisplayName: "Thumby firmware backup", Pattern: "*.uf2;*.UF2"}

func (a *App) pickBackup(title, name, ext string, filter wr.FileFilter) (string, error) {
	filename := name + " backup " + time.Now().Format("2006-01-02 150405") + ext
	path, err := a.ui.save(a.ctx, wr.SaveDialogOptions{
		Title: title, DefaultFilename: filename, Filters: []wr.FileFilter{filter}, CanCreateDirectories: true,
	})
	if err != nil || path == "" {
		return "", err
	}
	base := filepath.Base(path)
	if runtime.GOOS == "windows" && base != strings.TrimRight(base, " .") {
		return "", errors.New("choose a filename without trailing spaces or dots")
	}
	switch actual := strings.ToLower(filepath.Ext(base)); actual {
	case "":
		path += ext
	case ext:
	default:
		return "", fmt.Errorf("choose a %s backup filename", ext)
	}
	if _, err := os.Lstat(path); err == nil {
		return "", errors.New("choose a new filename for the backup")
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return path, nil
}

func (a *App) saveBackupPicker(name string) device.SaveBackupPicker {
	return func() (string, error) {
		return a.pickBackup("Back up the current save", strings.TrimSuffix(name, filepath.Ext(name)), ".sav", saveFileFilter)
	}
}

func uploadFilters() []wr.FileFilter {
	// Wails passes filters to UTType on macOS. A wildcard is not an extension.
	if runtime.GOOS == "darwin" {
		return nil
	}
	return []wr.FileFilter{saveFileFilter, {DisplayName: "All files", Pattern: "*"}}
}

func (a *App) Download(revision int) (string, error) {
	if !a.begin(false) {
		return "", errBusy
	}
	defer a.end()
	if revision != a.revision {
		return "", errDeviceChanged
	}
	if a.board == nil || !a.board.CanDownload() {
		return "", errors.New("no save available")
	}
	b := *a.board
	path, err := a.ui.save(a.ctx, wr.SaveDialogOptions{Title: "Download save", DefaultFilename: b.Game.SaveName, Filters: []wr.FileFilter{saveFileFilter}, CanCreateDirectories: true})
	if err != nil || path == "" {
		return "", err
	}
	name := filepath.Base(path)
	if runtime.GOOS == "windows" && name != strings.TrimRight(name, " .") {
		return "", errors.New("choose a filename without trailing spaces or dots")
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case "":
		path += ".sav"
	case ".sav":
	default:
		return "", errors.New("choose a .sav filename for the download")
	}
	info, err := device.SaveDestination(path)
	if err == nil {
		ok, e := a.confirm("Replace file", "Replace "+path+" with the save from the Thumby?")
		if e != nil || !ok {
			return "", e
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var status string
	if err = a.client.Download(b, path, info, a.progress(&status)); err != nil {
		return "", err
	}
	return "Downloaded " + filepath.Base(path) + ".", nil
}

func (a *App) Upload(revision int) (string, error) {
	if !a.begin(false) {
		return "", errBusy
	}
	defer a.end()
	if revision != a.revision {
		return "", errDeviceChanged
	}
	if a.board == nil || !a.board.Ready() {
		return "", errors.New("device not ready")
	}
	b := *a.board
	path, err := a.ui.open(a.ctx, wr.OpenDialogOptions{Title: "Upload save for " + b.Game.Title, Filters: uploadFilters()})
	if err != nil || path == "" {
		return "", err
	}
	save, err := b.Game.ReadSave(path)
	if err != nil {
		return "", err
	}
	msg := "Upload " + filepath.Base(path) + " to " + b.Game.Title + "?"
	var chooseBackup device.SaveBackupPicker
	if b.HasSave() {
		msg += "\nIf the saves differ, choose a backup file for the current save before replacing it."
		chooseBackup = a.saveBackupPicker(b.Game.SaveName)
	}
	ok, err := a.confirm("Upload save", msg+restart)
	if err != nil || !ok {
		return "", err
	}
	a.board = nil
	var result string
	err = a.client.Upload(b, save, chooseBackup, a.progress(&result))
	if errors.Is(err, device.ErrBackupCanceled) {
		return "", nil
	}
	return result, err
}
