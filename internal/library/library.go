// Package library stores recordings, the hunts found in them and the player's
// settings as plain files.
//
// Every recording has its own folder with the video and a session.json, so a
// folder can be moved, copied or backed up on its own.
package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/monsters"
	"huntrecorder/internal/recorder"
	"huntrecorder/internal/vision"
)

// Session states.
const (
	StateRecording = "recording"
	StateAnalysing = "analysing"
	StateReady     = "ready"
	StateFailed    = "failed" // the video is fine, the analysis is not
)

// Mark is a bookmark set while playing or reviewing.
type Mark struct {
	T     float64 `json:"t"`
	Label string  `json:"label"`
	Save  bool    `json:"save,omitempty"` // the hunt here is still to be saved as its own video
}

// FinishSave clears a pending save while preserving labels edited during export.
func (m *Mark) FinishSave() {
	if m.Save && m.Label == "Save this hunt" {
		m.Label = "Saved as a video"
	}
	m.Save = false
}

// Hunt is one attempt at a quest, as stored and shown.
type Hunt struct {
	SuggestedMs int              `json:"suggestedMs,omitempty"`
	ID          string           `json:"id"`
	Outcome     string           `json:"outcome"`
	Quest       string           `json:"quest,omitempty"` // id in the quest book
	Weapon      string           `json:"weapon,omitempty"`
	ClearMs     int              `json:"clearMs,omitempty"`
	Start       float64          `json:"start"`
	End         float64          `json:"end"`
	Results     float64          `json:"results,omitempty"`
	Done        float64          `json:"done,omitempty"`
	Stop        float64          `json:"stop,omitempty"` // when the result pages are gone and the screen is blank
	Exact       bool             `json:"exact"`
	Conf        float64          `json:"conf,omitempty"`
	Stars       int              `json:"stars,omitempty"`
	Faints      int              `json:"faints"` // -1 unknown
	Party       int              `json:"party"`  // -1 unknown
	Hits        []analyze.Hit    `json:"hits"`
	Down        []analyze.Faint  `json:"down,omitempty"` // when the hunter fainted
	Seen        float64          `json:"healthSeen"`
	Note        string           `json:"note,omitempty"`
	Edited      bool             `json:"edited,omitempty"`  // values corrected by hand
	Manual      bool             `json:"manual,omitempty"`  // added by hand
	Guessed     bool             `json:"guessed,omitempty"` // the quest is assumed from the next clear
	NamePic     string           `json:"namePic,omitempty"`
	ReadName    string           `json:"readName,omitempty"` // what text recognition saw
	Sig         vision.Signature `json:"sig"`
}

// Capture holds the settings in effect when the recorder started. Imports
// and older sessions do not have recorder counters or a known frame cap.
type Capture struct {
	Limit    int              `json:"limit"`
	Sound    bool             `json:"sound"`
	Mic      bool             `json:"mic"`
	OffsetMs int              `json:"offsetMs"`
	Totals   *recorder.Totals `json:"totals,omitempty"`
}

// Session is one recording.
type Session struct {
	Recovery  string          `json:"recovery,omitempty"`
	Dismissed []string        `json:"dismissed,omitempty"`
	Capture   *Capture        `json:"capture,omitempty"`
	Timing    *analyze.Timing `json:"timing,omitempty"`
	Audio     string          `json:"audio,omitempty"`
	ID        string          `json:"id"`
	Game      string          `json:"game"`
	GameName  string          `json:"gameName"`
	Source    string          `json:"source"` // recorded or imported
	File      string          `json:"file"`   // relative to the folder, or absolute for imports
	Began     time.Time       `json:"began"`
	Duration  float64         `json:"duration"`
	Width     int             `json:"width"`
	Height    int             `json:"height"`
	Size      int64           `json:"size"`
	State     string          `json:"state"`
	Error     string          `json:"error,omitempty"`
	Pipeline  string          `json:"pipeline,omitempty"`
	Marks     []Mark          `json:"marks"`
	Hunts     []Hunt          `json:"hunts"`
	Clips     []Clip          `json:"clips"`
	Warnings  []string        `json:"warnings,omitempty"`
	Rules     int             `json:"rules,omitempty"`     // which version of the rules the hunts were told apart by
	Analysed  bool            `json:"analysed"`            // hunts have been looked for
	Keep      bool            `json:"keep,omitempty"`      // never delete the video by itself
	VideoGone bool            `json:"videoGone,omitempty"` // deleted, but its hunts still count
	Dir       string          `json:"-"`
}

