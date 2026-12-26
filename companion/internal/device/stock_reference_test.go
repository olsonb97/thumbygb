package device

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type referenceTransport func(*http.Request) (*http.Response, error)

func (f referenceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestStockReference(t *testing.T) {
	program := bytes.Repeat([]byte{0xff}, stockProgramSize)
	copy(program, "sample program")
	image := encodeUF2(uf2Region{0x10000000, program[:512]})
	id := strings.Repeat("a", 40)
	client := &http.Client{Transport: referenceTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.Body != nil {
			t.Fatal("unexpected data sent during stock lookup")
		}
		var data []byte
		switch req.URL.String() {
		case stockRepository + "/contents":
			data = []byte(fmt.Sprintf(`[
				{"type":"file","name":"rp2-pico-20301201-v2.0.uf2","sha":"bad/path","size":123},
				{"type":"file","name":"rp2-pico-20301101-v2.0.uf2","sha":"%s","size":%d},
				{"type":"file","name":"ThumbyFirmware.uf2","sha":"%s","size":512}
			]`, id, len(image), strings.Repeat("b", 40)))
		case stockRepository + "/git/blobs/" + id:
			data = image
		default:
			t.Fatal("requested an unapproved reference", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})}
	digest := sha256.Sum256(program)
	if err := lookupStockProgram(context.Background(), client, digest); err != nil {
		t.Fatal(err)
	}
	image[32] ^= 1
	if lookupStockProgram(context.Background(), client, digest) == nil {
		t.Fatal("different stock program accepted")
	}
}

func TestStockFilesystemGeometry(t *testing.T) {
	data := make([]byte, FlashSize-stockProgramSize)
	sb := data[4096:]
	copy(sb[8:], "littlefs")
	if stockFilesystem(data) {
		t.Fatal("magic alone accepted")
	}
	put := binary.LittleEndian.PutUint32
	put(sb[20:], 2<<16)
	put(sb[24:], 4096)
	put(sb[28:], uint32(len(data)/4096))
	if !stockFilesystem(data) {
		t.Fatal("second superblock ignored")
	}
	put(sb[28:], 1)
	if stockFilesystem(data) {
		t.Fatal("wrong partition size accepted")
	}
}

func TestStockRestoreNeedsReconnect(t *testing.T) {
	for _, state := range []string{"offline", "different", "reconnected"} {
		t.Run(state, func(t *testing.T) {
			s := newBoard(t, false)
			ports := s.client.ports
			s.client.ports = func() ([]endpoint, error) {
				if s.writes == 0 {
					return ports()
				}
				if state == "offline" {
					return nil, nil
				}
				id := s.id
				if state == "different" {
					id = "0011223344556677"
				}
				return []endpoint{{Stock: true, USBSerial: id}}, nil
			}
			data, err := uf2(make([]byte, FlashSize), nil)
			if err != nil {
				t.Fatal(err)
			}
			err = s.client.RestoreFirmware(s.find(), &FirmwareBackup{uf2: data, Firmware: "Stock firmware"}, ignore)
			if s.writes != 1 || (err == nil) != (state == "reconnected") {
				t.Fatal("incorrect restore result", err)
			}
			if state == "reconnected" {
				if !s.find().StockConfirmed {
					t.Fatal("restored stock firmware was not recognized")
				}
				s.id = "FEDCBA9876543210"
				if s.find().StockConfirmed {
					t.Fatal("stock confirmation transferred to another device")
				}
			}
		})
	}
}
