package library

import (
	"encoding/json"
	"testing"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/recorder"
)

func TestCaptureMetadata(t *testing.T) {
	var s Session
	if err := json.Unmarshal([]byte(`{"id":"old","analysed":true}`), &s); err != nil || s.Capture != nil || s.Timing != nil || s.Audio != "" {
		t.Fatal("legacy recording acquired health data")
	}
	s.Capture = &Capture{Sound: true, Limit: 60, OffsetMs: 380, Totals: &recorder.Totals{Frames: 75}}
	s.Timing = &analyze.Timing{Frames: 75, FPS: 25}
	s.Audio = "present"
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var stored Session
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	c := clone(&stored)
	c.Capture.OffsetMs = 0
	c.Capture.Totals.Frames = 0
	c.Timing.FPS = 0
	if stored.Audio != "present" || stored.Capture.OffsetMs != 380 || stored.Capture.Totals.Frames != 75 || stored.Timing.FPS != 25 {
		t.Fatal("metadata lost or mutable through clone")
	}
}