// Clip is an exported piece of a recording.
type Clip struct {
	File  string    `json:"file"`
	Name  string    `json:"name"`
	Start float64   `json:"start"`
	End   float64   `json:"end"`
	Made  time.Time `json:"made"`
	Size  int64     `json:"size"`
	Part  bool      `json:"part,omitempty"` // saved while the hunt went on; its ending is still to be added
	Old   bool      `json:"old,omitempty"`  // a complete video took its place, but the file was in use and is still there
}

// Video returns the full path of the recording.
func (s *Session) Video() string {
	if filepath.IsAbs(s.File) {
		return s.File
	}
	return filepath.Join(s.Dir, s.File)
}

// Timeline holds the once-per-second measurements behind the review graphs.
type Timeline struct {
	T      []float64 `json:"t"`
	Health []float64 `json:"health"` // -1 when the gauge is hidden
	Motion []float64 `json:"motion"`
	Loud   []float64 `json:"loud"` // one value per second
}

// Quest is an entry of the quest book: a name and how it looks on screen.
type Quest struct {
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Monster string             `json:"monster,omitempty"`
	Rank    string             `json:"rank,omitempty"` // tempered, arch or normal if the player chose it, "" to go by the name
	Stars   int                `json:"stars,omitempty"`
	Named   bool               `json:"named"` // named or confirmed by the player
	Sigs    []vision.Signature `json:"sigs"`
}

// Store is the whole library.
type Store struct {
	mu       sync.RWMutex
	Root     string   // where recordings go
	roots    []string // Root and the folders used before
	data     string   // settings and the quest book
	sessions map[string]*Session
	quests   []*Quest
}

// Open loads every recording under root and any folders used before.
func Open(root string, older []string, data string) (*Store, error) {
	for _, d := range []string{root, data} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, fmt.Errorf("cannot use the folder %s: %w", d, err)
		}
	}
	s := &Store{Root: root, roots: append([]string{root}, older...), data: data, sessions: map[string]*Session{}}
	book := filepath.Join(data, "quests.json")
	if err := readJSON(book, &s.quests); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Damaged, for example by a power cut. Set it aside instead of not starting.
		os.Rename(book, book+".damaged")
		s.quests = nil
	}
	for _, r := range append([]string{root}, older...) {
		s.scan(r)
	}
	s.respell()
	return s, nil
}

// respell puts right what text recognition misread in the name of a known
// quest, for hunts from before it was known. A name the player typed stays.
func (s *Store) respell() {
	read := map[string]bool{}
	for _, x := range s.sessions {
		for i := range x.Hunts {
			h := &x.Hunts[i]
			if n := monsters.Respell(h.ReadName); n != "" {
				read[h.ReadName], h.ReadName = true, n
			}
		}
	}
	changed := false
	for _, q := range s.quests {
		if n := monsters.Respell(q.Name); n != "" && (!q.Named || read[q.Name]) {
			q.Name, changed = n, true
			if q.Monster == "" {
				if m := monsters.OfQuest(n); m != nil {
					q.Monster = m.ID
				}
			}
		}
	}
	if changed {
		s.saveQuests()
	}
}

func (s *Store) scan(root string) {
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		f := filepath.Join(root, e.Name(), "session.json")
		if !e.IsDir() {
			continue
		}
		var x Session
		if readJSON(f, &x) != nil || x.ID == "" {
			var ok bool
			if x, ok = rebuild(filepath.Dir(f)); !ok {
				continue
			}
		}
		x.Dir = filepath.Dir(f)
		s.contain(&x, root)
		if s.sessions[x.ID] == nil {
			s.sessions[x.ID] = &x
		}
	}
}

