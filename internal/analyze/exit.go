package analyze

import (
	"context"
	"math"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/vision"
)

// Only an undecided final hunt can end by quitting the application. The
// menus can be dismissed between skim frames, so inspect the tail more often.
func exitAtEnd(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, start float64) (float64, error) {
	var exit exitSequence
	err := closer(ctx, t, file, m, math.Max(start, m.Duration-12), m.Duration, func(ts float64, view, _ *vision.RGB) {
		menu := vision.ReadExitMenu(view)
		exit.observe(ts, menu, menu == vision.NoExitMenu && dark(view))
	})
	return exit.atEnd(m.Duration), err
}

type exitSequence struct {
	choices, yes, lastYes, lastFrame float64
	armed                            bool
	transition, blackAt              float64
}

func (e *exitSequence) observe(ts float64, menu vision.ExitMenu, dark bool) {
	e.lastFrame = ts
	if menu != vision.NoExitMenu {
		e.transition, e.blackAt = 0, 0
	}
	switch menu {
	case vision.ExitChoices:
		e.choices, e.yes, e.armed = ts, 0, true
	case vision.ExitNo:
		// The player can pause on No before moving to Yes. Losing the Yes
		// highlight also cancels any previous inference.
		if e.armed {
			e.choices, e.yes = ts, 0
		}
	case vision.ExitYes:
		if e.armed && (e.yes > 0 || ts-e.choices < 0.6) {
			if e.yes == 0 {
				e.yes = ts
			}
			e.lastYes = ts
		}
	default:
		// Returning to title briefly reveals the game behind the dialog,
		// then fades to a sustained loading screen. A resumed fight or
		// even a single bright frame after the fade cancels this inference.
		if e.yes > 0 && dark {
			if e.blackAt == 0 {
				e.blackAt = ts
			}
			return
		}
		if e.yes > 0 && e.blackAt == 0 && ts-e.lastYes <= 1 {
			e.transition = ts
			return
		}
		if e.yes > 0 || ts-e.choices >= 0.6 {
			e.armed, e.yes = false, 0
		}
	}
}

func (e *exitSequence) atEnd(duration float64) float64 {
	if e.yes == 0 || duration-e.lastFrame >= 0.3 {
		return 0
	}
	if e.transition == 0 && duration-e.lastYes < 2 {
		return e.yes
	}
	if e.blackAt > 0 && e.blackAt-e.lastYes <= 1.2 && e.lastFrame-e.blackAt >= 2 && duration-e.lastYes <= 12 {
		return e.yes
	}
	return 0
}
