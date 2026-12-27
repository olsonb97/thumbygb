package device

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestRestoreOtherProfile(t *testing.T) {
	im := secondGame(t)
	save := bytes.Repeat([]byte{0x73}, SaveSize)
	pages, err := slots(im.Game, save)
	if err != nil {
		t.Fatal(err)
	}
	flash := bytes.Repeat([]byte{0xff}, FlashSize)
	copy(flash, im.Data)
	copy(flash[SaveOffset:], pages)
	bundle := fstest.MapFS{im.Game.Firmware + ".bin": {Data: bytes.TrimRight(im.Data[:MetaOffset], "\xff")}}
	path := filepath.Join(t.TempDir(), "other.uf2")
	data, err := checkedBackup(flash)
	if err != nil {
		t.Fatal(err)
	}
	for _, legacy := range []bool{false, true} {
		if legacy {
			first, last := backupTags(data)
			clear(first)
			clear(last)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		backup, err := ReadFirmwareBackup(context.Background(), path, bundle)
		if err != nil || backup.IsStock() || !bytes.Equal(backup.save, save) {
			t.Fatal("wrong profile or save", err)
		}
		s := newBoard(t, false)
		if err := s.client.RestoreFirmware(s.find(), backup, ignore); err != nil || !bytes.Equal(s.flash, flash) {
			t.Fatal("did not restore second profile over first", err)
		}
	}
}

func TestBackupIntegrity(t *testing.T) {
	raw := newBoard(t, false).flash
	data, err := checkedBackup(raw)
	if err != nil {
		t.Fatal(err)
	}
	original, err := uf2(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, last := backupTags(data)
	if !bytes.HasPrefix(first, []byte(backupMarker)) || !bytes.Equal(first, last) {
		t.Fatal("missing backup checksums")
	}
	path := filepath.Join(t.TempDir(), "test.uf2")
	for _, offset := range []int{32 + 2*stockProgramSize, 32 + 2*(SaveOffset+0x11000), 288, len(data) - 512 + 288} {
		data[offset] ^= 1
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadFirmwareBackup(context.Background(), path, nil); err == nil || !strings.Contains(err.Error(), "checksum") {
			t.Fatal("backup corruption missed at", offset, err)
		}
		data[offset] ^= 1
	}
	// Damage to both headers must not silently select legacy validation.
	first[0], last[0] = 0, 0
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFirmwareBackup(context.Background(), path, nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatal("damaged checksum headers treated as a legacy backup", err)
	}
	clear(first)
	clear(last)
	if !bytes.Equal(data, original) {
		t.Fatal("backup changed a UF2 header or flash payload")
	}
}

func TestBackupFolderChange(t *testing.T) {
	for _, fault := range []string{"replacement", "boot volume"} {
		t.Run(fault, func(t *testing.T) {
			s := newBoard(t, false)
			s.dump = true
			root := t.TempDir()
			dir := filepath.Join(root, "saves")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "save.uf2")
			changed := false
			err := s.client.BackupFirmware(s.find(), path, func(string) {
				if changed {
					return
				}
				changed = true
				if fault == "boot volume" {
					s.client.drives = func() ([]volume, error) { return []volume{{root, "new"}}, nil }
					return
				}
				if err := os.Rename(dir, dir+"-old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			})
			files, readErr := os.ReadDir(dir)
			if !changed || err == nil || readErr != nil || len(files) != 0 {
				t.Fatal("wrote backup to changed folder", err, readErr)
			}
		})
	}
}

func TestBackupBootDriveAlias(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "saves")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "boot")
	if err := os.Symlink(root, alias); err != nil {
		// Windows may require privileges to create a symlink.
		t.Chdir(root)
		alias = "."
	}
	c := Client{drives: func() ([]volume, error) { return []volume{{alias, "boot"}}, nil }}
	for _, folder := range []string{root, dir} {
		if err := c.checkBackupTarget(filepath.Join(folder, "backup.uf2")); err == nil {
			t.Fatal("accepted backup on aliased boot drive", folder)
		}
	}
	if err := c.checkBackupTarget(filepath.Join(t.TempDir(), "backup.uf2")); err != nil {
		t.Fatal("refused unrelated backup folder", err)
	}
}

func TestReplacedSaveWithIdenticalTimestamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.sav")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	previous, err := SaveDestination(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".previous"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replaced"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, previous.info.ModTime(), previous.info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if writeFile(path, sampleSave(), previous) == nil || string(mustRead(t, path)) != "replaced" {
		t.Fatal("stale overwrite confirmation applied to a new save")
	}
}