// OwnClip tells whether a file lies where this app puts saved videos.
func (s *Store) OwnClip(file string) bool {
	for _, r := range s.roots {
		if strings.EqualFold(filepath.Dir(filepath.Clean(file)), filepath.Join(r, "Clips")) {
			return true
		}
	}
	return false
}

// contain keeps the notes of a recording from leading the app to delete files
// outside its own folders, since a folder may come from somebody else. An
// imported video may be anywhere, but the app never deletes or changes those.
func (s *Store) contain(x *Session, root string) {
	if x.Source != "imported" && x.File != "" && !plainName(x.File) {
		x.File = "recording.mkv"
	}
	for i := range x.Clips {
		c := &x.Clips[i]
		if s.OwnClip(c.File) {
			continue
		}
		// If the whole folder was moved, the video is now next to it. A video that
		// is marked as replaced would be cleared away without asking, so not here.
		if n := baseName(c.File); plainName(n) {
			if f := filepath.Join(root, "Clips", n); fileExists(f) {
				c.File, c.Old, c.Part = f, false, false
			}
		}
	}
}

func fileExists(f string) bool { st, err := os.Stat(f); return err == nil && !st.IsDir() }

// baseName is the last part of a path, whichever way its slashes lean.
func baseName(p string) string { return p[strings.LastIndexAny(p, `/\`)+1:] }

func plainName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, `/\:"`)
}

// rebuild makes a new entry for a recording whose notes are missing or damaged.
// It is treated like one that was cut short, so it gets analysed again.
func rebuild(dir string) (Session, bool) {
	st, err := os.Stat(filepath.Join(dir, "recording.mkv"))
	if err != nil {
		return Session{}, false
	}
	name, began := filepath.Base(dir), st.ModTime()
	if len(name) > 20 {
		if t, err := time.ParseInLocation("2006-01-02 15.04.05", name[:19], time.Local); err == nil {
			name, began = name[20:], t
		}
	}
	return Session{ID: fmt.Sprintf("s%x", began.UnixNano()/1e6), Game: "wilds", GameName: name, Source: "recorded", File: "recording.mkv", Began: began,
		State: StateRecording, Marks: []Mark{}, Hunts: []Hunt{}, Clips: []Clip{}, Warnings: []string{"The notes of this recording were damaged and have been made again from the video."}}, true
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// WriteJSON replaces a file in one step, so a crash can never leave half of it.
func WriteJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// New creates a session folder.
func (s *Store) New(game, gameName, source string, began time.Time) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	base := began.Format("2006-01-02 15.04.05") + " " + cleanName(gameName)
	dir := filepath.Join(s.Root, base)
	for i := 2; ; i++ {
		err := os.Mkdir(dir, 0o755)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) || i > 50 {
			return nil, err
		}
		dir = filepath.Join(s.Root, fmt.Sprintf("%s (%d)", base, i))
	}
	x := &Session{ID: fmt.Sprintf("s%x", began.UnixNano()/1e6), Game: game, GameName: gameName, Source: source, Began: began,
		State: StateRecording, Dir: dir, Marks: []Mark{}, Hunts: []Hunt{}, Clips: []Clip{}}
	for s.sessions[x.ID] != nil {
		x.ID += "x"
	}
	s.sessions[x.ID] = x
	return clone(x), s.save(x)
}

func cleanName(n string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return -1
		}
		return r
	}, n)
}

func (s *Store) save(x *Session) error { return WriteJSON(filepath.Join(x.Dir, "session.json"), x) }

