package library

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"huntrecorder/internal/monsters"
)

// A backup is a zip file with every recording's notes and graphs and the quest
// book. Videos, pictures and settings are not in it.
type backup struct {
	Kind     string     `json:"kind"`
	Format   int        `json:"format"`
	App      string     `json:"app"`
	Made     time.Time  `json:"made"`
	Quests   []*Quest   `json:"quests"`
	Sessions []*Session `json:"sessions"`
}

const (
	backupKind = "hunt-recorder-backup"
	maxEntry   = 256 << 20
)

// ErrNoBackup is given for files that are something else.
var ErrNoBackup = errors.New("this file is not a Hunt Recorder backup")

// Backup writes everything that a lost drive would take with it, except videos.
func (s *Store) Backup(file, app string) (err error) {
	b := backup{Kind: backupKind, Format: 1, App: app, Made: time.Now()}
	for _, x := range s.All() {
		if x.State != StateRecording && len(x.Hunts) > 0 {
			b.Sessions = append(b.Sessions, x)
		}
	}
	s.mu.RLock()
	b.Quests = append(b.Quests, s.quests...)
	book, err := json.Marshal(b)
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	tmp := file + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(tmp)
		}
	}()
	z := zip.NewWriter(f)
	put := func(name string, data []byte) error {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write(data)
		}
		return err
	}
	if err = put("backup.json", book); err != nil {
		return err
	}
	for _, x := range b.Sessions {
		t, e := os.ReadFile(filepath.Join(x.Dir, "timeline.json"))
		if e != nil {
			continue // only the graphs are missing then
		}
		if err = put("timelines/"+x.ID+".json", t); err != nil {
			return err
		}
	}
	if err = z.Close(); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

var goodID = regexp.MustCompile(`^[0-9A-Za-z-]{2,60}$`)

// Restore adds what a backup holds and this library does not. Nothing that is
// already here is changed.
func (s *Store) Restore(file string) (added, known int, err error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return 0, 0, ErrNoBackup
	}
	defer z.Close()
	read := func(name string) ([]byte, error) {
		for _, f := range z.File {
			if f.Name != name {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer r.Close()
			b, err := io.ReadAll(io.LimitReader(r, maxEntry+1))
			if err == nil && len(b) > maxEntry {
				err = ErrNoBackup
			}
			return b, err
		}
		return nil, os.ErrNotExist
	}
	raw, err := read("backup.json")
	var b backup
	if err != nil || json.Unmarshal(raw, &b) != nil || b.Kind != backupKind {
		return 0, 0, ErrNoBackup
	}
	if b.Format > 1 {
		return 0, 0, errors.New("this backup was made by a newer version of Hunt Recorder")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := s.adoptQuests(b.Quests)
	if err != nil {
		return 0, 0, err
	}
	for _, x := range b.Sessions {
		if x == nil || !goodID.MatchString(x.ID) {
			continue
		}
		if s.sessions[x.ID] != nil {
			known++
			continue
		}
		hunts := []Hunt{}
		for _, h := range x.Hunts {
			if !goodID.MatchString(h.ID) {
				continue
			}
			if h.Quest != "" {
				h.Quest = ids[h.Quest]
			}
			h.NamePic = "" // pictures are not in a backup
			hunts = append(hunts, h)
		}
		x.Hunts, x.Clips, x.Marks, x.Warnings = hunts, []Clip{}, []Mark{}, nil
		x.State, x.Error, x.VideoGone, x.Size, x.Keep = StateReady, "", true, 0, false
		if x.Source != "imported" {
			x.Source = "recorded"
		}
		x.File = "recording.mkv"
		name := cleanName(x.GameName)
		if name == "" {
			name = "Restored"
		}
		dir := filepath.Join(s.Root, x.Began.Local().Format("2006-01-02 15.04.05")+" "+strings.TrimRight(name, ". "))
		for i := 2; ; i++ {
			e := os.Mkdir(dir, 0o755)
			if e == nil {
				break
			}
			if !errors.Is(e, os.ErrExist) || i > 50 {
				return added, known, e
			}
			dir = filepath.Join(s.Root, fmt.Sprintf("%s (%d)", x.Began.Local().Format("2006-01-02 15.04.05")+" "+strings.TrimRight(name, ". "), i))
		}
		x.Dir = dir
		if err := s.save(x); err != nil {
			return added, known, err
		}
		if t, e := read("timelines/" + x.ID + ".json"); e == nil {
			var tl Timeline
			if json.Unmarshal(t, &tl) == nil {
				WriteJSON(filepath.Join(dir, "timeline.json"), &tl)
			}
		}
		s.sessions[x.ID] = x
		added++
	}
	return added, known, nil
}

// adoptQuests adds the quests of a backup and says under which id each one is
// known here. The same quest may have been met on both computers.
func (s *Store) adoptQuests(in []*Quest) (map[string]string, error) {
	ids := map[string]string{}
	for _, q := range in {
		if q == nil || !goodID.MatchString(q.ID) {
			continue
		}
		var same *Quest
		for _, k := range s.quests {
			if k.ID == q.ID || q.Name != "" && monsters.Fold(k.Name) == monsters.Fold(q.Name) && (k.Stars == q.Stars || k.Stars == 0 || q.Stars == 0) {
				same = k
				break
			}
		}
		if same == nil {
			c := *q
			s.quests = append(s.quests, &c)
			ids[q.ID] = q.ID
			continue
		}
		ids[q.ID] = same.ID
		if same.Name == "" {
			same.Name, same.Named = q.Name, q.Named
		}
		if same.Monster == "" {
			same.Monster, same.Rank = q.Monster, q.Rank
		}
		if len(same.Sigs) == 0 {
			same.Sigs = q.Sigs
		}
	}
	return ids, s.saveQuests()
}
