package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/library"
	"huntrecorder/internal/livefile"
	"huntrecorder/internal/monsters"
	"huntrecorder/internal/ocr"
)

var errNotOver = errors.New("the hunt is not over yet")

// keepNow saves the hunt around the moment t while the game is still open. It
// reads the recording's own file and nothing else. If the hunt is not over
// after a while, it is left for when the game closes.
func (a *App) keepNow(l *live, t float64) {
	waits := []time.Duration{6 * time.Second, 15 * time.Second, 25 * time.Second, 60 * time.Second}
	var err error
	for i, wait := range waits {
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
		if err = a.keepLive(l, t, i == len(waits)-1); err == nil {
			return
		}
		a.Log.Printf("saving the hunt at %.0f s, try %d: %v", t, i+1, err)
		if !errors.Is(err, errNotOver) {
			break
		}
	}
	a.notify("This hunt is saved later", "It becomes its own video after you close the game.")
}

// keepLive makes one attempt. Without last, a hunt counts as not over until
// its clear time was shown and the screen went blank after the result pages.
func (a *App) keepLive(l *live, t float64, last bool) error {
	a.keeping.Lock()
	defer a.keeping.Unlock()
	a.clips.Add(1)
	defer a.clips.Add(-1)
	s, ok := a.store.Get(l.id)
	if !ok {
		return library.ErrNotFound
	}
	k := -1
	for i, m := range s.Marks {
		if m.T == t {
			k = i
		}
	}
	if k < 0 || !s.Marks[k].Save {
		return nil // already done
	}
	a.mu.Lock()
	tools, look := a.tools, a.set.Analyse
	a.mu.Unlock()
	if tools == nil {
		return errors.New("FFmpeg is not set up yet")
	}
	f, err := os.Open(filepath.Join(s.Dir, "recording.mkv"))
	if err != nil {
		return err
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

	if !look {
		p, err := tail(ago + 600)
		if err != nil {
			return err
		}
		return a.keepPart(p, s, k, max(0, t-600), t+3, s.GameName+" saved moment")
	}
	for _, span := range []float64{20 * 60, 60 * 60} {
		p, err := tail(ago + span)
		if err != nil {
			return err
		}
		h, title, err := a.huntIn(p, s, t)
		if err != nil {
			return err
		}
		if h == nil || h.Outcome == analyze.Unfinished {
			return errNotOver
		}
		if !h.Exact && p.Start() > 1 && span < 3600 {
			continue // it began before the part that was read
		}
		if !last && (h.Stop == 0 || h.Outcome == analyze.Clear && h.ClearMs == 0) {
			return errNotOver
		}
		name := title
		if name == "" {
			name = s.GameName
		}
		if h.ClearMs > 0 {
			name += " " + FormatMs(h.ClearMs)
		}
		return a.keepPart(p, s, k, h.Start-4, clipEnd(*h), name)
	}
	return errNotOver
}

// huntIn looks for the hunt a player means at t in a part of a recording.
func (a *App) huntIn(p *livefile.Part, s *library.Session, t float64) (*library.Hunt, string, error) {
	a.mu.Lock()
	tools, lang := a.tools, a.set.Language
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Minute)
	defer cancel()
	tmp := filepath.Join(s.Dir, "look.mkv")
	defer os.Remove(tmp)
	// One full picture a second is all the search needs, which keeps this light.
	r, began := p.Reader(p.Start(), p.End()+1)
	cmd := tools.Command(ctx, true, "-hide_banner", "-loglevel", "error", "-y", "-f", "matroska", "-i", "pipe:0", "-map", "0:v:0", "-c", "copy", "-bsf:v", "noise=drop=not(key)", tmp)
	cmd.Stdin = r
	if b, err := cmd.CombinedOutput(); err != nil {
		return nil, "", fmt.Errorf("the recording could not be read: %s", strings.TrimSpace(string(b)))
	}
	m, err := tools.Inspect(ctx, tmp)
	if err != nil {
		return nil, "", err
	}
	rep, err := analyze.Run(ctx, tools, tmp, m, nil)
	if err != nil {
		return nil, "", err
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
	i := huntAt(hunts, t)
	if i < 0 {
		return nil, "", nil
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
	return &hunts[i], title, nil
}

// keepPart writes a stretch of a running recording into its own video.
func (a *App) keepPart(p *livefile.Part, s *library.Session, mark int, from, to float64, name string) error {
	if p.End() < to {
		return errNotOver // that moment has not reached the file yet
	}
	r, began := p.Reader(from, to+1)
	c, err := a.writeClip(name, func(out string) error {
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
	c.Start, c.End = began, to
	_, err = a.store.Update(s.ID, func(x *library.Session) error {
		addClip(x, *c)
		for i, m := range x.Marks {
			// Every press during the same hunt is answered by this one video.
			if i == mark || m.Save && m.T >= from && m.T <= to+30 {
				x.Marks[i].Save, x.Marks[i].Label = false, "Saved as a video"
			}
		}
		return nil
	})
	a.Log.Printf("saved %s (%.1f to %.1f s) while recording", c.File, c.Start, c.End)
	a.notify("Saved as its own video", c.Name)
	a.changed()
	return err
}