func clone(x *Session) *Session {
	c := *x
	if x.Capture != nil {
		capture := *x.Capture
		if capture.Totals != nil {
			totals := *capture.Totals
			capture.Totals = &totals
		}
		c.Capture = &capture
	}
	if x.Timing != nil {
		timing := *x.Timing
		c.Timing = &timing
	}
	c.Marks = append([]Mark{}, x.Marks...)
	c.Hunts = append([]Hunt{}, x.Hunts...)
	c.Dismissed = slices.Clone(x.Dismissed)
	c.Clips = append([]Clip{}, x.Clips...)
	c.Warnings = append([]string(nil), x.Warnings...)
	return &c
}

// RemoveHunts remembers dismissed detections during a rescan. A manual
// entry has no corresponding detector ID and can always be added again.
func (s *Session) RemoveHunts(ids ...string) bool {
	before := len(s.Hunts)
	s.Hunts = slices.DeleteFunc(s.Hunts, func(h Hunt) bool {
		if !slices.Contains(ids, h.ID) {
			return false
		}
		if !h.Manual && !slices.Contains(s.Dismissed, h.ID) {
			s.Dismissed = append(s.Dismissed, h.ID)
		}
		return true
	})
	return before != len(s.Hunts)
}

// Get returns a copy of a session.
func (s *Store) Get(id string) (*Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	x, ok := s.sessions[id]
	if !ok {
		return nil, false
	}
	return clone(x), true
}

// All returns copies of every session, newest first.
func (s *Store) All() []*Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Session, 0, len(s.sessions))
	for _, x := range s.sessions {
		out = append(out, clone(x))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Began.After(out[j].Began) })
	return out
}

// ErrNotFound is returned for unknown ids.
var ErrNotFound = errors.New("not found")

// Update changes a session and saves it.
func (s *Store) Update(id string, fn func(*Session) error) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.sessions[id]
	if !ok {
		return nil, ErrNotFound
	}
	c := clone(x)
	if err := fn(c); err != nil {
		return nil, err
	}
	if err := s.save(c); err != nil {
		return nil, err
	}
	s.sessions[id] = c
	return clone(c), nil
}

// Forget drops a session from memory after its folder has been removed.
func (s *Store) Forget(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, id)
}

// SaveTimeline stores the graphs of a session.
func (s *Store) SaveTimeline(x *Session, t *Timeline) error {
	return WriteJSON(filepath.Join(x.Dir, "timeline.json"), t)
}

// LoadTimeline reads them back.
func (s *Store) LoadTimeline(x *Session) (*Timeline, error) {
	var t Timeline
	return &t, readJSON(filepath.Join(x.Dir, "timeline.json"), &t)
}

// Quests returns a copy of the quest book.
func (s *Store) Quests() []Quest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Quest, len(s.quests))
	for i, q := range s.quests {
		out[i] = *q
	}
	return out
}

func (s *Store) saveQuests() error { return WriteJSON(filepath.Join(s.data, "quests.json"), s.quests) }

