package library

import "huntrecorder/internal/recorder"

// SoundCalibration belongs to one capture configuration. A fallback encoder
// or a different sound device must not inherit another setup's timing.
type SoundCalibration struct {
	Pipeline        recorder.Pipeline
	FPS, Height     int
	Quality, Device string
	GameOnly        bool
	OffsetMs        int
}

func (s Settings) syncProfile(p recorder.Pipeline) SoundCalibration {
	return SoundCalibration{Pipeline: p, FPS: s.FPS, Height: s.Height, Quality: s.Quality, Device: s.SoundDevice, GameOnly: s.GameOnly}
}

func (s Settings) SoundDelay(p recorder.Pipeline) int {
	if s.ManualSoundSync || s.SoundOffsetMs != 0 {
		return s.SoundOffsetMs
	}
	if c := s.Calibration; c != nil {
		profile := s.syncProfile(p)
		profile.OffsetMs = c.OffsetMs
		if profile == *c && c.OffsetMs >= -100 && c.OffsetMs <= 500 {
			return c.OffsetMs
		}
	}
	return 0
}

// CalibrateSound takes the remaining lead after any previously applied
// correction. Never accumulate small jitter or guess on missing cues.
func (s *Settings) CalibrateSound(tested Settings, p recorder.Pipeline, lead *int) bool {
	if lead == nil || !s.Sound || !tested.Sound || s.ManualSoundSync || tested.ManualSoundSync ||
		s.SoundOffsetMs != 0 || tested.SoundOffsetMs != 0 || s.syncProfile(p) != tested.syncProfile(p) ||
		s.Method != tested.Method || s.SoundDelay(p) != tested.SoundDelay(p) {
		return false
	}
	// A reliable in-sync result finishes the check without changing timing.
	if *lead >= -60 && *lead <= 60 {
		s.SyncReminder = false
		return false
	}
	c := s.syncProfile(p)
	c.OffsetMs = tested.SoundDelay(p) + *lead
	if c.OffsetMs < -100 || c.OffsetMs > 500 {
		return false
	}
	s.SyncReminder = false
	s.Calibration = &c
	return true
}
