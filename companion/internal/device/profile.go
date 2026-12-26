package device

import (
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
}

var Profiles = []*Profile{{
	ID:    0x7d527d62,
	Title: "Pokémon Yellow", Language: "English", SaveName: "Pokemon Yellow.sav",
	Digest:   "8cbaa499397e4f1a679c992ea9382a2dd7942ab398b48c19829c2d9529de47bf",
	Firmware: "yellow", Size: 0x100000, Sound: true, Valid: validYellow,
	RestoreDigests: []string{
		"b2c98305ef3c7ec48ffe0cfbc9670e656dd9e65b0be92eeb9de5e19acbb327a6", // v0.1.0
		"0731916cb72fd34b6754a234a23b940fc1f2cbacdc8836e93be5a4cadcb3a129", // v0.2.0
		"1b16d87b06b962e494d445786e52994109af130f687fe810639a12f4e51a0a1e", // 34 px experiment
		"68586b4bc64c33df9b60ff1a37a3dccfeff437157e20ae6bca43be5aa3deab0d", // Global grayscale experiment
		"2738d2ac8ee847c745c324f5fc2fe95fbceec3b06a90d003dc7c421ef044dcef", // First 0.3.0 backup build
		"c5177a5e64c1bebef0d3fd582790d0f1e3cbc2377083f219894796ce77dee9f8", // 0.3.0 development build bef960e
		"f50911df9545e9419fc922b6e958e861a968470a73fcfc0c671af168190359f7", // Last dated 0.3.0 test build
	},
	Changes: []string{
		"Dialogue wraps across the full screen.",
		"Battles switch between an attack view and a command menu with both HP bars.",
		"Party, inventory, and Pokédex menus use layouts sized for Thumby.",
		"Slot machines and Pikachu’s surfing minigame have custom layouts.",
		"Overworld zoom ranges from the full Game Boy view to a 1:1 crop.",
	},
	Sliders: []Slider{{
		ID: "overworldZoom", Label: "Overworld zoom", Unit: "%",
		Min: 0, Max: 100, Step: 10, Default: 100,
		MinLabel: "0% (original)", MaxLabel: "100% (integer)",
	}},
	encode: func(values map[string]int) uint32 {
		return uint32(10-values["overworldZoom"]/10) << 8
	},
}}

func profile(id uint32) *Profile {
	for _, game := range Profiles {
		if game.ID == id {
			return game
		}
	}
	return nil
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

// Check that the embedded bundle and the supported profiles agree.
func CheckFirmwareBundle(bundle fs.FS) error {
	entries, err := fs.ReadDir(bundle, ".")
	if err != nil {
		return err
	}
	if _, err := readbackUF2(bundle); err != nil {
		return err
	}
	keys := map[string]bool{readbackBinary: true}
	for _, game := range Profiles {
		if _, err := game.readFirmware(bundle); err != nil {
			return err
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
