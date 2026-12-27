package device

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBothSlots(t *testing.T) {
	for _, interrupted := range []bool{false, true} {
		s := newBoard(t, false)
		newer := sampleSave()
		newer[30] = 83
		copy(s.flash[0x1f1000:], newer)
		s.commit(0x1f0000, 9)
		want := newer
		if interrupted {
			s.flash[0x1f0010] ^= 1
			want = sampleSave()
		}
		dst := filepath.Join(t.TempDir(), "game.sav")
		if err := s.client.Download(s.find(), dst, nil, ignore); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(mustRead(t, dst), want) {
			t.Fatal("wrong active slot")
		}
		pages := bytes.Clone(s.flash[SaveOffset:])
		if err := s.client.Flash(s.find(), testImage(0x305), nil, ignore); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(pages, s.flash[SaveOffset:]) {
			t.Fatal("slot was modified by settings update")
		}
	}
}

func TestErasedHeaderIsNotABlankSave(t *testing.T) {
	s := newBoard(t, false)
	copy(s.flash[SaveOffset:], bytes.Repeat([]byte{0xff}, 256))
	if _, _, ok := activeSave(s.flash, yellowFixture); ok {
		t.Fatal("accepted a damaged save as empty")
	}
	copy(s.flash[SaveOffset:], bytes.Repeat([]byte{0xff}, FlashSize-SaveOffset))
	if seq, data, ok := activeSave(s.flash, yellowFixture); !ok || seq != 0 || data != nil {
		t.Fatal("rejected a genuinely empty save")
	}
}

func TestStoppedRecoveryIsReadOnly(t *testing.T) {
	s := newBoard(t, false)
	s.fault = "stopped"
	b := s.find()
	if b.Ready() || !b.CanDownload() {
		t.Fatal("halted with a committed save")
	}
	dst := filepath.Join(t.TempDir(), "rescued.sav")
	if err := s.client.Download(b, dst, nil, ignore); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustRead(t, dst), sampleSave()) {
		t.Fatal("incorrect rescue data")
	}
	if s.client.Flash(b, testImage(5), nil, ignore) == nil || s.client.Upload(b, sampleSave(), nil, ignore) == nil || s.writes != 0 || s.boot {
		t.Fatal("allowed a write while halted")
	}
}

func TestBackupFailurePreservesDevice(t *testing.T) {
	for _, stock := range []bool{false, true} {
		s := newBoard(t, stock)
		before := bytes.Clone(s.flash)
		p := filepath.Join(t.TempDir(), "existing.backup")
		if err := os.WriteFile(p, []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		var err error
		if stock {
			err = s.client.BackupStock(s.find(), p, ignore)
		} else {
			newSave := sampleSave()
			newSave[10]++
			err = s.client.Upload(s.find(), newSave, func() (string, error) { return p, nil }, ignore)
		}
		if err == nil || s.boot || s.writes != 0 || !bytes.Equal(s.flash, before) || string(mustRead(t, p)) != "existing" {
			t.Fatal("backup failure was not handled safely", err)
		}
	}
}

func TestDestinationChanged(t *testing.T) {
	s := newBoard(t, false)
	dir := t.TempDir()
	path := filepath.Join(dir, "progress.sav")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	prev, err := SaveDestination(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("different file"), 0600); err != nil {
		t.Fatal(err)
	}
	if s.client.Download(s.find(), path, prev, ignore) == nil || string(mustRead(t, path)) != "different file" {
		t.Fatal("stale overwrite confirmation applied")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal("temporary files left behind", err)
	}
}

func TestBootDriveAppearsDuringDump(t *testing.T) {
	s := newBoard(t, false)
	s.dump = true
	dir := t.TempDir()
	marker := filepath.Join(dir, "INFO_UF2.TXT")
	err := s.client.BackupFirmware(s.find(), filepath.Join(dir, "backup.uf2"), func(string) {
		if err := os.WriteFile(marker, []byte("Board-ID: RPI-RP2\r\n"), 0600); err != nil {
			t.Fatal(err)
		}
	})
	files, listErr := os.ReadDir(dir)
	if err == nil || listErr != nil || len(files) != 1 || files[0].Name() != "INFO_UF2.TXT" {
		t.Fatal("wrote backup data to a newly attached boot drive", err, listErr)
	}
}

func TestRefuseUncertainDrive(t *testing.T) {
	for _, fault := range []string{"missing", "invalid", "ambiguous", "oversize", "serial still active", "two drives", "prior file", "no mount"} {
		t.Run(fault, func(t *testing.T) {
			s := newBoard(t, false)
			s.boot = true
			dir := filepath.Dir(s.path)
			marker := filepath.Join(dir, "INFO_UF2.TXT")
			write := func(path, stringData string) {
				if err := os.WriteFile(path, []byte(stringData), 0600); err != nil {
					t.Fatal(err)
				}
			}
			s.client.sleep = func(time.Duration) {}
			switch fault {
			case "missing":
				if err := os.Remove(marker); err != nil {
					t.Fatal(err)
				}
			case "invalid":
				write(marker, "Board-ID: RPI-RP2350")
			case "ambiguous":
				write(marker, "Board-ID: RPI-RP2\nBoard-ID: another")
			case "oversize":
				write(marker, "Board-ID: RPI-RP2\n"+string(make([]byte, 4096)))
			case "serial still active":
				s.client.ports = func() ([]endpoint, error) { return []endpoint{s.ep}, nil }
			case "two drives":
				s.client.drives = func() ([]volume, error) { return []volume{{dir, "1"}, {dir, "2"}}, nil }
			case "prior file":
				write(s.path, "old")
			case "no mount":
				s.client.drives = func() ([]volume, error) { return nil, nil }
			}
			if err := s.client.writeUF2([]byte("test"), ignore); err == nil {
				t.Fatal("wrote to uncertain drive")
			}
			if fault == "prior file" {
				if string(mustRead(t, s.path)) != "old" {
					t.Fatal("overwrote existing UF2")
				}
			} else if _, err := os.Stat(s.path); !os.IsNotExist(err) {
				t.Fatal("unexpected UF2 created", err)
			}
		})
	}
}

func TestTimeoutAndMalformedReplies(t *testing.T) {
	for _, bad := range []string{"CHECK 00000001 7d527d62 0 1 000000ff", "CHECK 01 7d527d62 1 1 00000000", "CHECK 00000001 7d527d62 4294967296 1 00000000", "NONE"} {
		p := &transcript{}
		p.in.WriteString(bad + "\n")
		if _, err := connect(p).check(); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	p := &transcript{}
	p.in.Write(bytes.Repeat([]byte("a"), 16385))
	l := connect(p)
	if _, err := l.ask("?"); err == nil {
		t.Fatal("unbounded serial line")
	}
	l.reader.deadline = time.Now().Add(-time.Second)
	if _, err := l.reader.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("partial-response deadline ignored", err)
	}
}
