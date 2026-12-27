package device

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// A simulated board speaks the serial protocol, disconnects, consumes the
// actual UF2 file from a temporary drive, and comes back on a new port.
type simulator struct {
	t             *testing.T
	client        *Client
	ep            endpoint
	id, path      string
	boot          bool
	dump          bool
	reader        bool
	ramLoads      int
	oldPort       endpoint
	flash         []byte
	pages, writes int
	stockRestarts int
	rawConsole    bool
	fault         string
}

func newBoard(t *testing.T, stock bool) *simulator {
	const id = "0123456789ABCDEF"
	s := &simulator{t: t, ep: endpoint{Name: "port1", USBSerial: id, Stock: stock}, id: id,
		path: filepath.Join(t.TempDir(), "THUMBY.UF2"), flash: bytes.Repeat([]byte{0xab}, FlashSize)}
	if err := os.WriteFile(filepath.Join(filepath.Dir(s.path), "INFO_UF2.TXT"), []byte("UF2 Bootloader\r\nBoard-ID: RPI-RP2\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !stock {
		copy(s.flash, testImage(1).Data)
		slot, err := slots(yellowFixture, sampleSave())
		if err != nil {
			t.Fatal(err)
		}
		copy(s.flash[SaveOffset:], slot)
	}
	s.client = &Client{
		bundle: fstest.MapFS{readbackBinary: {Data: append(bytes.Repeat([]byte{0x87}, 500), "THGB-BACKUP1\x00"...)}},
		ports: func() ([]endpoint, error) {
			if s.boot {
				return nil, nil
			}
			return []endpoint{s.ep}, nil
		},
		open: func(name string) (port, error) {
			if name != s.ep.Name || s.boot {
				t.Fatal("opened wrong port")
			}
			return &console{s: s}, nil
		},
		drives: func() ([]volume, error) {
			if !s.boot {
				return nil, nil
			}
			return []volume{{filepath.Dir(s.path), "boot1"}}, nil
		},
		sleep: func(time.Duration) {
			if s.boot {
				if _, err := os.Stat(s.path); err == nil {
					s.restart()
				}
			}
		},
	}
	return s
}

func testImage(options uint32) *Image {
	im := &Image{yellowFixture, bytes.Repeat([]byte{0x5a}, GameEnd), options}
	copy(im.Data, romTag+im.Game.Digest+"\x00")
	meta := im.Data[MetaOffset:]
	copy(meta, "THGB1001")
	binary.LittleEndian.PutUint32(meta[8:], im.Game.ID)
	binary.LittleEndian.PutUint32(meta[12:], uint32(im.Game.Size))
	binary.LittleEndian.PutUint32(meta[16:], options)
	binary.LittleEndian.PutUint32(meta[20:], crc32.ChecksumIEEE(meta[:20]))
	return im
}

func (s *simulator) restart() {
	data := mustRead(s.t, s.path)
	if err := os.Remove(s.path); err != nil {
		s.t.Fatal(err)
	}
	u32 := binary.LittleEndian.Uint32
	ram := u32(data[12:]) == 0x20000000
	for i := 0; i < len(data); i += 512 {
		block := data[i : i+512]
		start := u32(block[12:]) - 0x10000000
		if u32(block) != 0x0a324655 || u32(block[16:]) != 256 || u32(block[20:]) != uint32(i/512) || u32(block[24:]) != uint32(len(data)/512) {
			s.t.Fatal("invalid UF2")
		}
		if ram {
			if u32(block[12:]) != 0x20000000+uint32(i/2) || u32(block[508:]) != 0x0ab16f30 {
				s.t.Fatal("backup UF2 targets memory outside its contiguous RAM range")
			}
			continue
		}
		copy(s.flash[start:start+256], block[32:288])
	}
	if ram {
		s.boot, s.reader = false, true
		s.ramLoads++
		s.oldPort = s.ep
		s.ep = endpoint{Name: "reader", USBSerial: "EEEEEEEEEEEEEEEE"}
		return
	}
	s.writes++
	s.boot = false
	s.ep = endpoint{Name: fmt.Sprintf("port%d", s.writes+1), USBSerial: "usb2"}
	switch s.fault {
	case "firmware":
		s.flash[10] ^= 1
	case "readback":
		s.flash[SaveOffset+4096] ^= 1
		s.commit(SaveOffset, 1)
	case "rollback":
		s.commit(SaveOffset, 2)
	case "fallback damage":
		s.flash[SaveOffset+0x10000+4096] ^= 1
	case "wrong board":
		s.id = "FEDCBA9876543210"
	}
}

// Model the device's two independently committed pages from the C layout.
// A partial write cannot become active until both CRCs and the ID match.
func (s *simulator) active(id uint32) (uint32, []byte) {
	read := binary.LittleEndian.Uint32
	var seq uint32
	var save []byte
	for _, offset := range []int{0x1e0000, 0x1f0000} {
		page := s.flash[offset:]
		if read(page) != 0x31564754 || read(page[4:]) != id || read(page[8:]) <= seq ||
			read(page[16:]) != crc32.ChecksumIEEE(page[:16]) {
			continue
		}
		candidate := page[4096 : 4096+32768]
		game := ProfileByID(id)
		if game != nil && read(page[12:]) == crc32.ChecksumIEEE(candidate) && game.Valid(candidate) {
			seq, save = read(page[8:]), candidate
		}
	}
	return seq, save
}

func (s *simulator) commit(offset int, seq uint32) {
	page := s.flash[offset:]
	put := binary.LittleEndian.PutUint32
	put(page, 0x31564754)
	put(page[4:], binary.LittleEndian.Uint32(s.flash[MetaOffset+8:]))
	put(page[8:], seq)
	put(page[12:], crc32.ChecksumIEEE(page[4096:4096+32768]))
	put(page[16:], crc32.ChecksumIEEE(page[:16]))
}

type console struct {
	s  *simulator
	in bytes.Buffer
}

func (c *console) Close() error            { return nil }
func (c *console) ResetInputBuffer() error { c.in.Reset(); return nil }
func (c *console) Read(b []byte) (int, error) {
	if c.in.Len() == 0 {
		return 0, nil
	} // serial timeout
	return c.in.Read(b[:min(73, len(b))])
}

func (c *console) Write(b []byte) (int, error) {
	s := c.s
	cmd := string(b)
	if s.reader {
		switch cmd {
		case "TGB?\n":
			c.in.WriteString("THGB-BACKUP1\r\n")
			return len(b), nil
		case "TGB RUN\n":
			s.reader, s.ep = false, s.oldPort
			return len(b), nil
		}
	}
	u32 := binary.LittleEndian.Uint32
	id := u32(s.flash[MetaOffset+8:])
	seq, save := s.active(id)
	switch {
	case cmd == "\r\x03\x03":
	case cmd == "\r\x01":
		s.rawConsole = true
		c.in.WriteString(">>> \r\nraw REPL; CTRL-B to exit\r\n>")
	case cmd == "\r\x02":
		s.rawConsole = false
	case strings.HasPrefix(cmd, "import machine,"):
		fmt.Fprintf(&c.in, "OK%s\r\n\x04\x04>", strings.ToLower(s.id))
	case strings.HasPrefix(cmd, "print(ubinascii."):
		var addr int
		if _, err := fmt.Sscanf(cmd, "print(ubinascii.hexlify(uctypes.bytes_at(%d,4096)).decode())\x04", &addr); err != nil {
			s.t.Fatal(err)
		}
		offset := addr - 0x10000000
		if offset != s.pages*4096%FlashSize {
			s.t.Fatal("incorrect stock read address")
		}
		if s.fault == "unstable" && s.pages == 512 {
			s.flash[0] ^= 1
		}
		fmt.Fprintf(&c.in, "OK%x\r\n\x04\x04>", s.flash[offset:offset+4096])
		s.pages++
	case cmd == "machine.reset()\x04":
		if !s.ep.Stock {
			s.t.Fatal("stock reset sent to a custom device")
		}
		s.stockRestarts++
		s.rawConsole = false
	case cmd == "machine.bootloader()\x04":
		s.rawConsole = false
		s.boot = true
	case cmd == "TGB?\n":
		game := fmt.Sprintf(" game=%08x", id)
		if s.fault == "legacy" {
			game = ""
		}
		if s.fault == "timeout" {
			break
		}
		dirty := "0"
		if s.fault == "saving" {
			dirty = "1"
		}
		if s.fault == "malformed" {
			dirty = "0 dirty=1"
		}
		stopped := 0
		if s.fault == "stopped" {
			stopped = 1
			dirty = "1"
		}
		dump := ""
		if s.dump {
			dump = " dump=1"
		}
		if s.fault == "commit before reboot" || s.fault == "guarded" {
			dump += " guard=1"
		}
		fmt.Fprintf(&c.in, "THGB1 %s seq=%d dirty=%s%s stopped=%d%s\r\n", s.id, seq, dirty, game, stopped, dump)
	case cmd == "TGB DUMP\n":
		if !s.dump && !s.reader {
			s.t.Fatal("backup requested without a firmware dump capability")
		}
		checksum := crc32.ChecksumIEEE(s.flash)
		if s.fault == "dump checksum" {
			checksum ^= 1
		}
		dump := s.flash
		if s.reader && s.fault == "wrong reader flash" {
			dump = bytes.Clone(s.flash)
			dump[0] ^= 1
			checksum = crc32.ChecksumIEEE(dump)
		}
		if s.reader && s.fault == "wrong reader save" {
			dump = bytes.Clone(s.flash)
			dump[SaveOffset+4096] ^= 1
			checksum = crc32.ChecksumIEEE(dump)
		}
		fmt.Fprintf(&c.in, "DUMP %d %08x\r\n", len(dump), checksum)
		if s.fault == "dump short" {
			c.in.Write(dump[:len(dump)-1])
		} else {
			c.in.Write(dump)
		}
	case cmd == "TGB CHECK\n":
		sum := crc32.ChecksumIEEE(save)
		if s.fault == "wrong active save" && s.writes > 0 {
			sum ^= 1
		}
		fmt.Fprintf(&c.in, "CHECK %08x %08x %d %d %08x\r\n", crc32.ChecksumIEEE(s.flash[:GameEnd]), id, seq, u32(s.flash[MetaOffset+16:]), sum)
	case strings.HasPrefix(cmd, "TGB READ "):
		var i int
		if _, err := fmt.Sscanf(cmd, "TGB READ %d\n", &i); err != nil {
			s.t.Fatal(err)
		}
		if i == 127 && s.fault == "late dirty" {
			s.fault = "saving"
		}
		row := bytes.Clone(save[i*256 : (i+1)*256])
		if s.fault == "checksum" {
			row[0] ^= 1
		}
		if s.fault == "changed" && i == 75 {
			s.commit(SaveOffset, seq+1)
		}
		fmt.Fprintf(&c.in, "%x\r\n", row)
	case cmd == "TGB BOOT\n" || strings.HasPrefix(cmd, "TGB BOOT "):
		if s.fault == "commit before reboot" {
			seq++
			s.commit(SaveOffset, seq)
		}
		if (s.fault == "commit before reboot" || s.fault == "guarded") && cmd != fmt.Sprintf("TGB BOOT %d\n", seq) {
			c.in.WriteString("BUSY\n")
			break
		}
		if s.fault == "busy" {
			c.in.WriteString("BUSY\n")
			break
		}
		s.boot = true
		c.in.WriteString("BOOT\n")
	default:
		s.t.Fatalf("unexpected command %q", cmd)
	}
	return len(b), nil
}

func (s *simulator) find() Board {
	s.t.Helper()
	b, err := s.client.Find(nil)
	if err != nil || b == nil {
		s.t.Fatal("discovery failed", err)
	}
	return *b
}
func ignore(string) {}

func TestInstalledFirmwareBackup(t *testing.T) {
	for _, fault := range []string{"", "dump checksum", "dump short", "saving"} {
		t.Run(fault, func(t *testing.T) {
			s := newBoard(t, false)
			s.dump, s.fault = true, fault
			copy(s.flash[:8], []byte{0, '\r', '\n', 0xff, 0, 0x1a, 0x04, '\n'})
			before := bytes.Clone(s.flash)
			path := filepath.Join(t.TempDir(), "firmware.uf2")
			err := s.client.BackupFirmware(s.find(), path, ignore)
			if fault == "" {
				want, uf2Err := checkedBackup(before)
				if err != nil || uf2Err != nil || !bytes.Equal(want, mustRead(t, path)) {
					t.Fatal("full flash backup differs", err, uf2Err)
				}
			} else if _, statErr := os.Stat(path); err == nil || !errors.Is(statErr, os.ErrNotExist) {
				t.Fatal("unsafe backup was published", err, statErr)
			}
			if s.boot || s.writes != 0 || !bytes.Equal(before, s.flash) {
				t.Fatal("backup modified or rebooted the board")
			}
		})
	}
}

func TestInterruptedReaderPolls(t *testing.T) {
	s := newBoard(t, false)
	normal := s.ep
	s.reader, s.ep = true, endpoint{Name: "reader", USBSerial: "EEEEEEEEEEEEEEEE"}
	reader := s.find()
	if !reader.BackupReader() || reader.CanBackup() || reader.CanRestore() || reader.Ready() {
		t.Fatal(reader)
	}
	open := s.client.open
	s.client.open = func(string) (port, error) { t.Fatal("poll kept the reader alive"); return nil, nil }
	if b, err := s.client.Find(&reader); err != nil || b != &reader {
		t.Fatal(b, err)
	}
	s.client.open = open
	s.reader, s.ep = false, normal
	if b, err := s.client.Find(&reader); err != nil || b == nil || !b.Ready() {
		t.Fatal(b, err)
	}
}

func TestRestoreFullFirmwareBackup(t *testing.T) {
	s := newBoard(t, false)
	game := *yellowFixture
	game.Digest = fmt.Sprintf("%x", sha256.Sum256(s.flash[ROMOffset:ROMOffset+game.Size]))
	profiles := Profiles
	Profiles = []*Profile{&game}
	t.Cleanup(func() { Profiles = profiles })
	program := bytes.Repeat([]byte{0x5a}, 1024)
	bundle := fstest.MapFS{game.Firmware + ".bin": {Data: program}}
	copy(s.flash[:MetaOffset], bytes.Repeat([]byte{0xff}, MetaOffset))
	copy(s.flash, program)
	meta := s.flash[MetaOffset:]
	copy(meta, "THGB1001")
	binary.LittleEndian.PutUint32(meta[12:], uint32(game.Size))
	binary.LittleEndian.PutUint32(meta[20:], crc32.ChecksumIEEE(meta[:20]))
	original := bytes.Clone(s.flash)
	path := filepath.Join(t.TempDir(), "restore.uf2")
	if err := saveFirmware(path, original); err != nil {
		t.Fatal(err)
	}
	backup, err := ReadFirmwareBackup(context.Background(), path, bundle)
	if err != nil || backup.Firmware != "ThumbyGB · "+game.Title {
		t.Fatal(err)
	}
	s.flash[0] ^= 1
	if err := s.client.RestoreFirmware(s.find(), backup, ignore); err != nil {
		t.Fatal(err)
	}
	if s.writes != 1 || s.boot || !bytes.Equal(s.flash, original) {
		t.Fatal("restore did not write the complete original flash")
	}
	for _, fault := range []string{"firmware", "readback", "rollback", "wrong board", "fallback damage", "dump checksum", "wrong active save"} {
		s := newBoard(t, false)
		s.dump = true
		s.fault = fault
		if err := s.client.RestoreFirmware(s.find(), backup, ignore); err == nil || s.writes != 1 {
			t.Fatal("restore did not detect a failed restart verification", fault, err)
		}
	}
	s.boot, s.dump = true, true
	if err := s.client.RestoreFirmware(s.find(), backup, ignore); err != nil || s.writes != 2 {
		t.Fatal("manual bootloader restore failed", err)
	}
	corrupt := bytes.Clone(backup.uf2)
	binary.LittleEndian.PutUint32(corrupt[512+12:], 0x20000000)
	if err := os.WriteFile(path, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFirmwareBackup(context.Background(), path, bundle); err == nil {
		t.Fatal("backup accepted a block outside the flash range")
	}
	copy(corrupt, backup.uf2)
	corrupt[32] ^= 1
	if err := os.WriteFile(path, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFirmwareBackup(context.Background(), path, bundle); err == nil {
		t.Fatal("backup accepted modified firmware despite valid metadata")
	}
}

func TestUnrecognizedAndBootloaderDiscovery(t *testing.T) {
	s := newBoard(t, false)
	s.fault = "timeout"
	if b := s.find(); b.Game != nil || b.Stock || b.Ready() || b.Boot.Root != "" {
		t.Fatal("unrecognized firmware reported a known device", b)
	}
	s.boot = true
	if b := s.find(); b.Game != nil || b.Stock || b.Ready() || b.Boot.Root != filepath.Dir(s.path) {
		t.Fatal("incorrect bootloader status", b)
	}
	err := s.client.BackupFirmware(s.find(), s.path, ignore)
	if err == nil || !strings.Contains(err.Error(), "save the backup to your computer") || s.writes != 0 {
		t.Fatal("backup must never be written to the boot drive", err)
	}
}

func TestLegacyBackupUsesOnlyRAM(t *testing.T) {
	for _, fault := range []string{"", "dump checksum", "wrong reader flash", "wrong reader save", "busy"} {
		t.Run(fault, func(t *testing.T) {
			s := newBoard(t, false)
			s.fault = fault
			before := bytes.Clone(s.flash)
			path := filepath.Join(t.TempDir(), "firmware.uf2")
			err := s.client.BackupFirmware(s.find(), path, ignore)
			if fault == "" {
				want, uf2Err := checkedBackup(before)
				if err != nil || uf2Err != nil || !bytes.Equal(want, mustRead(t, path)) {
					t.Fatal("full flash backup differs", err, uf2Err)
				}
			} else if _, statErr := os.Stat(path); err == nil || !errors.Is(statErr, os.ErrNotExist) {
				t.Fatal("unsafe backup was published", err, statErr)
			}
			if s.boot || s.reader || s.writes != 0 || !bytes.Equal(before, s.flash) || s.ramLoads > 1 || (s.ramLoads == 0) != (fault == "busy") {
				t.Fatal("backup did not return to the original firmware with flash untouched")
			}
		})
	}
}

func TestInstallAndSaves(t *testing.T) {
	s := newBoard(t, true)
	c := s.client
	stock := bytes.Clone(s.flash)
	root := t.TempDir()
	stockPath := filepath.Join(root, "stock.uf2")
	if err := c.BackupStock(s.find(), stockPath, ignore); err != nil {
		t.Fatal(err)
	}
	if s.writes != 0 || s.boot || s.stockRestarts != 1 || !bytes.Equal(s.flash, stock) {
		t.Fatal("stock backup modified the device")
	}
	if s.find().StockConfirmed {
		t.Fatal("an unknown MicroPython image was labeled as stock")
	}
	restore, err := checkedBackup(stock)
	if err != nil || s.pages != 1024 || !bytes.Equal(mustRead(t, stockPath), restore) {
		t.Fatal("recovery mismatch")
	}
	im := testImage(1)
	if err := c.Flash(s.find(), im, nil, ignore); err != nil {
		t.Fatal(err)
	}
	if s.find().HasSave() || !bytes.Equal(s.flash[:GameEnd], im.Data) {
		t.Fatal("incorrect first install")
	}
	before := bytes.Clone(s.flash[:SaveOffset])
	save := sampleSave()
	for i := 0; i < 2; i++ {
		if err := c.Upload(s.find(), save, nil, ignore); err != nil {
			t.Fatal(err)
		}
	}
	if s.writes != 2 || !bytes.Equal(before, s.flash[:SaveOffset]) {
		t.Fatal("redundant or out-of-range upload")
	}
	dest := filepath.Join(root, "download.sav")
	if err := c.Download(s.find(), dest, nil, ignore); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustRead(t, dest), save) {
		t.Fatal("save changed during download")
	}
	if err := c.Download(s.find(), dest, nil, ignore); err == nil {
		t.Fatal("overwrote existing file")
	}
	save[10]++
	backup := filepath.Join(root, "old.sav")
	if err := c.Upload(s.find(), save, func() (string, error) { return backup, nil }, ignore); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustRead(t, backup), sampleSave()) {
		t.Fatal("previous save not recoverable")
	}
	previous, err := SaveDestination(dest)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Download(s.find(), dest, previous, ignore); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustRead(t, dest), save) {
		t.Fatal("save replacement failed")
	}
	s.flash[0x1f0100] = 42 // sentinel in second save slot
	protected := bytes.Clone(s.flash[ROMOffset:])
	if err := c.Flash(s.find(), testImage(0x505), nil, ignore); err != nil {
		t.Fatal(err)
	}
	if s.writes != 4 || !bytes.Equal(protected, s.flash[ROMOffset:]) {
		t.Fatal("update modified cartridge or save slots")
	}
}

