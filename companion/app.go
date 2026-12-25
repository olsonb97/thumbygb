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

	"github.com/olsonb97/thumbygb/companion/internal/device"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Limit UI tests to the desktop and USB boundaries. Production binds only
// the App methods below, never paths or serial commands from JavaScript.
type deviceClient interface {
	Find(*device.Board) (*device.Board, error)
	Flash(device.Board, *device.Image, string, device.Progress) error
	Upload(device.Board, []byte, string, device.Progress) error
	Download(device.Board, string, os.FileInfo, device.Progress) error
}

type desktop struct {
	open     func(context.Context, wr.OpenDialogOptions) (string, error)
	save     func(context.Context, wr.SaveDialogOptions) (string, error)
	message  func(context.Context, wr.MessageDialogOptions) (string, error)
	emit     func(context.Context, string, ...interface{})
	recovery func() (string, error)
}

func newApp() *App {
	return &App{client: device.New(), ui: desktop{
		open: wr.OpenFileDialog, save: wr.SaveFileDialog, message: wr.MessageDialog,
		emit: wr.EventsEmit, recovery: device.RecoveryDir,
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
	Label string
	Sound bool
}
type State struct {
	Device                        string
	Connected, Ready, CanDownload bool
	Revision                      int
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
		games = append(games, Game{g.Title + "  ·  " + g.Language, g.Sound})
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
	state := State{Connected: b.Stock || b.Ready(), Ready: b.Ready(), CanDownload: b.CanDownload(), Revision: a.revision}
	switch {
	case b.Stock:
		state.Device = "Stock device"
	case b.Stopped:
		state.Device = "Stopped · Check the Thumby"
		if b.CanDownload() {
			state.Device = "Stopped · Last save available to download"
		}
	case b.Game == nil:
		state.Device = "Unsupported game"
	case b.Dirty:
		state.Device = "Saving…"
	default:
		state.Device = b.Game.Title
	}
	state.Device += "  ·  " + filepath.Base(b.Name)
	return state, nil
}

type FileChoice struct {
	Name    string
	Problem string
}

func (a *App) Choose(index int, browse bool) (FileChoice, error) {
	if !a.begin(false) {
		return FileChoice{}, errBusy
	}
	defer a.end()
	if index < 0 || index >= len(device.Profiles) {
		return FileChoice{}, errors.New("choose a game first")
	}
	game := device.Profiles[index]
	if !browse || game != a.game {
		a.game, a.path = nil, ""
	}
	path, err := a.ui.open(a.ctx, wr.OpenDialogOptions{
		Title:   "Choose the " + game.Title + " game file",
		Filters: []wr.FileFilter{{DisplayName: "Game Boy files", Pattern: "*.gb;*.gbc;*.GB;*.GBC"}},
	})
	if err != nil {
		return FileChoice{}, err
	}
	if path == "" {
		if a.game == nil {
			return FileChoice{}, nil
		}
		path = a.path
	}
	choice := FileChoice{Name: filepath.Base(path)}
	if _, err = game.ReadROM(path); err != nil {
		a.game, a.path = nil, ""
		choice.Problem = err.Error()
		return choice, nil
	}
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

func (a *App) Flash(revision, zoom int, sound bool) (string, error) {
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
	if zoom < 0 || zoom > device.MaxZoom || sound && !a.game.Sound {
		return "", errors.New("invalid game settings")
	}
	b := *a.board
	var root string
	if b.Stock || b.HasSave() && b.Game != a.game {
		var err error
		root, err = a.ui.recovery()
		if err != nil {
			return "", err
		}
	}
	audio := "off"
	if sound {
		audio = "on"
	}
	msg := fmt.Sprintf("Install %s with %d%% overworld zoom and sound %s?", a.game.Title, zoom*10, audio)
	switch {
	case b.Stock:
		msg += "\nThe original firmware will be backed up and replaced. Keep the backup in " + root + "."
	case b.HasSave() && b.Game != a.game:
		msg += "\nThis replaces the current save. A backup will be kept in " + root + "."
	case b.HasSave():
		msg += "\nYour current save will stay on the Thumby."
	}
	ok, err := a.confirm("Flash Thumby", msg+restart)
	if err != nil || !ok {
		return "", err
	}
	// Re-read and validate after the dialog, even when the same file was already checked.
	im, err := a.game.Package(firmware, a.path, zoom, sound)
	if err != nil {
		return "", err
	}
	a.board = nil
	var result string
	err = a.client.Flash(b, im, root, a.progress(&result))
	return result, err
}

func (a *App) progress(last *string) device.Progress {
	return func(s string) { *last = s; a.ui.emit(a.ctx, "progress", s) }
}

var saveFileFilter = wr.FileFilter{DisplayName: "Game Boy save", Pattern: "*.sav;*.SAV"}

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
	case ".gb", ".gbc", ".rom", ".bin", ".uf2", ".exe":
		return "", errors.New("choose a save filename. Game, firmware and application files cannot be replaced")
	}
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() {
			return "", errors.New("choose a regular save file")
		}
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
	var root string
	if b.HasSave() {
		root, err = a.ui.recovery()
		if err != nil {
			return "", err
		}
		msg += "\nThis replaces the current save. A verified backup will be kept in " + root + "."
	}
	ok, err := a.confirm("Upload save", msg+restart)
	if err != nil || !ok {
		return "", err
	}
	a.board = nil
	var result string
	err = a.client.Upload(b, save, root, a.progress(&result))
	return result, err
}
