package device

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestRefuseUnrecognizedBootDriveAsBackupFolder(t *testing.T) {
	for _, marker := range []string{"", "Board-ID: RPI-RP2\nBoard-ID: another", "Board-ID: another", strings.Repeat("x", 4097)} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "INFO_UF2.TXT"), []byte(marker), 0600); err != nil {
			t.Fatal(err)
		}
		if err := writeFile(filepath.Join(dir, "backup.uf2"), []byte("backup"), nil); err == nil {
			t.Error("published a backup on a possible bootloader volume")
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 1 || files[0].Name() != "INFO_UF2.TXT" {
			t.Fatal("wrote to a possible bootloader volume", err)
		}
	}
}

func TestOversizeSaveDestination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "other.sav")
	if err := os.WriteFile(path, make([]byte, FlashSize+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveDestination(path); err == nil {
		t.Fatal("allowed a download to overwrite a file larger than the device")
	}
}

func TestInPlaceSaveEditPreservingTimestamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.sav")
	if previous, err := SaveDestination(path); previous != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatal("new download requires overwrite confirmation", err)
	}
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	previous, err := SaveDestination(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, previous.info.ModTime(), previous.info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if writeFile(path, sampleSave(), previous) == nil || string(mustRead(t, path)) != "modified" {
		t.Fatal("overwrote an edited save")
	}
	previous, err = SaveDestination(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFile(path, []byte("download"), previous); err != nil || string(mustRead(t, path)) != "download" {
		t.Fatal("could not overwrite a confirmed, unchanged save", err)
	}
}

type latePort struct{ transcript }

func (p *latePort) Read(b []byte) (int, error) {
	// Each chunk beats the driver's 3-second timeout. The newline
	// arrives after the command's 6-second deadline.
	time.Sleep(2200 * time.Millisecond)
	return p.transcript.Read(b[:min(2, len(b))])
}

func TestLateBootResponse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &latePort{}
		p.in.WriteString("BOOT\n")
		if err := connect(p).rebootToBootloader(Board{}); !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatal("accepted BOOT reply after command deadline", err)
		}
	})
}