func TestAbortBeforeWriting(t *testing.T) {
	t.Run("boot drive connected during stock identification", func(t *testing.T) {
		s := newBoard(t, true)
		s.client.drives = func() ([]volume, error) {
			if s.rawConsole {
				return []volume{{Root: "other"}}, nil
			}
			return nil, nil
		}
		if err := s.client.Flash(s.find(), testImage(1), nil, ignore); err == nil || s.rawConsole || s.boot || s.writes != 0 || s.stockRestarts != 1 {
			t.Fatal("failed install left stock console interrupted", err)
		}
	})
	t.Run("save committed between status and reboot", func(t *testing.T) {
		s := newBoard(t, false)
		s.fault = "commit before reboot"
		b := s.find()
		incoming := sampleSave()
		incoming[100]++
		pick := func() (string, error) { return filepath.Join(t.TempDir(), "previous.sav"), nil }
		err := s.client.Upload(b, incoming, pick, ignore)
		if !b.guardBoot || err == nil || s.boot || s.writes != 0 || s.find().Seq != b.Seq+1 {
			t.Fatal("newer save was not protected", err)
		}
	})
	t.Run("stock USB serial mismatch", func(t *testing.T) {
		s := newBoard(t, true)
		s.ep.USBSerial = "FEDCBA9876543210"
		err := s.client.BackupStock(s.find(), filepath.Join(t.TempDir(), "stock.uf2"), ignore)
		if err == nil || !strings.Contains(err.Error(), "does not match the USB serial") || s.pages != 0 || s.writes != 0 || s.boot || s.rawConsole || s.stockRestarts != 0 {
			t.Fatal("unexpected stock identity was accepted", err)
		}
	})
	for _, fault := range []string{"checksum", "timeout", "malformed", "changed", "late dirty", "busy", "saving", "serial", "duplicate", "existing drive"} {
		t.Run(fault, func(t *testing.T) {
			s := newBoard(t, false)
			b := s.find()
			s.fault = fault
			switch fault {
			case "serial":
				s.id = "FEDCBA9876543210"
			case "duplicate":
				s.client.ports = func() ([]endpoint, error) { return []endpoint{s.ep, s.ep}, nil }
			case "existing drive":
				s.client.drives = func() ([]volume, error) { return []volume{{"other", "2"}}, nil }
			}
			if err := s.client.Flash(b, testImage(1), nil, ignore); err == nil || s.boot || s.writes != 0 {
				t.Fatal("unsafe operation", err)
			}
		})
	}
}

