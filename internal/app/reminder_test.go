package app

import (
	"testing"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/library"
)

func TestUpgradeSoundPrompt(t *testing.T) {
	for name, change := range map[string]func(*App){
		"game":       func(a *App) { a.game = &running{} },
		"recording":  func(a *App) { a.rec = &live{} },
		"starting":   func(a *App) { a.starting = true },
		"analysis":   func(a *App) { a.order = []string{"busy"} },
		"clip":       func(a *App) { a.clips.Store(1) },
		"setup":      func(a *App) { a.set.SetupDone = false },
		"testing":    func(a *App) { a.setup.Busy = "testing" },
		"manual":     func(a *App) { a.set.ManualSoundSync = true },
		"no sound":   func(a *App) { a.set.Sound = false },
		"no tools":   func(a *App) { a.tools = nil },
		"update":     func(a *App) { a.update.Busy = true },
		"dismissed":  func(a *App) { a.set.SyncReminder = false },
		"calibrated": func(a *App) { a.set.Calibration = &library.SoundCalibration{} },
	} {
		a := &App{tools: &ffmpeg.Tools{}, set: library.DefaultSettings("x")}
		a.set.SetupDone, a.set.SyncReminder = true, true
		if !a.Status().PromptSync {
			t.Fatal("eligible upgrade not shown")
		}
		change(a)
		if a.promptSyncLocked() {
			t.Errorf("unexpected reminder during %s", name)
		}
	}
}
