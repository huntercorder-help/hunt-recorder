package app

import (
	"errors"
	"fmt"
	"math"
	"os"
	"time"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/library"
	"huntrecorder/internal/platform"
)

// DropVideo deletes the video of a recording but keeps its hunts, so the times
// and records stay. With clips set, the runs in it that are personal bests are
// saved as clips first; if that fails nothing is deleted.
func (a *App) DropVideo(id string, clips, forGood bool) error {
	s, err := a.idle(id)
	if err != nil {
		return err
	}
	if s.Source != "recorded" {
		return errors.New("an imported video is not deleted by this app")
	}
	if s.VideoGone {
		return nil
	}
	if len(s.Hunts) == 0 { // no times worth keeping an entry for
		return a.remove(s, forGood)
	}
	if clips {
		if err := a.clipBests(s); err != nil {
			return err
		}
	}
	remove := platform.Recycle
	if forGood {
		remove = os.Remove
	}
	if err := remove(s.Video()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_, err = a.store.Update(id, func(x *library.Session) error {
		x.VideoGone, x.Size = true, 0
		return nil
	})
	a.changed()
	return err
}

// idle returns a recording unless it is being recorded or analysed.
func (a *App) idle(id string) (*library.Session, error) {
	s, ok := a.store.Get(id)
	if !ok {
		return nil, library.ErrNotFound
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if (a.rec != nil && a.rec.id == id) || (a.jobs[id] != nil && a.jobs[id].active) {
		return nil, errors.New("this recording is still being worked on")
	}
	return s, nil
}

func (a *App) clipBests(s *library.Session) error {
	names := a.questNames()
	for _, h := range s.Hunts {
		if h.Outcome != analyze.Clear || h.ClearMs == 0 || h.Quest == "" {
			continue
		}
		if ms, ok := a.store.Best(h.Quest, h.Weapon, h.ID); ok && ms < h.ClearMs {
			continue
		}
		have := false
		for _, c := range s.Clips {
			if _, err := os.Stat(c.File); err == nil && c.Start <= h.Start && c.End >= h.End {
				have = true
			}
		}
		if have {
			continue
		}
		name := names[h.Quest]
		if name == "" {
			name = s.GameName
		}
		if _, err := a.MakeClip(s.ID, h.Start-3, math.Max(h.Done, h.End)+2, name+" "+FormatMs(h.ClearMs)); err != nil {
			return fmt.Errorf("nothing was deleted because the best run could not be saved: %w", err)
		}
	}
	return nil
}

// tidy deletes the videos of old recordings if the player has asked for that.
// It never runs while the game is open.
func (a *App) tidy() {
	a.mu.Lock()
	days, busy := a.set.KeepDays, a.game != nil || a.rec != nil || a.tools == nil
	a.mu.Unlock()
	if days <= 0 || busy {
		return
	}
	limit := time.Now().AddDate(0, 0, -days)
	for _, s := range a.store.All() {
		if s.Source != "recorded" || s.State != library.StateReady || s.Keep || s.VideoGone || s.Began.After(limit) {
			continue
		}
		if err := a.DropVideo(s.ID, true, true); err != nil {
			a.Log.Printf("deleting the old video of %s: %v", s.ID, err)
			continue
		}
		a.Log.Printf("deleted the video of %s, which is older than %d days", s.ID, days)
	}
}
