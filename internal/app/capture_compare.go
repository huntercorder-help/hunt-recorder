package app

import (
	"os"
	"path/filepath"

	"huntrecorder/internal/library"
	"huntrecorder/internal/recorder"
)

// Only compare window capture routes already allowed by the user's settings.
// A desktop recording would expose other applications and isn't comparable.
func nvencPair(p, q recorder.Pipeline) bool {
	return p.Capture == recorder.CaptureWindow && q.Capture == p.Capture &&
		p.Encoder == "h264_nvenc" && q.Encoder == p.Encoder && p.Direct != q.Direct && !p.Plain && !q.Plain
}

func compareWindow(s library.Settings, p, q recorder.Pipeline, r *TestResult) bool {
	return nvencPair(p, q) && r.OK && (!p.Direct || r.FPS < float64(s.FPS)*0.9)
}

// Avoid switching on small differences between short recordings. The sweep
// measures delivered frames on this PC, not a promise of in-game performance.
func preferAlternative(s library.Settings, q recorder.Pipeline, current, other *TestResult) bool {
	if !other.OK || other.Error != "" || other.Width != current.Width || other.Height != current.Height ||
		other.FPS <= 0 || current.FPS <= 0 || other.FPS-current.FPS < float64(s.FPS)*0.05 {
		return false
	}
	if !s.Sound || inSync(other.SoundLeadMs) {
		return true
	}
	// A correctable offset still has to pass completeTrial's verification.
	staged := s
	return staged.CalibrateSound(s, q, other.SoundLeadMs)
}

func (a *App) compareTrial(s library.Settings, p, q recorder.Pipeline, first *TestResult, trial func(string) *TestResult) (recorder.Pipeline, *TestResult) {
	// Keep the first preview intact if the comparison fails or loses.
	dir, err := os.MkdirTemp(a.Data, "capture-test-")
	if err != nil {
		a.Log.Printf("cannot prepare comparison: %v", err)
		return p, first
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "sample.mkv")
	a.mu.Lock()
	a.setup.Comparing = true
	a.mu.Unlock()
	a.changed()
	second := trial(path)
	a.Log.Printf("window test: %s %.1f fps, %s %.1f fps (ok %t, %s)", p, first.FPS, q, second.FPS, second.OK, second.Error)
	if second.OK && second.FPS > 0 {
		first.OtherPipeline, first.OtherFPS = q.String(), second.FPS
	}
	if preferAlternative(s, q, first, second) {
		if err := os.Rename(path, a.TestPath()); err != nil {
			a.Log.Printf("cannot select comparison preview: %v", err)
			return p, first
		}
		second.OtherPipeline, second.OtherFPS = p.String(), first.FPS
		return q, second
	}
	return p, first
}
