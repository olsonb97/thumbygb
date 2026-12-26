package device

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"time"
)

const (
	stockProgramSize = 0xa0000
	stockRepository  = "https://api.github.com/repos/TinyCircuits/TinyCircuits-Thumby-Code-Editor"
)

var (
	stockFilename = regexp.MustCompile(`^rp2-pico-[0-9]{8}-v[0-9a-z.+-]+\.uf2$`)
	gitBlobID     = regexp.MustCompile(`^[a-f0-9]{40}$`)
)

func stockFilesystem(data []byte) bool {
	const block = 4096
	read := binary.LittleEndian.Uint32
	// LittleFS keeps two copies of its superblock. Either can be current.
	for _, offset := range []int{0, block} {
		if len(data) < offset+44 {
			continue
		}
		sb := data[offset:]
		if string(sb[8:16]) == "littlefs" && read(sb[20:])>>16 == 2 &&
			read(sb[24:]) == block && read(sb[28:]) == uint32(len(data)/block) {
			return true
		}
	}
	return false
}

func knownStockProgram(digest [32]byte) bool {
	switch fmt.Sprintf("%x", digest) {
	case "a0b1a0da47c926e59d936343567cfcc668895b02e96bc0196a4f9f27b8c50149", // Stock Thumby recovery firmware.
		"4ea92bde580b8eb88e185fa591199ed7b28b724474127d36b1d51ee080afb3b3": // TinyCircuits' 2025-03-07 MicroPython UF2.
		return true
	}
	return false
}

func verifyStockProgram(ctx context.Context, flash []byte) error {
	if !stockFilesystem(flash[stockProgramSize:]) {
		return errors.New("the backup does not have a recognized Thumby firmware or stock filesystem")
	}
	digest := sha256.Sum256(flash[:stockProgramSize])
	if knownStockProgram(digest) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return lookupStockProgram(ctx, client, digest)
}

func lookupStockProgram(ctx context.Context, client *http.Client, digest [32]byte) error {
	listing, err := stockReference(ctx, client, "/contents", "application/json", 256*1024)
	if err != nil {
		return fmt.Errorf("could not check TinyCircuits' stock firmware references: %w", err)
	}
	var files []struct {
		Name, SHA, Type string
		Size            int
	}
	if err := json.Unmarshal(listing, &files); err != nil {
		return errors.New("TinyCircuits' stock firmware list could not be read")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name > files[j].Name })
	var fetchErr error
	for _, file := range files {
		// Fetch only TinyCircuits' MicroPython-only Pico UF2s, never bundled games or filesystem data.
		if file.Type != "file" || file.Size <= 0 || file.Size > stockProgramSize*2 ||
			!stockFilename.MatchString(file.Name) || !gitBlobID.MatchString(file.SHA) {
			continue
		}
		uf2, err := stockReference(ctx, client, "/git/blobs/"+file.SHA, "application/vnd.github.raw+json", file.Size)
		if err != nil {
			fetchErr = err
			continue
		}
		program, err := decodeFlashUF2(uf2, stockProgramSize, false)
		if len(uf2) == file.Size && err == nil && sha256.Sum256(program) == digest {
			return nil
		}
	}
	if fetchErr != nil {
		return fmt.Errorf("could not verify stock firmware against TinyCircuits' references: %w", fetchErr)
	}
	return errors.New("the backup does not match a known stock Thumby firmware build")
}

func stockReference(ctx context.Context, client *http.Client, path, accept string, limit int) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stockRepository+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "ThumbyGB")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if len(data) > limit {
		return nil, errors.New("stock firmware reference exceeded its expected size")
	}
	return data, err
}
