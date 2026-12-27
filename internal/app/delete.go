package app

import (
	"errors"
	"os"
	"slices"

	"huntrecorder/internal/library"
	"huntrecorder/internal/platform"
)

// DeleteClip moves a saved video to the Recycle Bin. Only files this app made
// itself can be named.
func (a *App) DeleteClip(file string) error {
	for _, s := range a.store.All() {
		if !slices.ContainsFunc(s.Clips, func(c library.Clip) bool { return c.File == file }) {
			continue
		}
		if !a.store.OwnClip(file) {
			a.Log.Printf("%s is not in a folder of this app, so only the entry goes", file)
		} else if _, err := os.Stat(file); err == nil {
			if err := platform.Recycle(file); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		_, err := a.store.Update(s.ID, func(x *library.Session) error {
			for _, c := range x.Clips {
				for i, m := range x.Marks {
					if c.File == file && c.Part && m.T >= c.Start && m.T <= c.End+1 {
						x.Marks[i].Save = false // or it would come back with its ending
					}
				}
			}
			x.Clips = slices.DeleteFunc(x.Clips, func(c library.Clip) bool { return c.File == file })
			return nil
		})
		return err
	}
	return library.ErrNotFound
}

// HuntRef names a hunt in a recording.
type HuntRef struct{ Session, Hunt string }

// DeleteHunts takes hunts out of the records. Videos are not touched.
func (a *App) DeleteHunts(refs []HuntRef) error {
	by := map[string][]string{}
	for _, r := range refs {
		by[r.Session] = append(by[r.Session], r.Hunt)
	}
	for id, hunts := range by {
		if _, err := a.store.Update(id, func(x *library.Session) error {
			x.Hunts = slices.DeleteFunc(x.Hunts, func(h library.Hunt) bool { return slices.Contains(hunts, h.ID) })
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
