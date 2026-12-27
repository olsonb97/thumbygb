package device

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

const (
	frameSkip     = 1 << 0
	firmwareSound = 1 << 2
	firmwareGray  = 1 << 3
	profileMask   = 0xffffff00
	romTag        = "THGB-ROM:"
)

type FirmwareSettings struct {
	Sound        bool
	TemporalGray bool
}

type Settings struct {
	Firmware FirmwareSettings
	Profile  map[string]int
}

type Slider struct {
	ID, Label, Unit         string
	Min, Max, Step, Default int
	MinLabel, MaxLabel      string
}

type Profile struct {
	ID                                uint32
	Title, Language, SaveName, Digest string
	Firmware                          string
	Size                              int
	Sound                             bool
	Sliders                           []Slider
	Changes                           []string
	RestoreDigests                    []string
	Valid                             func([]byte) bool
	encode                            func(map[string]int) uint32
	validProfileBits                  func(uint32) bool
}

func ProfileByID(id uint32) *Profile {
	for _, game := range Profiles {
		if game.ID == id {
			return game
		}
	}
	return nil
}

// Backups carry the packed word directly, bypassing the UI's slider checks.
func (g *Profile) validOptions(options uint32) bool {
	if options&^(profileMask|firmwareGray|firmwareSound) != frameSkip ||
		options&firmwareSound != 0 && !g.Sound {
		return false
	}
	bits := options & profileMask
	if g.validProfileBits == nil {
		return bits == 0
	}
	return g.validProfileBits(bits)
}

func (g *Profile) settings(s Settings) (uint32, []string, error) {
	if s.Firmware.Sound && !g.Sound {
		return 0, nil, errors.New("sound is unavailable for this game")
	}
	options := uint32(frameSkip)
	sound, gray := "off", "dithered"
	if s.Firmware.Sound {
		options |= firmwareSound
		sound = "on"
	}
	if s.Firmware.TemporalGray {
		options |= firmwareGray
		gray = "temporal"
	}
	details := []string{"Sound: " + sound, "Grayscale: " + gray}
	values := make(map[string]int, len(g.Sliders))
	supplied := 0
	for _, slider := range g.Sliders {
		value, ok := s.Profile[slider.ID]
		if ok {
			supplied++
		} else {
			value = slider.Default
		}
		if slider.Step <= 0 || value < slider.Min || value > slider.Max || (value-slider.Min)%slider.Step != 0 {
			return 0, nil, fmt.Errorf("invalid value for %s", slider.Label)
		}
		values[slider.ID] = value
		details = append(details, fmt.Sprintf("%s: %d%s", slider.Label, value, slider.Unit))
	}
	if supplied != len(s.Profile) || (len(g.Sliders) != 0 && g.encode == nil) {
		return 0, nil, errors.New("unsupported profile settings")
	}
	if g.encode != nil {
		bits := g.encode(values)
		if bits & ^uint32(profileMask) != 0 {
			return 0, nil, errors.New("profile settings overlap firmware options")
		}
		options |= bits
	}
	if !g.validOptions(options) {
		return 0, nil, errors.New("invalid packed profile settings")
	}
	return options, details, nil
}

func (g *Profile) SettingsSummary(s Settings) ([]string, error) {
	_, summary, err := g.settings(s)
	return summary, err
}

func (g *Profile) readFirmware(bundle fs.FS) ([]byte, error) {
	if g.Firmware == "" || strings.ContainsAny(g.Firmware, "/\\") {
		return nil, errors.New("invalid firmware profile")
	}
	data, err := fs.ReadFile(bundle, g.Firmware+".bin")
	if err != nil {
		return nil, fmt.Errorf("firmware unavailable for %s: %w", g.Title, err)
	}
	if len(data) <= 256 || len(data) >= MetaOffset {
		return nil, fmt.Errorf("invalid firmware size for %s", g.Title)
	}
	return data, nil
}

func (g *Profile) matchesTag(data []byte) bool {
	return bytes.Count(data, []byte(romTag)) == 1 &&
		bytes.Contains(data, []byte(romTag+g.Digest+"\x00")) &&
		!bytes.Contains(data, []byte("THGB-BACKUP1\x00"))
}

// Check that the embedded bundle and the supported profiles agree.
func CheckFirmwareBundle(bundle fs.FS) error {
	if catalogErr != nil {
		return catalogErr
	}
	entries, err := fs.ReadDir(bundle, ".")
	if err != nil {
		return err
	}
	if _, err := readbackUF2(bundle); err != nil {
		return err
	}
	keys := map[string]bool{readbackBinary: true}
	for _, game := range Profiles {
		data, err := game.readFirmware(bundle)
		if err != nil {
			return err
		}
		if !game.matchesTag(data) {
			return fmt.Errorf("%s.bin does not match the ROM profile", game.Firmware)
		}
		keys[game.Firmware+".bin"] = true
	}
	for _, entry := range entries {
		if !keys[entry.Name()] {
			return fmt.Errorf("unexpected firmware bundle entry %s", entry.Name())
		}
	}
	return nil
}
