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

type App struct {
	ctx    context.Context
	client *device.Client
	// A single lock covers the polling, native dialog and USB lifetimes.
	mu      sync.Mutex
	closing bool
	board   *device.Board
	game    *device.Profile
	path    string
}

type Game struct {
	Label string
	Sound bool
}
type State struct {
	Device                    string
	Connected, Ready, HasSave bool
}

func (a *App) beforeClose(context.Context) bool {
	if !a.mu.TryLock() {
		return true
	}
	defer a.mu.Unlock()
	a.closing = true
	return false
}

var busy = errors.New("Another operation is in progress")

func (a *App) begin() bool {
	if !a.mu.TryLock() {
		return false
	}
	if a.closing {
		a.mu.Unlock()
		return false
	}
	return true
}

func (a *App) Games() []Game {
	var games []Game
	for _, g := range device.Profiles {
		games = append(games, Game{g.Title + "  ·  " + g.Language, g.Sound})
	}
	return games
}

func (a *App) Poll() (State, error) {
	if !a.begin() {
		return State{}, busy
	}
	defer a.mu.Unlock()
	b, err := a.client.Find()
	a.board = b
	if err != nil {
		return State{}, err
	}
	if b == nil {
		return State{Device: "Connect a powered Thumby"}, nil
	}
	state := State{Connected: b.Stock || b.Ready(), Ready: b.Ready(), HasSave: b.HasSave()}
	switch {
	case b.Stock:
		state.Device = "Stock device"
	case b.Stopped:
		state.Device = "Stopped · Check the Thumby"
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

func (a *App) Choose(index int) (string, error) {
	if !a.begin() {
		return "", busy
	}
	defer a.mu.Unlock()
	if index < 0 || index >= len(device.Profiles) {
		return "", errors.New("Choose a game first")
	}
	game := device.Profiles[index]
	if game != a.game {
		a.game, a.path = nil, ""
	}
	path, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{
		Title:   "Choose the " + game.Title + " game file",
		Filters: []wr.FileFilter{{DisplayName: "Game Boy files", Pattern: "*.gb;*.gbc;*.GB;*.GBC"}},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		if a.game != nil {
			return filepath.Base(a.path), nil
		}
		return "", nil
	}
	if _, err = game.ReadROM(path); err != nil {
		a.game, a.path = nil, ""
		return "", err
	}
	a.game = game
	a.path = path
	return filepath.Base(path), nil
}

func (a *App) confirm(title, msg string) (bool, error) {
	// Wails v2's GTK message dialog passes this string as a printf format.
	if runtime.GOOS == "linux" {
		msg = strings.ReplaceAll(msg, "%", "%%")
	}
	choice, err := wr.MessageDialog(a.ctx, wr.MessageDialogOptions{
		Type: wr.QuestionDialog, Title: title, Message: msg, Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No",
	})
	return choice == "Yes", err
}

const restart = "\n\nThe Thumby will restart. Unsaved progress will be lost. Keep USB connected."

func (a *App) Flash(zoom int, sound bool) (string, error) {
	if !a.begin() {
		return "", busy
	}
	defer a.mu.Unlock()
	if a.game == nil || a.board == nil || (!a.board.Stock && !a.board.Ready()) {
		return "", errors.New("Connect a ready Thumby and choose a game file")
	}
	b := *a.board
	root, err := device.RecoveryDir()
	if err != nil {
		return "", err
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
		msg += "\nThis erases the current save. Cancel and download it first to keep it."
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
	return func(s string) { *last = s; wr.EventsEmit(a.ctx, "progress", s) }
}

var saves = []wr.FileFilter{{DisplayName: "Game Boy save", Pattern: "*.sav;*.SAV"}, {DisplayName: "All files", Pattern: "*"}}

func (a *App) Download() (string, error) {
	if !a.begin() {
		return "", busy
	}
	defer a.mu.Unlock()
	if a.board == nil || !a.board.Ready() || !a.board.HasSave() {
		return "", errors.New("No save available")
	}
	b := *a.board
	path, err := wr.SaveFileDialog(a.ctx, wr.SaveDialogOptions{Title: "Download save", DefaultFilename: b.Game.SaveName, Filters: saves, CanCreateDirectories: true})
	if err != nil || path == "" {
		return "", err
	}
	if filepath.Ext(path) == "" {
		path += ".sav"
	}
	info, err := os.Lstat(path)
	replace := err == nil
	if replace {
		if !info.Mode().IsRegular() {
			return "", errors.New("Choose a regular save file")
		}
		ok, e := a.confirm("Replace file", "Replace "+filepath.Base(path)+" with the save from the Thumby?")
		if e != nil || !ok {
			return "", e
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var status string
	if err = a.client.Download(b, path, replace, a.progress(&status)); err != nil {
		return "", err
	}
	return "Downloaded " + filepath.Base(path) + ".", nil
}

func (a *App) Upload() (string, error) {
	if !a.begin() {
		return "", busy
	}
	defer a.mu.Unlock()
	if a.board == nil || !a.board.Ready() {
		return "", errors.New("Device not ready")
	}
	b := *a.board
	path, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "Upload save for " + b.Game.Title, Filters: saves})
	if err != nil || path == "" {
		return "", err
	}
	save, err := b.Game.ReadSave(path)
	if err != nil {
		return "", err
	}
	msg := "Upload " + filepath.Base(path) + " to " + b.Game.Title + "?"
	if b.HasSave() {
		msg += "\nThis replaces the current save on the Thumby."
	}
	ok, err := a.confirm("Upload save", msg+restart)
	if err != nil || !ok {
		return "", err
	}
	a.board = nil
	var result string
	err = a.client.Upload(b, save, a.progress(&result))
	return result, err
}
