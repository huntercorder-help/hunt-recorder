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
}

func (e *exitSequence) observe(ts float64, menu vision.ExitMenu, dark bool) {
	e.lastFrame = ts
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
		if e.yes > 0 && !dark || e.yes == 0 && ts-e.choices >= 0.6 {
			e.armed, e.yes = false, 0
		}
	}
}

func (e *exitSequence) atEnd(duration float64) float64 {
	if e.yes > 0 && duration-e.lastYes < 2 && duration-e.lastFrame < 0.3 {
		return e.yes
	}
	return 0
}
