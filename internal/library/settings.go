package library

import (
	"path/filepath"
	"runtime"
	"strings"

	"huntrecorder/internal/recorder"
)

// Settings are the player's choices.
type Settings struct {
	Auto            bool               `json:"auto"`          // record whenever the game runs
	Folder          string             `json:"folder"`        // where recordings go
	Older           []string           `json:"older"`         // folders used before, still shown
	Quality         string             `json:"quality"`       // compact, balanced, high
	FPS             int                `json:"fps"`           //
	Height          int                `json:"height"`        // 0 = same as the game
	GameOnly        bool               `json:"gameOnly"`      // only the game's window and its own sound
	UpdateRepo      string             `json:"updateRepo"`    // GitHub owner/name to look for new versions
	TestVersions    bool               `json:"testVersions"`  // also take releases marked as pre-release
	SkipVersion     string             `json:"skipVersion"`   // the player went back from it, so do not install it again
	AutoUpdate      bool               `json:"autoUpdate"`    // install them without asking
	Method          string             `json:"method"`        // auto, window, screen
	Sound           bool               `json:"sound"`         //
	SoundOffsetMs   int                `json:"soundOffsetMs"` // negative plays game or PC sound earlier
	SyncReminder    bool               `json:"syncReminder,omitempty"`
	ManualSoundSync bool               `json:"manualSoundSync"`
	Calibration     *SoundCalibration  `json:"soundCalibration,omitempty"`
	SoundClock      int                `json:"soundClock"`  // which way of timing sound the corrections were made for
	SoundDevice     string             `json:"soundDevice"` // "" = Windows default
	Mic             bool               `json:"mic"`         //
	MicDevice       string             `json:"micDevice"`   //
	MicGain         float64            `json:"micGain"`     //
	Cursor          bool               `json:"cursor"`      //
	Analyse         bool               `json:"analyse"`     // look for hunts in new recordings
	Language        string             `json:"language"`    // language of the game's text
	Weapon          string             `json:"weapon"`      // preselected for new hunts
	HotRecord       string             `json:"hotRecord"`
	HotMark         string             `json:"hotMark"`
	HotSave         string             `json:"hotSave"`
	UILanguage      string             `json:"uiLanguage"` // "" follows Windows
	Popup           bool               `json:"popup"`      // show a small window after the save key
	Notify          bool               `json:"notify"`
	MinFreeGB       int                `json:"minFreeGB"` // stop recording below this
	KeepDays        int                `json:"keepDays"`  // delete older videos; 0 = never
	ExtraGames      []string           `json:"extraGames"`
	SetupDone       bool               `json:"setupDone"`
	Encoders        []string           `json:"encoders"` // found to work on this PC
	Pipeline        *recorder.Pipeline `json:"pipeline"` // last one that worked
}

// soundClock changes when recordings time sound differently, so that corrections
// made for the old way are not applied to the new one.
const soundClock = 1

// UpdateSource is where new versions are published.
const UpdateSource = "huntercorder-help/hunt-recorder"

// movedSource is where they were published up to 1.8.3. Every player's settings
// still hold it, and GitHub only forwards it for as long as nobody takes the name.
const movedSource = "kkwok0915-a11y/mhwilds-video-record-tool"

// DefaultSettings are used on first start.
func DefaultSettings(folder string) Settings {
	return Settings{Auto: true, UpdateRepo: UpdateSource, AutoUpdate: true, GameOnly: true, Analyse: true, Folder: folder, Quality: "balanced", FPS: 60, Method: "auto", Sound: true, SoundClock: soundClock, MicGain: 1,
		Language: "zh-Hant", HotRecord: "Ctrl+Shift+F10", HotMark: "Ctrl+Shift+F9", HotSave: "Ctrl+Shift+F8", Notify: true, Popup: true, MinFreeGB: 8, ExtraGames: []string{}}
}

// LoadSettings reads settings.json, keeping defaults for anything missing.
func LoadSettings(data, folder string) Settings {
	s := DefaultSettings(folder)
	if readJSON(filepath.Join(data, "settings.json"), &s) != nil {
		return DefaultSettings(folder)
	}
	var seen struct {
		AutoUpdate    *bool
		SoundOffsetMs *int
		SoundClock    *int
	}
	// Completed 1.8 installations have no soundOffsetMs key. Every 1.9
	// settings save includes it, even at zero. This also covers upgrades
	// made by replacing the executable without running the in-app updater.
	if readJSON(filepath.Join(data, "settings.json"), &seen) == nil && seen.SoundOffsetMs == nil && s.SetupDone && s.Calibration == nil {
		s.SyncReminder = true
	}
	// Up to 1.9.7 sound was recorded about half a second early. Whatever the
	// test or the player added to make up for that would now make it late.
	if seen.SoundClock == nil {
		if s.Calibration != nil || s.SoundOffsetMs > 0 {
			s.Calibration, s.SoundOffsetMs, s.ManualSoundSync = nil, 0, false
			s.SyncReminder = s.SetupDone
		}
		s.SoundClock = soundClock
	}
	// It can no longer be entered, so it must not be missing. Tests leave it out.
	if s.UpdateRepo == "" && (seen.AutoUpdate == nil || runtime.GOOS == "windows") {
		s.UpdateRepo = UpdateSource
	}
	if strings.EqualFold(s.UpdateRepo, movedSource) {
		s.UpdateRepo = UpdateSource
	}
	if strings.EqualFold(s.HotSave, s.HotMark) || strings.EqualFold(s.HotSave, s.HotRecord) {
		s.HotSave = "" // the player already uses the usual keys for something else
	}
	if s.Folder == "" {
		s.Folder = folder
	}
	s.NormalizeSoundOffset()
	if s.SoundOffsetMs != 0 {
		s.ManualSoundSync = true
	} // preserve pre-calibration overrides
	if s.FPS != 30 && s.FPS != 120 {
		s.FPS = 60
	}
	if s.ExtraGames == nil {
		s.ExtraGames = []string{}
	}
	return s
}

// NormalizeSoundOffset limits the correction to the ten-millisecond
// steps available in Settings. Older installations start at zero.
func (s *Settings) NormalizeSoundOffset() {
	s.SoundOffsetMs = max(-100, min(500, s.SoundOffsetMs)) / 10 * 10
}

// Save writes settings.json.
func (s Settings) Save(data string) error { return WriteJSON(filepath.Join(data, "settings.json"), s) }