// KnownQuest looks up a title without creating a quest or teaching the book
// a new spelling. Without text, require a single matching named quest.
func (s *Store) KnownQuest(sig vision.Signature, stars int) (id, name string) {
	if len(sig.Bits) == 0 {
		return "", ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, q := range s.quests {
		if q.Name == "" || stars > 0 && q.Stars > 0 && stars != q.Stars {
			continue
		}
		for _, k := range q.Sigs {
			if k.Similarity(sig) >= analyze.SameTitle {
				if id != "" {
					return "", ""
				}
				id, name = q.ID, q.Name
				break
			}
		}
	}
	return id, name
}

// MatchQuest finds the quest a result belongs to, first by how the name looks
// and then by the text that was read, and adds a new entry when there is none.
func (s *Store) MatchQuest(sig vision.Signature, hasSig bool, stars int, text string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if hasSig {
		var best *Quest
		top := analyze.SameTitle
		for _, q := range s.quests {
			if stars > 0 && q.Stars > 0 && stars != q.Stars {
				continue // the same name at another difficulty is another quest
			}
			for _, k := range q.Sigs {
				if v := k.Similarity(sig); v >= top {
					best, top = q, v
				}
			}
		}
		if best != nil {
			changed := false
			if top < 0.86 && len(best.Sigs) < 6 { // learn a second look of the same name
				best.Sigs = append(best.Sigs, sig)
				changed = true
			}
			if best.Name == "" && text != "" {
				best.Name, changed = text, true
				if m := monsters.OfQuest(text); m != nil {
					best.Monster = m.ID
				}
			}
			if changed {
				return best.ID, s.saveQuests()
			}
			return best.ID, nil
		}
	}
	if text != "" {
		for _, q := range s.quests {
			if q.Name != "" && monsters.Fold(q.Name) == monsters.Fold(text) && (stars == 0 || q.Stars == 0 || q.Stars == stars) {
				if hasSig && len(q.Sigs) < 6 {
					q.Sigs = append(q.Sigs, sig)
				}
				return q.ID, s.saveQuests()
			}
		}
	}
	if !hasSig && text == "" {
		return "", nil
	}
	q := &Quest{ID: fmt.Sprintf("q%x", time.Now().UnixNano()), Name: text, Stars: stars}
	if hasSig {
		q.Sigs = []vision.Signature{sig}
	}
	if m := monsters.OfQuest(text); m != nil {
		q.Monster = m.ID
	}
	s.quests = append(s.quests, q)
	return q.ID, s.saveQuests()
}

// QuestEdit is what a player may change about a quest. nil leaves a value as it is.
type QuestEdit struct {
	Name, Monster string
	Rank          *string
	Stars         *int
}

// NameQuest changes a quest. If another quest already has that name and
// difficulty the two are merged, and every hunt follows.
func (s *Store) NameQuest(id string, e QuestEdit) error {
	name, monster := strings.TrimSpace(e.Name), e.Monster
	s.mu.Lock()
	defer s.mu.Unlock()
	var q *Quest
	for _, x := range s.quests {
		if x.ID == id {
			q = x
		}
	}
	if q == nil {
		return ErrNotFound
	}
	q.Name, q.Named = name, name != ""
	if e.Rank != nil {
		q.Rank = *e.Rank
	}
	if e.Stars != nil && *e.Stars >= 0 && *e.Stars <= 10 {
		q.Stars = *e.Stars
	}
	q.Monster = strings.TrimSpace(monster) // an id from the list, or a name the player typed
	if q.Monster == "" {
		if m := monsters.OfQuest(name); m != nil {
			q.Monster = m.ID
		}
	}
	if name == "" {
		return s.saveQuests()
	}
	for i, x := range s.quests {
		if x == q || monsters.Fold(x.Name) != monsters.Fold(name) || (x.Stars != q.Stars && x.Stars > 0 && q.Stars > 0) {
			continue
		}
		q.Sigs = append(q.Sigs, x.Sigs...)
		if len(q.Sigs) > 8 {
			q.Sigs = q.Sigs[:8]
		}
		q.Stars = max(q.Stars, x.Stars)
		if q.Rank == "" {
			q.Rank = x.Rank
		}
		for _, ses := range s.sessions {
			dirty := false
			for j := range ses.Hunts {
				if ses.Hunts[j].Quest == x.ID {
					ses.Hunts[j].Quest, dirty = q.ID, true
				}
			}
			if dirty {
				if err := s.save(ses); err != nil {
					return err
				}
			}
		}
		s.quests = append(s.quests[:i], s.quests[i+1:]...)
		break
	}
	return s.saveQuests()
}

// Best returns the fastest clear of a quest with a weapon, ignoring one hunt.
func (s *Store) Best(quest, weapon, except string) (ms int, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ms = math.MaxInt
	for _, x := range s.sessions {
		for _, h := range x.Hunts {
			if h.Outcome == analyze.Clear && h.Quest == quest && h.Weapon == weapon && h.ID != except && h.ClearMs > 0 && h.ClearMs < ms {
				ms, ok = h.ClearMs, true
			}
		}
	}
	return
}
