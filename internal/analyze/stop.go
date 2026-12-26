package analyze

import (
	"context"
	"fmt"
	"math"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/vision"
)

// AfterClear is how long a player may take to go through the result pages.
const AfterClear = 150.0

// Over is the moment a hunt has nothing more to show: its result, or failing
// that its last moment.
func Over(done, end float64) float64 { return math.Max(done, end) }

// FirstBlank finds where the screen first goes black or white between two
// times, which is how the game leaves the result pages. 0 means it does not.
func FirstBlank(ctx context.Context, t *ffmpeg.Tools, file string, from, to float64) (float64, error) {
	look := func(to float64, in ...string) (float64, error) {
		args := append([]string{"-hide_banner", "-nostats", "-loglevel", "info"}, in...)
		args = append(args, "-ss", sec(from), "-t", sec(to-from), "-copyts", "-i", file, "-an", "-sn",
			"-vf", "scale=64:36:flags=area,format=rgb24,showinfo=checksum=0", "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgb24", "-")
		at := 0.0
		err := frames(ctx, t, args, 64, 36, func(ts float64, pix []byte) error {
			if at == 0 && ts >= from && vision.IsBlank((&vision.RGB{W: 64, H: 36, Pix: pix}).Luma()) {
				at = ts
			}
			return nil
		})
		return at, err
	}
	if to-from < 0.5 {
		return 0, nil
	}
	// One picture a second usually shows it. Only a very short one needs all.
	at, err := look(to, "-skip_frame", "nokey")
	if err != nil {
		return 0, fmt.Errorf("looking for the end of the result: %w", err)
	}
	if at > 0 {
		return at, nil
	}
	return look(math.Min(to, from+40))
}

// StopWindow is where the end of the result pages can be: after the result, but
// before the next hunt.
func StopWindow(done, end, next, duration float64) (from, to float64) {
	from = Over(done, end) + 0.2
	to = math.Min(from+AfterClear, duration)
	if next > from {
		to = math.Min(to, next)
	}
	return from, to
}
