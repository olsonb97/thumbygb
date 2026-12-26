package device

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type stalledPort struct {
	port
	abort, closed chan struct{}
}

func (s *stalledPort) Write([]byte) (int, error) {
	<-s.abort
	return 0, os.ErrClosed
}
func (s *stalledPort) ResetOutputBuffer() error { close(s.abort); return nil }
func (s *stalledPort) Close() error             { close(s.closed); return nil }

func TestWriteTimeout(t *testing.T) {
	raw := &stalledPort{abort: make(chan struct{}), closed: make(chan struct{})}
	p := &timedPort{serialPort: raw, timeout: 10 * time.Millisecond}
	if _, err := p.Write([]byte("TGB?\n")); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("stalled port did not time out", err)
	}
	if _, err := p.Write([]byte("TGB BOOT\n")); !errors.Is(err, os.ErrClosed) {
		t.Fatal("timed-out session reused")
	}
	p.Close()
	select {
	case <-raw.closed:
	case <-time.After(time.Second):
		t.Fatal("port not released after write cancellation")
	}
}

func TestMoveNewRejectsCollision(t *testing.T) {
	d := t.TempDir()
	tmp, path := filepath.Join(d, "temporary"), filepath.Join(d, "existing.sav")
	if err := os.WriteFile(tmp, []byte("incoming"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if moveNew(tmp, path) == nil || string(mustRead(t, path)) != "original" || string(mustRead(t, tmp)) != "incoming" {
		t.Fatal("collision damaged a file")
	}
}

func TestLegacyPolling(t *testing.T) {
	ep := endpoint{Name: "COM7"}
	old := &Board{endpoint: ep, Serial: "0123456789ABCDEF", Game: yellowFixture}
	for _, test := range []struct {
		name      string
		prior     *Board
		wantCheck bool
	}{
		{"poll", old, false}, {"transfer", nil, true},
		{"different ID", &Board{endpoint: ep, Serial: "1123456789ABCDEF", Game: old.Game}, true},
		{"different port", &Board{endpoint: endpoint{Name: "COM8"}, Serial: old.Serial, Game: old.Game}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var p transcript
			p.in.WriteString("THGB1 0123456789ABCDEF seq=3 dirty=0 stopped=0\nCHECK 01020304 7d527d62 3 1 00000000\n")
			found, err := connect(&p).identifyPoll(ep, test.prior)
			if err != nil || !found.Ready() || found.Seq != 3 || bytes.Contains(p.out.Bytes(), []byte("TGB CHECK")) != test.wantCheck {
				t.Fatal(err, p.out.String())
			}
		})
	}
}

type transcript struct{ in, out bytes.Buffer }

func (p *transcript) Read(b []byte) (int, error)  { return p.in.Read(b) }
func (p *transcript) Write(b []byte) (int, error) { return p.out.Write(b) }
func (p *transcript) ResetInputBuffer() error     { p.in.Reset(); return nil }
func (p *transcript) Close() error                { return nil }
