package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/i18n"
	"huntrecorder/internal/library"
	"huntrecorder/internal/livefile"
	"huntrecorder/internal/monsters"
	"huntrecorder/internal/ocr"
)

const (
	beforeKey   = 600.0 // seconds saved when no hunt can be found around the key press
	hourAndMore = 90 * time.Minute
)

// keepNow answers the save key while the game is still open. It reads the
// recording's own file and nothing else. The video is made at once, up to the
// present moment. If the hunt or its result pages go on, the video is made
// again with the ending as soon as that is there. What is still open when the
// game closes is finished then.
func (a *App) keepNow(l *live, t float64) {
	began, wait := time.Now(), 2*time.Second
	for try := 1; time.Since(began) < hourAndMore; try++ {
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(wait):
		}
		a.mu.Lock()
		still := a.rec == l
		a.mu.Unlock()
		if !still {
			return // the usual way takes over
		}
		at := time.Now()
		done, err := a.keepLive(l, t)
		if done {
			return
		}
		if err != nil {
			a.Log.Printf("saving the hunt at %.0f s, try %d: %v", t, try, err)
			if try == 4 {
				a.tell("This hunt is saved later", "It becomes its own video after you close the game.")
				return
			}
		}
		// Soon after the key, look often: the player is on the result pages.
		// A press in the middle of a long hunt needs less attention, and a slow
		// PC gets more rest in between.
		wait = 6 * time.Second
		if time.Since(began) > 3*time.Minute {
			wait = 30 * time.Second
		}
		wait = max(wait, 6*time.Since(at))
		if time.Since(began) < 10*time.Second {
			wait = time.Second // the last seconds may not have reached the file yet
		}
	}
}

// keepLive makes or completes the video for a key press at t. It reports
// whether there is nothing left to do.
func (a *App) keepLive(l *live, t float64) (bool, error) {
	a.keeping.Lock()
	defer a.keeping.Unlock()
	a.clips.Add(1)
	defer a.clips.Add(-1)
	s, ok := a.store.Get(l.id)
	if !ok {
		return true, library.ErrNotFound
	}
	if !slices.ContainsFunc(s.Marks, func(m library.Mark) bool { return m.T == t && m.Save }) {
		return true, nil // another press in the same hunt has done it
	}
	a.mu.Lock()
	tools, look := a.tools, a.set.Analyse
	a.mu.Unlock()
	if tools == nil {
		return false, errors.New("FFmpeg is not set up yet")
	}
	f, err := os.Open(filepath.Join(s.Dir, "recording.mkv"))
	if err != nil {
		return false, err
	}
	defer f.Close()
	tail := func(seconds float64) (*livefile.Part, error) {
		size, err := f.Seek(0, io.SeekEnd) // the folder's own listing lags behind
		if err != nil {
			return nil, err
		}
		// Busy scenes take more room than the average, so read a little more.
		return livefile.Tail(f, size, int64(float64(size)/max(1, l.r.Elapsed().Seconds())*seconds*1.3))
	}
	ago := l.r.Elapsed().Seconds() - t
	plain := func(p *livefile.Part, part bool) (bool, error) {
		err := a.keepPart(p, s, max(0, t-beforeKey), max(t, min(p.End(), t+3)), s.GameName+" saved moment", part, nil)
		return err == nil && !part, err
	}
	if !look {
		p, err := tail(ago + beforeKey)
		if err != nil {
			return false, err
		}
		return plain(p, false)
	}
	for _, span := range []float64{20 * 60, 60 * 60} {
		p, err := tail(ago + span)
		if err != nil {
			return false, err
		}
		if p.End() < t {
			return false, nil // the moment of the key press has not reached the file yet
		}
		h, title, over, err := a.huntIn(p, s, t)
		if err != nil {
			a.Log.Printf("looking for the hunt at %.0f s: %v", t, err)
			h = nil
		}
		if h != nil && !h.Exact && p.Start() > 1 && span < 3600 {
			continue // it began before the part that was read
		}
		if h == nil {
			if len(partsOf(s.Clips, t-3, t)) > 0 {
				return false, err
			}
			return plain(p, true)
		}
		name := title
		if name == "" {
			name = s.GameName
		}
		if h.ClearMs > 0 {
			name += " " + FormatMs(h.ClearMs)
		}
		end := clipEnd(*h)
		// Without a blank screen, the result pages are over after a while.
		whole := over || h.Outcome != analyze.Unfinished && (h.Stop > 0 || p.End() > analyze.Over(h.Done, h.End)+analyze.AfterClear)
		for _, c := range s.Clips {
			if whole && covers(c, h.Start, end) { // the key was pressed again after it was saved
				a.store.Update(s.ID, func(x *library.Session) error {
					for i, m := range x.Marks {
						if m.T == t {
							x.Marks[i].Save, x.Marks[i].Label = false, "Saved as a video"
						}
					}
					return nil
				})
				a.tell("Saved as its own video", c.Name)
				a.changed()
				return true, nil
			}
		}
		parts := partsOf(s.Clips, h.Start, max(end, t))
		if whole && p.End() >= end {
			return true, a.keepPart(p, s, h.Start-4, end, name, false, parts)
		}
		if slices.ContainsFunc(parts, func(c library.Clip) bool { return c.End >= t }) {
			return false, nil // there is one to watch already; wait for the ending
		}
		return false, a.keepPart(p, s, h.Start-4, p.End(), name, true, parts)
	}
	return false, nil
}

