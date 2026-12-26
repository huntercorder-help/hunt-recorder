package app

import (
	"errors"
	"math"
	"os"
	"strings"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/library"
)

// SaveHunt saves one whole hunt as its own video.
func (a *App) SaveHunt(id, hunt string) (*library.Clip, error) {
	s, ok := a.store.Get(id)
	if !ok {
		return nil, library.ErrNotFound
	}
	for _, h := range s.Hunts {
		if h.ID == hunt {
			return a.saveHunt(s, h, a.questNames()[h.Quest])
		}
	}
	return nil, library.ErrNotFound
}

// saveHunt returns the video that already holds the hunt, if there is one.
func (a *App) saveHunt(s *library.Session, h library.Hunt, name string) (*library.Clip, error) {
	olds := partsOf(s.Clips, h.Start, clipEnd(h))
	if h.Stop == 0 && h.Outcome != analyze.Unfinished {
		h.Stop = a.findStop(s, h) // analysed by an older version, which did not look for it
	}
	end := clipEnd(h)
	for _, c := range s.Clips {
		if _, err := os.Stat(c.File); err == nil && covers(c, h.Start, end) {
			a.store.Update(s.ID, func(x *library.Session) error { replaceClips(x, olds, library.Clip{}); return nil })
			go a.sweep()
			return &c, nil
		}
	}
	if name == "" {
		name = s.GameName
	}
	if h.ClearMs > 0 {
		name += " " + FormatMs(h.ClearMs)
	}
	return a.MakeClip(s.ID, h.Start-3, end, name, olds...)
}

// covers tells whether a video holds everything between two times.
func covers(c library.Clip, from, to float64) bool {
	return !c.Part && !c.Old && c.Start <= from+1 && c.End >= to-1
}

// partsOf lists the videos without an ending that were made of a hunt.
func partsOf(clips []library.Clip, from, to float64) (out []library.Clip) {
	for _, c := range clips {
		if c.Part && !c.Old && c.Start < to && c.End > from+2 {
			out = append(out, c)
		}
	}
	return out
}

// clipEnd is where the video of a hunt ends: as the screen goes blank after the
// result pages, or a little after the last thing seen.
func clipEnd(h library.Hunt) float64 {
	if h.Stop > 0 {
		return h.Stop + 0.3
	}
	return analyze.Over(h.Done, h.End) + 4
}

func (a *App) findStop(s *library.Session, h library.Hunt) float64 {
	a.mu.Lock()
	tools := a.tools
	a.mu.Unlock()
	if tools == nil || s.VideoGone {
		return 0
	}
	next := 0.0
	for _, x := range s.Hunts {
		if x.Start > h.Start && (next == 0 || x.Start < next) {
			next = x.Start
		}
	}
	from, to := analyze.StopWindow(h.Done, h.End, next, s.Duration)
	at, err := analyze.FirstBlank(a.ctx, tools, s.Video(), from, to)
	if err != nil {
		a.Log.Printf("%v", err)
		return 0
	}
	if at > 0 {
		a.store.Update(s.ID, func(x *library.Session) error {
			for i := range x.Hunts {
				if x.Hunts[i].ID == h.ID {
					x.Hunts[i].Stop = at
				}
			}
			return nil
		})
	}
	return at
}

const (
	justStarted = 15.0  // a press this soon after a start means the hunt before it
	longAgo     = 600.0 // a press this long after a hunt has nothing to do with it
)

// huntAt finds the hunt a player means by pressing the key at t: the one being
// played, or the last one if it is over. -1 means none.
func huntAt(hunts []library.Hunt, t float64) int {
	cur, prev := -1, -1
	for i, h := range hunts {
		if h.Start > t {
			continue
		}
		if cur < 0 || h.Start > hunts[cur].Start {
			cur, prev = i, cur
		} else if prev < 0 || h.Start > hunts[prev].Start {
			prev = i
		}
	}
	over := func(i int) float64 { return t - math.Max(hunts[i].Done, hunts[i].End) }
	if cur >= 0 && prev >= 0 && t-hunts[cur].Start < justStarted && over(cur) < 0 && over(prev) < 120 {
		cur = prev
	}
	if cur >= 0 && over(cur) > longAgo {
		return -1
	}
	return cur
}

// whole marks a video as complete.
func whole(c []library.Clip, file string) []library.Clip {
	for i := range c {
		if c[i].File == file {
			c[i].Part = false
		}
	}
	return c
}

// saveMarked saves the hunts the player asked for while playing. Without a hunt
// at that moment, it saves the ten minutes before the key was pressed.
func (a *App) saveMarked(id string) {
	a.keeping.Lock()
	defer a.keeping.Unlock()
	s, ok := a.store.Get(id)
	if !ok || s.VideoGone {
		return
	}
	names, saved := a.questNames(), []string{}
	var failed error
	for i, m := range s.Marks {
		if !m.Save {
			continue
		}
		var c, part *library.Clip
		var err error
		for j, x := range s.Clips {
			if x.Part && x.Start <= m.T && m.T <= x.End+1 {
				part = &s.Clips[j] // made while the game was open, without the ending
			}
		}
		if k := huntAt(s.Hunts, m.T); k >= 0 {
			c, err = a.saveHunt(s, s.Hunts[k], names[s.Hunts[k].Quest])
		} else if part != nil {
			c = part // no hunt was found there, so what is there will do
			a.store.Update(id, func(x *library.Session) error { x.Clips = whole(x.Clips, c.File); return nil })
		} else {
			c, err = a.MakeClip(id, m.T-beforeKey, m.T+3, s.GameName+" saved moment")
		}
		if err != nil {
			a.Log.Printf("saving the hunt at %.0f s: %v", m.T, err)
			failed = errors.Join(failed, err)
			continue
		}
		if x, ok := a.store.Get(id); ok {
			s.Clips = x.Clips // two presses in one hunt make one video
		}
		if n := len(saved); n == 0 || saved[n-1] != c.Name {
			saved = append(saved, c.Name)
		}
		a.store.Update(id, func(x *library.Session) error {
			if i < len(x.Marks) && x.Marks[i].T == m.T {
				x.Marks[i].Save, x.Marks[i].Label = false, "Saved as a video"
			}
			return nil
		})
	}
	if len(saved) > 0 {
		a.notify("Saved as its own video", strings.Join(saved, "\n"))
	}
	if failed != nil {
		a.notify("A hunt could not be saved", "Open the recording and choose Save this hunt.")
	}
	a.changed()
}