func TestRestartVerification(t *testing.T) {
	for _, fault := range []string{"firmware", "wrong board", "readback", "rollback", "legacy", "guarded"} {
		t.Run(fault, func(t *testing.T) {
			s := newBoard(t, false)
			s.fault = fault
			err := s.client.Flash(s.find(), testImage(5), nil, ignore)
			if s.writes != 1 || (err == nil) != (fault == "legacy" || fault == "guarded") {
				t.Fatal("unexpected verification result", err)
			}
		})
	}
}

func TestBootDriveIdentity(t *testing.T) {
	if !isRP2040("UF2 Bootloader\r\nBoard-ID: RPI-RP2\r\n") || isRP2040("Board-ID: RPI-RP2350") {
		t.Fatal("boot drive identification failed")
	}
	s := newBoard(t, false)
	n := 0
	s.client.drives = func() ([]volume, error) {
		n++
		return []volume{{filepath.Dir(s.path), fmt.Sprint(n)}}, nil
	}
	if s.client.writeUF2([]byte("wrong drive"), ignore) == nil {
		t.Fatal("drive change not detected")
	}
	if _, err := os.Stat(s.path); !os.IsNotExist(err) {
		t.Fatal("wrote to replacement drive")
	}
}

func TestStockBackupRejectsUnstableReads(t *testing.T) {
	s := newBoard(t, true)
	s.fault = "unstable"
	path := filepath.Join(t.TempDir(), "stock.uf2")
	err := s.client.BackupStock(s.find(), path, ignore)
	if err == nil || !strings.Contains(err.Error(), "backup reads differ") || s.writes != 0 || s.stockRestarts != 1 {
		t.Fatal("unstable stock firmware read was accepted", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unverified stock backup left on disk", err)
	}
}

func TestFlashStockWithoutBackupStillChecksIdentity(t *testing.T) {
	s := newBoard(t, true)
	b := s.find()
	s.id = "FEDCBA9876543210"
	if err := s.client.Flash(b, testImage(1), nil, ignore); err == nil || s.boot || s.writes != 0 {
		t.Fatal("stock serial mismatch was accepted", err)
	}
	s.id = b.USBSerial
	if err := s.client.Flash(b, testImage(1), nil, ignore); err != nil || s.pages != 0 || s.writes != 1 {
		t.Fatal("stock flash without a backup failed", err)
	}
}

func TestCancelSaveBackupBeforeDeviceRestart(t *testing.T) {
	s := newBoard(t, false)
	next := sampleSave()
	next[10]++
	pick := func() (string, error) { return "", nil }
	if err := s.client.Upload(s.find(), next, pick, ignore); !errors.Is(err, ErrBackupCanceled) || s.boot || s.writes != 0 {
		t.Fatal("cancel did not leave the save in place", err)
	}
}