// huntIn looks for the hunt a player means at t in a part of a recording.
// It also tells whether a later hunt has begun, which ends this one.
func (a *App) huntIn(p *livefile.Part, s *library.Session, t float64) (*library.Hunt, string, bool, error) {
	a.mu.Lock()
	tools, lang := a.tools, a.set.Language
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Minute)
	defer cancel()
	tmp := filepath.Join(s.Dir, "look.mkv")
	defer os.Remove(tmp)
	// One full picture a second is all the search needs, which keeps this light.
	r, began := p.Pictures(p.Start(), p.End()+1)
	cmd := tools.Command(ctx, true, "-hide_banner", "-loglevel", "error", "-y", "-f", "matroska", "-i", "pipe:0", "-map", "0:v:0", "-c", "copy", tmp)
	cmd.Stdin = r
	if b, err := cmd.CombinedOutput(); err != nil {
		return nil, "", false, fmt.Errorf("the recording could not be read: %s", strings.TrimSpace(string(b)))
	}
	m, err := tools.Inspect(ctx, tmp)
	if err != nil {
		return nil, "", false, err
	}
	rep, err := analyze.Run(ctx, tools, tmp, m, nil)
	if err != nil {
		return nil, "", false, err
	}
	hunts := make([]library.Hunt, len(rep.Hunts))
	for i, h := range rep.Hunts {
		x := library.Hunt{Outcome: h.Outcome, ClearMs: h.ClearMs, Exact: h.Exact, Start: h.Start + began, End: h.End + began}
		if h.Done > 0 {
			x.Done = h.Done + began
		}
		if h.Stop > 0 {
			x.Stop = h.Stop + began
		}
		hunts[i] = x
	}
	i := huntAt(stillOn(hunts, p.End()), t)
	if i < 0 {
		return nil, "", false, nil
	}
	title := ""
	if x := rep.Hunts[i]; x.Title != nil {
		scan := filepath.Join(s.Dir, "look.png")
		defer os.Remove(scan)
		text := ""
		if ocr.Save(x.Title, scan) == nil {
			if l, err := ocr.Read(ctx, lang, []string{scan}); err == nil && len(l) == 1 {
				text = monsters.Correct(l[0], lang)
			}
		}
		title = a.store.QuestName(x.Sig, x.HasSig, x.Stars)
		if title == "" {
			title = text
		}
	}
	return &hunts[i], title, slices.ContainsFunc(hunts, func(x library.Hunt) bool { return x.Start > max(t, hunts[i].Start) }), nil
}

// stillOn marks a hunt that goes on up to the end of what is recorded so far,
// which would otherwise look as if it had just ended there.
func stillOn(h []library.Hunt, end float64) []library.Hunt {
	h = slices.Clone(h)
	for i := range h {
		if h[i].Outcome == analyze.Unfinished && h[i].End > end-4 {
			h[i].End = math.Inf(1)
		}
	}
	return h
}

// keepPart writes a stretch of a running recording into its own video. It takes
// the place of earlier videos of the same hunt.
func (a *App) keepPart(p *livefile.Part, s *library.Session, from, to float64, name string, part bool, olds []library.Clip) error {
	r, began := p.Reader(from, to+1)
	c, err := a.writeClip(name, olds, func(out string) error {
		cmd := a.tools.Command(a.ctx, true, "-hide_banner", "-loglevel", "error", "-y", "-f", "matroska", "-i", "pipe:0",
			"-t", fmt.Sprintf("%.3f", to-began), "-map", "0:v:0", "-map", "0:a?", "-c", "copy", "-avoid_negative_ts", "make_zero", "-movflags", "+faststart", out)
		cmd.Stdin = r
		if b, err := cmd.CombinedOutput(); err != nil {
			return errors.New(strings.TrimSpace(string(b)))
		}
		return nil
	})
	if err != nil {
		return err
	}
	c.Start, c.End, c.Part = began, to, part
	_, err = a.store.Update(s.ID, func(x *library.Session) error {
		replaceClips(x, olds, *c)
		for i, m := range x.Marks {
			// Every press during the same hunt is answered by this one video.
			if !part && m.Save && m.T >= from && m.T <= to+30 {
				x.Marks[i].Save, x.Marks[i].Label = false, "Saved as a video"
			}
		}
		return nil
	})
	a.Log.Printf("saved %s (%.1f to %.1f s, more to come %v) while recording", c.File, c.Start, c.End, part)
	go a.sweep()
	if len(olds) == 0 {
		text := c.Name
		if part {
			text += "\n" + i18n.T("You can watch it now. The ending is added by itself.")
		}
		a.tell("Saved as its own video", text)
	}
	a.changed()
	return err
}
