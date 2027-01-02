package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/library"
	"huntrecorder/internal/monsters"
	"huntrecorder/internal/ocr"
	"huntrecorder/internal/platform"
)

// job is a recording waiting for, or in, analysis.
type job struct {
	id     string
	Stage  string
	Frac   float64
	force  bool // run even while the game is open
	active bool
	cancel context.CancelFunc
}

// Enqueue asks for a recording to be analysed. Unless forced, the work waits
// until the game is closed so that it never costs frames during a hunt.
func (a *App) Enqueue(id string, force bool) {
	a.mu.Lock()
	j := a.jobs[id]
	if j == nil {
		j = &job{id: id, Stage: "Waiting"}
		a.jobs[id] = j
		a.order = append(a.order, id)
	}
	j.force = j.force || force
	a.mu.Unlock()
	a.store.Update(id, func(x *library.Session) error {
		x.State, x.Error = library.StateAnalysing, ""
		return nil
	})
	a.nudge()
	a.changed()
}

func (a *App) nudge() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *App) worker() {
	var tidied time.Time
	for {
		j := a.nextJob()
		if j == nil {
			if time.Since(tidied) > 10*time.Minute || a.tidyNow.Swap(false) {
				tidied = time.Now()
				a.tidy()
			}
			select {
			case <-a.ctx.Done():
				return
			case <-a.wake:
			case <-time.After(5 * time.Second):
			}
			continue
		}
		ctx, cancel := context.WithCancel(a.ctx)
		a.mu.Lock()
		j.active, j.cancel = true, cancel
		a.mu.Unlock()
		stop := make(chan struct{})
		go a.yieldToGame(j, cancel, stop)
		err := a.analyse(ctx, j)
		close(stop)
		cancelled := ctx.Err() != nil && a.ctx.Err() == nil
		cancel()
		a.mu.Lock()
		j.active = false
		if cancelled {
			j.Stage, j.Frac = "Waiting for the game to close", 0
			a.mu.Unlock()
			a.changed()
			continue
		}
		delete(a.jobs, j.id)
		for i, id := range a.order {
			if id == j.id {
				a.order = append(a.order[:i], a.order[i+1:]...)
				break
			}
		}
		a.mu.Unlock()
		if err != nil && a.ctx.Err() == nil {
			a.Log.Printf("analysis of %s failed: %v", j.id, err)
			a.store.Update(j.id, func(x *library.Session) error {
				x.State, x.Error = library.StateFailed, err.Error()
				return nil
			})
		}
		a.changed()
	}
}

func (a *App) nextJob() *job {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tools == nil {
		return nil
	}
	for _, id := range a.order {
		j := a.jobs[id]
		if j.force || a.game == nil {
			return j
		}
		j.Stage = "Waiting for the game to close"
	}
	return nil
}

// yieldToGame interrupts an analysis when the player starts the game.
func (a *App) yieldToGame(j *job, cancel func(), stop chan struct{}) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			a.mu.Lock()
			busy := a.game != nil && !j.force
			a.mu.Unlock()
			if busy {
				cancel()
				return
			}
		}
	}
}

