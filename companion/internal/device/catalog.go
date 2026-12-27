package device

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
)

// Each catalog entry selects a renderer, a save validator, and optional settings.
// CMake and the desktop simulator read these same cartridge identities.
//
//go:embed catalog/*.json
var catalog embed.FS

var Profiles, catalogErr = loadCatalog(catalog)

type catalogEntry struct {
	Title, Language, Renderer string
	SHA256, CRC32, Settings   string
	Size                      int    `json:"rom_bytes"`
	SaveName                  string `json:"save_name"`
	SaveFormat                string `json:"save_format"`
	Sound                     bool
	Changes                   []string
	RestoreDigests            []string `json:"restore_digests"`
}

func loadCatalog(files fs.FS) ([]*Profile, error) {
	names, err := fs.Glob(files, "catalog/*.json")
	if err != nil || len(names) == 0 {
		return nil, errors.New("no game profiles found")
	}
	key := regexp.MustCompile("^[a-z][a-z0-9_-]*$")
	hash := regexp.MustCompile("^[a-f0-9]{64}$")
	ids, roms, saves := map[uint32]bool{}, map[string]bool{}, map[string]bool{}
	restore := map[string]bool{}
	var games []*Profile
	for _, name := range names {
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		var e catalogEntry
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&e); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if !json.Valid(raw) {
			return nil, fmt.Errorf("%s: trailing profile data", name)
		}
		firmware := strings.TrimSuffix(strings.TrimPrefix(name, "catalog/"), ".json")
		crc, err := strconv.ParseUint(e.CRC32, 16, 32)
		id := uint32(crc)
		if err != nil || len(e.CRC32) != 8 || id == 0 || !key.MatchString(firmware) ||
			!key.MatchString(e.Renderer) || !hash.MatchString(e.SHA256) ||
			e.Size < 32768 || e.Size > GameEnd-ROMOffset || e.Size&(e.Size-1) != 0 {
			return nil, fmt.Errorf("%s: invalid cartridge identity or renderer", name)
		}
		save := strings.ToLower(e.SaveName)
		if e.Title == "" || e.Language == "" || !strings.HasSuffix(save, ".sav") ||
			len(save) <= 4 || strings.ContainsAny(save, "/\\:*?\"<>|\x00\r\n") {
			return nil, fmt.Errorf("%s: missing game information or invalid save name", name)
		}
		if ids[id] || roms[e.SHA256] || saves[save] {
			return nil, fmt.Errorf("%s: duplicate cartridge ID, ROM or save name", name)
		}
		ids[id], roms[e.SHA256], saves[save] = true, true, true
		for _, digest := range e.RestoreDigests {
			if !hash.MatchString(digest) || restore[digest] {
				return nil, fmt.Errorf("%s: invalid or duplicate restore digest", name)
			}
			restore[digest] = true
		}
		g := &Profile{ID: id, Firmware: firmware, Title: e.Title, Language: e.Language,
			Size: e.Size, Digest: e.SHA256, Sound: e.Sound, SaveName: e.SaveName,
			Changes: e.Changes, RestoreDigests: e.RestoreDigests}
		switch e.SaveFormat {
		case "yellow":
			g.Valid = validYellow
		default:
			return nil, fmt.Errorf("%s: unknown save format %q", name, e.SaveFormat)
		}
		switch e.Settings {
		case "":
		case "overworldZoom":
			g.Sliders = []Slider{{
				ID: "overworldZoom", Label: "Overworld zoom", Unit: "%",
				Min: 0, Max: 100, Step: 10, Default: 100,
				MinLabel: "0% (original)", MaxLabel: "100% (integer)",
			}}
			g.encode = func(values map[string]int) uint32 {
				return uint32(10-values["overworldZoom"]/10) << 8
			}
			g.validProfileBits = func(bits uint32) bool { return bits <= 10<<8 }
		default:
			return nil, fmt.Errorf("%s: unknown settings %q", name, e.Settings)
		}
		games = append(games, g)
	}
	return games, nil
}