func (a *App) analyse(ctx context.Context, j *job) error {
	s, ok := a.store.Get(j.id)
	if !ok {
		return nil
	}
	a.mu.Lock()
	tools, set := a.tools, a.set
	a.mu.Unlock()
	if s.VideoGone {
		return errors.New("the video of this recording was deleted")
	}
	video := s.Video()
	var m ffmpeg.Media
	var err error
	if s.Recovery == recoveryPending {
		var status string
		m, status, err = recoverMedia(ctx, tools, s)
		if err != nil {
			a.Log.Printf("retry recovery of %s: %v", video, err)
			return errors.New("Recovery could not finish. Check the recording drive and retry.")
		}
		_, err = a.store.Update(s.ID, func(x *library.Session) error {
			x.Recovery, x.Duration, x.Width, x.Height, x.Size = status, m.Duration, m.Width, m.Height, m.Size
			return nil
		})
	} else {
		m, err = tools.Inspect(ctx, video)
	}
	if err != nil {
		return err
	}
	began := time.Now()
	last := time.Time{}
	step := func(stage string, f float64) {
		a.mu.Lock()
		j.Stage, j.Frac = stage, f
		a.mu.Unlock()
		if time.Since(last) > 400*time.Millisecond {
			last = time.Now()
			a.changedLight()
		}
	}
	step("Looking for hunts", 0)
	rep, err := analyze.Run(ctx, tools, video, m, step)
	if err != nil {
		return err
	}
	step("Listening", 0.985)
	loud, timing := analyze.Listen(ctx, tools, video, m.HasAudio, rep.Hunts)
	tl := &library.Timeline{T: []float64{}, Health: []float64{}, Motion: []float64{}, Loud: []float64{}}
	for _, x := range rep.Samples {
		h := -1.0
		if x.HasHealth {
			h = math.Round(x.Health*1000) / 1000
		}
		tl.T = append(tl.T, math.Round(x.T*100)/100)
		tl.Health = append(tl.Health, h)
		tl.Motion = append(tl.Motion, math.Round(x.Motion*10)/10)
	}
	for _, v := range loud {
		tl.Loud = append(tl.Loud, math.Round(v*1000)/1000)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := a.store.SaveTimeline(s, tl); err != nil {
		return err
	}

	step("Reading quest names", 0.99)
	pics := filepath.Join(s.Dir, "pictures")
	os.MkdirAll(pics, 0o755)
	hunts := make([]library.Hunt, len(rep.Hunts))
	var scans []string
	var scanOf []int
	for i, h := range rep.Hunts {
		x := library.Hunt{ID: fmt.Sprintf("%s-%d", s.ID, int(h.Start*10)), Outcome: h.Outcome, ClearMs: h.ClearMs, SuggestedMs: h.SuggestedMs, Start: h.Start, End: h.End,
			Results: h.Results, Done: h.Done, Stop: h.Stop, Exact: h.Exact, Conf: h.Conf, Stars: h.Stars, Faints: h.Faints, Party: h.Party, Hits: h.Hits, Down: h.Down, Seen: h.HealthSeen, Sig: h.Sig, Weapon: set.Weapon}
		if x.Hits == nil {
			x.Hits = []analyze.Hit{}
		}
		if h.Title == nil && h.Panel != nil { // the player can read it and type it in
			x.NamePic = fmt.Sprintf("result%d.png", i+1)
			savePNG(h.Panel, filepath.Join(pics, x.NamePic))
		}
		if h.Title != nil {
			x.NamePic = fmt.Sprintf("name%d.png", i+1)
			savePNG(h.Title, filepath.Join(pics, x.NamePic))
			p := filepath.Join(pics, fmt.Sprintf("scan%d.png", i+1))
			if ocr.Save(h.Title, p) == nil {
				scans, scanOf = append(scans, p), append(scanOf, i)
			}
		}
		hunts[i] = x
	}
	if len(scans) > 0 {
		text, err := ocr.Read(ctx, set.Language, scans)
		if err != nil {
			a.Log.Printf("quest names: %v", err)
		}
		for k, t := range text {
			hunts[scanOf[k]].ReadName = monsters.Correct(t, set.Language)
		}
		for _, p := range scans {
			os.Remove(p)
		}
	}
	for i := range hunts {
		h := &hunts[i]
		if h.Outcome == analyze.Clear || (h.Outcome == analyze.Failed || h.Outcome == analyze.NeedsReview) && h.ReadName != "" {
			q, err := a.store.MatchQuest(h.Sig, rep.Hunts[i].HasSig, h.Stars, h.ReadName)
			if err != nil {
				return err
			}
			h.Quest = q
		}
	}
	resolveAttempts(a.store, hunts)
	thumb := s.Duration * 0.3
	for _, h := range hunts {
		if h.Outcome == analyze.Clear {
			thumb = h.Start + (h.End-h.Start)*0.6
		}
	}
	for i := range hunts {
		h := &hunts[i]
		analyze.Snapshot(ctx, tools, video, h.Start+(h.End-h.Start)*0.6, 480, filepath.Join(pics, h.ID+".jpg"))
	}
	analyze.Snapshot(ctx, tools, video, thumb, 480, filepath.Join(pics, "cover.jpg"))
	if ctx.Err() != nil {
		return ctx.Err()
	}

	first := len(s.Hunts) == 0
	done, err := a.store.Update(s.ID, func(x *library.Session) error {
		x.Hunts = mergeHunts(x.Hunts, hunts, x.Dismissed)
		x.Timing, x.Audio = timing, audioStatus(m.HasAudio, loud)
		x.Duration, x.Width, x.Height, x.Size = m.Duration, m.Width, m.Height, m.Size
		x.State, x.Error, x.Analysed, x.Rules = library.StateReady, "", true, huntRules
		return nil
	})
	if err != nil {
		return err
	}
	a.Log.Printf("analysed %s: %d hunts in %.1f s", s.ID, len(hunts), time.Since(began).Seconds())
	if first && s.Source == "recorded" {
		a.announce(done)
	}
	step("Saving your hunts", 0.995)
	a.saveMarked(s.ID)
	return nil
}

// huntRules goes up when hunts are told apart better than before. 1: a failed
// quest that shows a time is no longer taken for a clear. 2: an emblem has to
// be on screen for more than a moment, and going back to camp is no failure.
// 3: quests given up are listed as such. 4: health is read in all its colours,
// faints are found, and a red monster is not taken for the frame of a failure.
// 5: every hit is measured in a close look. 6: no clear while the gauges are on
// screen, or after going back to the title screen. 7: quitting from the system
// menu during a hunt can be distinguished from an interrupted recording.
// 8: a time without a decisive result is offered for review.
const huntRules = 8

// doubtful tells whether a recording was analysed with older rules, so that it is
// worth doing again. What the player corrected stays.
func doubtful(s *library.Session) bool {
	// Existing failures do not record whether a failure emblem was seen.
	// Keep them intact until the player explicitly requests another scan.
	if s.Rules == 7 {
		return false
	}
	if s.Rules == 6 {
		// Only a final unfinished hunt can change under the exit-menu rule.
		if len(s.Hunts) == 0 || s.Hunts[len(s.Hunts)-1].Outcome != analyze.Unfinished {
			return false
		}
	}
	return s.State == library.StateReady && (s.Analysed || len(s.Hunts) > 0) && s.Rules < huntRules && !s.VideoGone
}

// Resolve failures after processing all readable results, so even a later
// clear in the same session can supply the name when OCR returned no text.
func resolveAttempts(store *library.Store, h []library.Hunt) {
	for i := range h {
		if h[i].Quest != "" {
			continue
		}
		if h[i].Outcome == analyze.Failed && len(h[i].Sig.Bits) > 0 {
			h[i].Quest, _ = store.KnownQuest(h[i].Sig, h[i].Stars)
			continue // An unmatched title shouldn't inherit an unrelated clear.
		}
		// Without a result title, a nearby clear may be the same quest retried.
		for j := i + 1; j < len(h); j++ {
			if h[j].Start-h[j-1].End > 180 {
				break
			}
			if h[j].Quest != "" {
				if h[j].Outcome == analyze.Clear {
					h[i].Quest, h[i].Guessed = h[j].Quest, true
				}
				break
			}
		}
	}
}

// mergeHunts keeps what the player corrected or added when a recording is
// analysed again.
func mergeHunts(old, fresh []library.Hunt, dismissed []string) []library.Hunt {
	fresh = slices.DeleteFunc(fresh, func(h library.Hunt) bool { return slices.Contains(dismissed, h.ID) })
	// Reserve exact matches before trying nearby starts, so a new detection
	// cannot take a confirmed result from the hunt immediately after it.
	reserved := make(map[string]bool, len(fresh))
	for _, h := range fresh {
		if h.ID != "" {
			reserved[h.ID] = true
		}
	}
	used := make([]bool, len(old))
	for i := range fresh {
		f := &fresh[i]
		match := -1
		closest := math.Inf(1)
		for j, o := range old {
			if used[j] || o.Manual || (reserved[o.ID] && o.ID != f.ID) {
				continue
			}
			if o.ID != "" && o.ID == f.ID {
				match = j
				break
			}
			distance := math.Abs(o.Start - f.Start)
			// When a start was inferred from a time, the same result panel
			// can be a better anchor than the newly detected start.
			if o.Results > 0 && f.Results > 0 && math.Abs(o.Results-f.Results) <= 2 {
				distance = math.Min(distance, math.Abs(o.Results-f.Results))
			}
			if distance <= 8 && distance < closest {
				match, closest = j, distance
			}
		}
		if match < 0 {
			continue
		}
		used[match] = true
		o := old[match]
		f.Weapon, f.Note = o.Weapon, o.Note
		if o.Edited {
			f.Quest, f.Guessed, f.Faints, f.Party, f.Edited = o.Quest, o.Guessed, o.Faints, o.Party, true
			// A name edit on a pending hunt must not block improved detection.
			if o.Outcome != analyze.NeedsReview && o.Outcome != analyze.Unfinished {
				f.ClearMs, f.Outcome, f.SuggestedMs = o.ClearMs, o.Outcome, 0
				if f.Exact && f.ClearMs > 0 {
					f.End = f.Start + float64(f.ClearMs)/1000
				}
			}
		}
	}
	for j, o := range old {
		if o.Manual || (!used[j] && o.Edited) {
			fresh = append(fresh, o)
		}
	}
	slices.SortStableFunc(fresh, func(a, b library.Hunt) int {
		return cmp.Compare(a.Start, b.Start)
	})
	return fresh
}

// announce tells the player how the session went.
func (a *App) announce(s *library.Session) {
	clears, bests := 0, []string{}
	names := a.questNames()
	for _, h := range s.Hunts {
		if h.Outcome != analyze.Clear {
			continue
		}
		clears++
		if h.Quest == "" || h.ClearMs == 0 {
			continue
		}
		// A personal best beats every other clear, including earlier today.
		if ms, ok := a.store.Best(h.Quest, h.Weapon, h.ID); ok && h.ClearMs < ms {
			n := names[h.Quest]
			if n == "" {
				n = "unnamed quest"
			}
			bests = append(bests, fmt.Sprintf("%s %s", n, FormatMs(h.ClearMs)))
		}
	}
	switch {
	case len(bests) > 0:
		a.notify("New personal best", strings.Join(bests, "\n"))
	case clears == 1:
		a.notify("1 clear ready to review", s.GameName)
	case clears > 1:
		a.notify(fmt.Sprintf("%d clears ready to review", clears), s.GameName)
	}
}

func (a *App) questNames() map[string]string {
	m := map[string]string{}
	for _, q := range a.store.Quests() {
		m[q.ID] = q.Name
	}
	return m
}

// FormatMs writes a clear time the way the game does: 08'27"05.
func FormatMs(ms int) string {
	return fmt.Sprintf(`%02d'%02d"%02d`, ms/60000, ms/1000%60, ms/10%100)
}

func savePNG(m interface{ ToPNG() ([]byte, error) }, path string) error {
	b, err := m.ToPNG()
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Import adds an existing video to the library without copying it.
func (a *App) Import(path string) (string, error) {
	a.mu.Lock()
	tools := a.tools
	a.mu.Unlock()
	if tools == nil {
		return "", errors.New("FFmpeg is not set up yet")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	for _, s := range a.store.All() {
		if strings.EqualFold(s.Video(), path) {
			return "", errors.New("that video is already in the library")
		}
	}
	m, err := tools.Inspect(a.ctx, path)
	if err != nil {
		return "", err
	}
	began := time.Now()
	if st, err := os.Stat(path); err == nil {
		began = st.ModTime().Add(-time.Duration(m.Duration * float64(time.Second)))
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	s, err := a.store.New("import", name, "imported", began)
	if err != nil {
		return "", err
	}
	a.store.Update(s.ID, func(x *library.Session) error {
		x.File, x.Duration, x.Width, x.Height, x.Size = path, m.Duration, m.Width, m.Height, m.Size
		return nil
	})
	a.Log.Printf("imported %s (%dx%d, %.0f s, %s)", path, m.Width, m.Height, m.Duration, m.Codec)
	a.Enqueue(s.ID, false)
	return s.ID, nil
}

// Delete moves a recording to the Recycle Bin. An imported video stays where it
// is; only the app's notes about it go.
func (a *App) Delete(id string) error {
	s, err := a.idle(id)
	if err != nil {
		return err
	}
	return a.remove(s, false)
}

func (a *App) remove(s *library.Session, forGood bool) error {
	id, drop := s.ID, platform.Recycle
	if forGood {
		drop = clearFolder
	}
	if s.Dir == "" || filepath.Clean(s.Dir) == filepath.Clean(a.store.Root) {
		return errors.New("this recording has no folder of its own")
	}
	if err := drop(s.Dir); err != nil {
		return err
	}
	a.mu.Lock()
	delete(a.jobs, id)
	for i, x := range a.order {
		if x == id {
			a.order = append(a.order[:i], a.order[i+1:]...)
			break
		}
	}
	a.mu.Unlock()
	a.store.Forget(id)
	a.changed()
	return nil
}

// ClipDir is where exported clips go.
func (a *App) ClipDir() string { return filepath.Join(a.store.Root, "Clips") }

// MakeClip copies part of a recording into an MP4 file without re-encoding.
func (a *App) MakeClip(id string, from, to float64, name string, olds ...library.Clip) (*library.Clip, error) {
	a.clips.Add(1)
	defer a.clips.Add(-1)
	s, ok := a.store.Get(id)
	if !ok {
		return nil, library.ErrNotFound
	}
	a.mu.Lock()
	tools := a.tools
	a.mu.Unlock()
	if tools == nil {
		return nil, errors.New("FFmpeg is not set up yet")
	}
	if s.VideoGone {
		return nil, errors.New("the video of this recording was deleted")
	}
	from, to = math.Max(0, from), math.Min(s.Duration, to)
	if to-from < 0.5 {
		return nil, errors.New("the clip is too short")
	}
	c, err := a.writeClip(name, olds, func(out string) error {
		if b, err := tools.Command(a.ctx, true, ClipArgs(s.Video(), from, to, out)...).CombinedOutput(); err != nil {
			return errors.New(strings.TrimSpace(string(b)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	c.Start, c.End = from, to
	_, err = a.store.Update(id, func(x *library.Session) error { replaceClips(x, olds, *c); return nil })
	go a.sweep()
	a.Log.Printf("clip %s (%.1f to %.1f s)", c.File, from, to)
	a.changed()
	return c, err
}

// addClip notes a new clip. One that had the same file is gone from the disk.
// replaceClips puts c in place of others. One whose file could not be deleted,
// because it is being watched, is hidden and dealt with later.
func replaceClips(x *library.Session, olds []library.Clip, c library.Clip) {
	for _, o := range olds {
		if _, err := os.Stat(o.File); err != nil || o.File == c.File {
			x.Clips = slices.DeleteFunc(x.Clips, func(k library.Clip) bool { return k.File == o.File })
			continue
		}
		for i := range x.Clips {
			if x.Clips[i].File == o.File {
				x.Clips[i].Part, x.Clips[i].Old = false, true
			}
		}
	}
	if c.File != "" {
		addClip(x, c)
	}
}

// removeFile is a variable so that tests can pretend a file is in use.
var removeFile = os.Remove

// sweep deletes replaced videos that were in use, and gives the complete ones
// their plain name.
func (a *App) sweep() {
	if !a.sweeping.TryLock() {
		return // already at it
	}
	defer a.sweeping.Unlock()
	for range 360 {
		left := false
		for _, s := range a.store.All() {
			for _, o := range s.Clips {
				if !o.Old {
					continue
				}
				if !a.store.OwnClip(o.File) {
					continue
				}
				if err := removeFile(o.File); err != nil && !errors.Is(err, os.ErrNotExist) {
					left = true
					continue
				}
				a.store.Update(s.ID, func(x *library.Session) error {
					replaceClips(x, []library.Clip{o}, library.Clip{})
					for i := range x.Clips {
						if c := &x.Clips[i]; c.Name == o.Name+" (2)" && a.store.OwnClip(c.File) && os.Rename(c.File, o.File) == nil {
							c.File, c.Name = o.File, o.Name
						}
					}
					return nil
				})
				a.changed()
			}
		}
		if !left {
			return
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func addClip(x *library.Session, c library.Clip) {
	x.Clips = append(slices.DeleteFunc(x.Clips, func(o library.Clip) bool { return o.File == c.File }), c)
}

// writeClip lets write fill a file and then gives it a free name, so nobody
// meets a video that is only half there. It takes the place of olds.
func (a *App) writeClip(name string, olds []library.Clip, write func(out string) error) (*library.Clip, error) {
	a.naming.Lock() // two clips made at once must not pick the same name
	defer a.naming.Unlock()
	dir := a.ClipDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(safeName(name))
	if name == "" {
		name = "Clip"
	}
	tmp := filepath.Join(dir, "being saved.tmp.mp4")
	if err := write(tmp); err != nil {
		os.Remove(tmp)
		return nil, fmt.Errorf("the video could not be made: %w", err)
	}
	for _, o := range olds {
		if !a.store.OwnClip(o.File) {
			continue
		}
		// A virus scanner may hold a new file for a moment.
		for try := 0; try < 6; try++ {
			if err := removeFile(o.File); err == nil || errors.Is(err, os.ErrNotExist) {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
	}
	out := filepath.Join(dir, name+".mp4")
	for i := 2; ; i++ {
		if _, err := os.Stat(out); errors.Is(err, os.ErrNotExist) {
			break
		}
		out = filepath.Join(dir, fmt.Sprintf("%s (%d).mp4", name, i))
	}
	if err := os.Rename(tmp, out); err != nil {
		os.Remove(tmp)
		return nil, fmt.Errorf("the video could not be made: %w", err)
	}
	st, err := os.Stat(out)
	if err != nil {
		return nil, err
	}
	return &library.Clip{File: out, Name: strings.TrimSuffix(filepath.Base(out), ".mp4"), Made: time.Now(), Size: st.Size()}, nil
}

// ClipArgs cuts at the keyframe just before the wanted start. Recordings have
// one every second, so at most a second is added.
func ClipArgs(in string, from, to float64, out string) []string {
	return []string{"-hide_banner", "-loglevel", "error", "-y", "-ss", fmt.Sprintf("%.3f", from), "-i", in, "-t", fmt.Sprintf("%.3f", to-from),
		"-map", "0:v:0", "-map", "0:a?", "-c", "copy", "-avoid_negative_ts", "make_zero", "-movflags", "+faststart", out}
}

func safeName(n string) string {
	n = strings.NewReplacer(`"`, ".", "'", ".", ":", ".").Replace(n)
	n = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>/\|?*`, r) {
			return -1
		}
		return r
	}, n)
	n = strings.Trim(n, " .")
	if r := []rune(n); len(r) > 120 {
		n = string(r[:120])
	}
	return n
}

// audioStatus describes the mixed track only. A positive waveform reading
// means at least one block exceeded the -50 dB floor used by readLoudness.
func audioStatus(hasAudio bool, loud []float64) string {
	if !hasAudio {
		return "missing"
	}
	if len(loud) == 0 {
		return "track"
	}
	for _, level := range loud {
		if level > 0 {
			return "present"
		}
	}
	return "quiet"
}
