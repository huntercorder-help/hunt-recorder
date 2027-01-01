// Package server answers the user interface. It only listens on this PC, and
// every request needs a secret made fresh each time the app starts.
package server

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/app"
	"huntrecorder/internal/i18n"
	"huntrecorder/internal/library"
	"huntrecorder/internal/platform"
	"huntrecorder/internal/vision"
)

//go:embed dist
var dist embed.FS

// Server is the local web server behind the app window.
type Server struct {
	app   *app.App
	token string
	addr  string
	Show  func()
	links sync.Map // long addresses waiting for the browser
}

const cookie = "wr_key"

// Start begins listening and returns once the address is known.
func Start(a *app.App) (*Server, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	b := make([]byte, 24)
	rand.Read(b)
	s := &Server{app: a, token: hex.EncodeToString(b), addr: ln.Addr().String()}
	h := &http.Server{Handler: s.guard(s.routes()), ReadHeaderTimeout: 10 * time.Second}
	go h.Serve(ln)
	return s, nil
}

// URL opens the interface.
func (s *Server) URL() string { return "http://" + s.addr + "/?key=" + s.token }

// Token and Addr let a second copy of the program reach this one.
func (s *Server) Token() string { return s.token }
func (s *Server) Addr() string  { return s.addr }

func (s *Server) ok(v string) bool {
	return subtle.ConstantTimeCompare([]byte(v), []byte(s.token)) == 1
}

// guard rejects anything that does not come from the app's own window.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.addr { // stops web pages that point a domain name at this PC
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+s.addr {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if id, ok := strings.CutPrefix(r.URL.Path, "/out/"); ok && r.Method == http.MethodGet {
			s.out(w, r, id)
			return
		}
		if k := r.URL.Query().Get("key"); r.URL.Path == "/" && k != "" && s.ok(k) {
			http.SetCookie(w, &http.Cookie{Name: cookie, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		c, err := r.Cookie(cookie)
		if (err != nil || !s.ok(c.Value)) && !s.ok(r.Header.Get("X-Key")) {
			http.Error(w, "Open Hunt Recorder from its icon next to the clock.", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; media-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
		next.ServeHTTP(w, r)
	})
}

// leave opens a long address in the player's usual browser. Windows cuts long
// ones short, so the browser gets a short one that leads there for a minute.
func (s *Server) leave(to string) error {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	id := hex.EncodeToString(b)
	s.links.Store(id, to)
	time.AfterFunc(time.Minute, func() { s.links.Delete(id) })
	return platform.OpenLink("http://" + s.addr + "/out/" + id)
}

// out is the one thing a browser without the app's key can ask for. It only
// leads to an address the app has just made itself.
func (s *Server) out(w http.ResponseWriter, r *http.Request, id string) {
	to, ok := s.links.Load(id)
	if !ok {
		http.Error(w, "This link is no longer valid. Press the button in Hunt Recorder again.", http.StatusNotFound)
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, to.(string), http.StatusFound)
}

type handler func(r *http.Request) (any, error)

func (s *Server) routes() http.Handler {
	m := http.NewServeMux()
	a := s.app
	do := func(pattern string, h handler) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
			v, err := h(r)
			if r.Method != http.MethodGet && err == nil {
				a.Changed()
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			if err != nil {
				code := http.StatusBadRequest
				if errors.Is(err, library.ErrNotFound) {
					code = http.StatusNotFound
				}
				w.WriteHeader(code)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			if v == nil {
				v = map[string]bool{"ok": true}
			}
			json.NewEncoder(w).Encode(v)
		})
	}
	do("GET /api/state", func(r *http.Request) (any, error) { return a.State(), nil })
	do("POST /api/challenge", func(r *http.Request) (any, error) {
		g, err := body[app.ChallengeGoal](r)
		if err != nil {
			return nil, err
		}
		return nil, a.StartChallenge(g)
	})
	do("POST /api/challenge/{action}", func(r *http.Request) (any, error) {
		in, err := body[struct {
			Started  time.Time
			Revision int
		}](r)
		if err != nil {
			return nil, err
		}
		return nil, a.ChangeChallenge(r.PathValue("action"), in.Started, in.Revision)
	})
	do("GET /api/status", func(r *http.Request) (any, error) { return a.Status(), nil })
	m.HandleFunc("GET /api/events", s.events)

	do("POST /api/show", func(r *http.Request) (any, error) {
		if s.Show != nil {
			go s.Show()
		}
		return nil, nil
	})
	do("POST /api/record/start", func(r *http.Request) (any, error) { return nil, a.StartManual() })
	do("POST /api/record/stop", func(r *http.Request) (any, error) { go a.StopRecording(true); return nil, nil })
	do("POST /api/record/pause", func(r *http.Request) (any, error) {
		in, err := body[struct{ Paused bool }](r)
		if err == nil {
			a.SetPaused(in.Paused)
		}
		return nil, err
	})
	do("POST /api/bookmark", func(r *http.Request) (any, error) {
		in, err := body[struct{ Label string }](r)
		if err != nil {
			return nil, err
		}
		return nil, a.Bookmark(in.Label)
	})

	do("PUT /api/settings", func(r *http.Request) (any, error) {
		in, err := body[library.Settings](r)
		if err != nil {
			return nil, err
		}
		return nil, a.UpdateSettings(in)
	})
	do("POST /api/settings/reset", func(r *http.Request) (any, error) { return nil, a.ResetSettings() })
	do("POST /api/update/check", func(r *http.Request) (any, error) { a.UpdateNow(); return nil, nil })
	do("POST /api/update/back", func(r *http.Request) (any, error) { return nil, a.GoBack() })
	do("POST /api/backup", func(r *http.Request) (any, error) {
		p, err := platform.PickPath(platform.PickFolder, i18n.T("Choose where to put the backup"))
		if err != nil || p == "" {
			return map[string]string{"file": ""}, err
		}
		p, err = a.Backup(p)
		return map[string]string{"file": p}, err
	})
	do("POST /api/restore", func(r *http.Request) (any, error) {
		p, err := platform.PickPath(platform.PickBackup, i18n.T("Choose a backup"))
		if err != nil || p == "" {
			return map[string]any{"file": ""}, err
		}
		added, known, err := a.Restore(p)
		return map[string]any{"file": p, "added": added, "known": known}, err
	})
	do("POST /api/update/install", func(r *http.Request) (any, error) { return nil, a.InstallUpdate() })
	do("GET /api/devices", func(r *http.Request) (any, error) {
		out, in := a.SoundDevices()
		return map[string]any{"out": out, "in": in}, nil
	})
	do("POST /api/setup/install", func(r *http.Request) (any, error) { a.InstallTools(); return nil, nil })
	do("POST /api/setup/test", func(r *http.Request) (any, error) { return nil, a.RunTest(false) })
	do("POST /api/setup/auto", func(r *http.Request) (any, error) { return nil, a.RunTest(true) })
	do("POST /api/setup/language", func(r *http.Request) (any, error) { a.RecheckOCR(); return nil, nil })
	do("PUT /api/autostart", func(r *http.Request) (any, error) {
		in, err := body[struct{ On bool }](r)
		if err != nil {
			return nil, err
		}
		a.Log.Printf("start with Windows: %v", in.On)
		return nil, platform.SetAutoStart(in.On)
	})
	do("POST /api/report/issue", func(r *http.Request) (any, error) {
		in, err := body[struct{ What string }](r)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(in.What) == "" {
			return nil, errors.New("describe the problem first")
		}
		return nil, s.leave(a.IssueURL(in.What))
	})
	do("GET /api/diagnostics", func(r *http.Request) (any, error) { return map[string]string{"text": a.Diagnostics()}, nil })
	do("POST /api/pick", func(r *http.Request) (any, error) {
		in, err := body[struct{ Kind string }](r)
		if err != nil {
			return nil, err
		}
		kind, title := platform.PickVideo, "Choose a video of your hunts"
		if in.Kind == "folder" {
			kind, title = platform.PickFolder, "Choose where recordings are saved"
		}
		if in.Kind == "program" {
			kind, title = platform.PickProgram, "Choose the game's program file"
		}
		p, err := platform.PickPath(kind, i18n.T(title))
		return map[string]string{"path": p}, err
	})
	do("POST /api/import", func(r *http.Request) (any, error) {
		in, err := body[struct{ Path string }](r)
		if err != nil {
			return nil, err
		}
		id, err := a.Import(in.Path)
		return map[string]string{"id": id}, err
	})

	do("GET /api/sessions/{id}/timeline", func(r *http.Request) (any, error) {
		x, ok := a.Store().Get(r.PathValue("id"))
		if !ok {
			return nil, library.ErrNotFound
		}
		t, err := a.Store().LoadTimeline(x)
		if errors.Is(err, os.ErrNotExist) {
			return &library.Timeline{}, nil
		}
		return t, err
	})
	do("POST /api/sessions/{id}/analyse", func(r *http.Request) (any, error) {
		if _, ok := a.Store().Get(r.PathValue("id")); !ok {
			return nil, library.ErrNotFound
		}
		a.Enqueue(r.PathValue("id"), true)
		return nil, nil
	})
	do("POST /api/sessions/{id}/marks", func(r *http.Request) (any, error) {
		in, err := body[struct {
			T     *float64
			Label string
		}](r)
		if err != nil {
			return nil, err
		}
		_, err = a.Store().Update(r.PathValue("id"), func(x *library.Session) error {
			if in.T == nil || *in.T < 0 || *in.T > x.Duration {
				return errors.New("Invalid bookmark time")
			}
			label := strings.TrimSpace(in.Label)
			for _, m := range x.Marks {
				if m.T == *in.T && m.Label == label {
					return nil
				}
			}
			x.Marks = append(x.Marks, library.Mark{T: *in.T, Label: label})
			return nil
		})
		return nil, err
	})
	do("PATCH /api/sessions/{id}/marks/{index}", func(r *http.Request) (any, error) {
		index, err := strconv.Atoi(r.PathValue("index"))
		if err != nil {
			return nil, err
		}
		in, err := body[struct {
			T        *float64
			Previous *string
			Label    *string
		}](r)
		if err != nil {
			return nil, err
		}
		_, err = a.Store().Update(r.PathValue("id"), func(x *library.Session) error {
			if in.T == nil || in.Previous == nil || in.Label == nil {
				return errors.New("the request could not be understood")
			}
			if index < 0 || index >= len(x.Marks) || x.Marks[index].T != *in.T || x.Marks[index].Label != *in.Previous {
				return errors.New("Bookmark changed. Reopen it and try again.")
			}
			x.Marks[index].Label = strings.TrimSpace(*in.Label)
			return nil
		})
		return nil, err
	})
	do("PUT /api/sessions/{id}/marks", func(r *http.Request) (any, error) {
		in, err := body[[]library.Mark](r)
		if err != nil {
			return nil, err
		}
		_, err = a.Store().Update(r.PathValue("id"), func(x *library.Session) error { x.Marks = in; return nil })
		return nil, err
	})
	do("DELETE /api/sessions/{id}", func(r *http.Request) (any, error) { return nil, a.Delete(r.PathValue("id")) })
	do("DELETE /api/sessions/{id}/video", func(r *http.Request) (any, error) {
		return nil, a.DropVideo(r.PathValue("id"), r.URL.Query().Get("clips") == "1", false)
	})
	do("PATCH /api/sessions/{id}", func(r *http.Request) (any, error) {
		in, err := body[struct{ Keep bool }](r)
		if err != nil {
			return nil, err
		}
		_, err = a.Store().Update(r.PathValue("id"), func(x *library.Session) error { x.Keep = in.Keep; return nil })
		return nil, err
	})
	do("POST /api/sessions/{id}/clips", func(r *http.Request) (any, error) {
		in, err := body[struct {
			Start, End float64
			Name       string
		}](r)
		if err != nil {
			return nil, err
		}
		return a.MakeClip(r.PathValue("id"), in.Start, in.End, in.Name)
	})
	do("POST /api/sessions/{id}/hunts/{hunt}/save", func(r *http.Request) (any, error) {
		return a.SaveHunt(r.PathValue("id"), r.PathValue("hunt"))
	})
	do("POST /api/record/keep", func(r *http.Request) (any, error) { return nil, a.KeepHunt() })
	do("POST /api/sessions/{id}/hunts", func(r *http.Request) (any, error) {
		in, err := body[struct {
			Start, End float64
			ClearMs    int
			Quest      string
		}](r)
		if err != nil {
			return nil, err
		}
		return nil, a.AddHunt(r.PathValue("id"), in.Start, in.End, in.ClearMs, in.Quest)
	})
	do("PATCH /api/sessions/{id}/hunts/{hunt}", func(r *http.Request) (any, error) {
		in, err := body[struct {
			Weapon  *string
			ClearMs *int
			Quest   *string
			Faints  *int
			Note    *string
			Outcome *string
		}](r)
		if err != nil {
			return nil, err
		}
		return nil, a.UpdateHunt(r.PathValue("id"), r.PathValue("hunt"), func(h *library.Hunt) error {
			if in.Weapon != nil {
				h.Weapon = *in.Weapon
			}
			if in.Note != nil {
				h.Note = *in.Note
			}
			if in.ClearMs != nil {
				if *in.ClearMs > 0 && ((in.Outcome == nil && h.Outcome != analyze.Clear) || (in.Outcome != nil && *in.Outcome != analyze.Clear)) {
					return errors.New("only a completed hunt can have a clear time")
				}
				if *in.ClearMs < 0 || *in.ClearMs > 3600_000 {
					return errors.New("that clear time is not possible")
				}
				h.ClearMs, h.Edited = *in.ClearMs, true
				if h.Exact && h.ClearMs > 0 {
					h.End = h.Start + float64(h.ClearMs)/1000
				}
			}
			if in.Quest != nil {
				h.Quest, h.Guessed, h.Edited = *in.Quest, false, true
			}
			if in.Faints != nil {
				if *in.Faints < -1 || *in.Faints > 9 {
					return errors.New("invalid faint count")
				}
				h.Faints, h.Edited = *in.Faints, true
			}
			if in.Outcome != nil {
				if !slices.Contains([]string{analyze.Clear, analyze.Failed, analyze.GaveUp, analyze.Unfinished}, *in.Outcome) {
					return errors.New("unknown result")
				}
				h.Outcome, h.Edited, h.SuggestedMs = *in.Outcome, true, 0
				if h.Outcome != analyze.Clear {
					h.ClearMs = 0
				}
			}
			return nil
		})
	})
	do("POST /api/hunts/delete", func(r *http.Request) (any, error) {
		in, err := body[[]app.HuntRef](r)
		if err != nil {
			return nil, err
		}
		return nil, a.DeleteHunts(in)
	})
	do("POST /api/clips/delete", func(r *http.Request) (any, error) {
		in, err := body[struct{ File string }](r)
		if err != nil {
			return nil, err
		}
		return nil, a.DeleteClip(in.File)
	})
	do("DELETE /api/sessions/{id}/hunts/{hunt}", func(r *http.Request) (any, error) {
		_, err := a.Store().Update(r.PathValue("id"), func(x *library.Session) error {
			if x.RemoveHunts(r.PathValue("hunt")) {
				return nil
			}
			return library.ErrNotFound
		})
		return nil, err
	})
	do("POST /api/quests", func(r *http.Request) (any, error) {
		in, err := body[struct {
			Name  string
			Stars int
		}](r)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(in.Name) == "" {
			return nil, errors.New("the quest needs a name")
		}
		id, err := a.Store().MatchQuest(vision.Signature{}, false, in.Stars, strings.TrimSpace(in.Name))
		return map[string]string{"id": id}, err
	})
	do("PUT /api/quests/{id}", func(r *http.Request) (any, error) {
		in, err := body[library.QuestEdit](r)
		if err != nil {
			return nil, err
		}
		return nil, a.Store().NameQuest(r.PathValue("id"), in)
	})
	do("POST /api/open", func(r *http.Request) (any, error) {
		in, err := body[struct{ What, ID, File string }](r)
		if err != nil {
			return nil, err
		}
		switch in.What {
		case "clips":
			if _, err := os.Stat(a.ClipDir()); err != nil {
				return nil, platform.OpenFolder(a.Store().Root)
			}
			return nil, platform.OpenFolder(a.ClipDir())
		case "folder":
			return nil, platform.OpenFolder(a.Store().Root)
		case "session":
			x, ok := a.Store().Get(in.ID)
			if !ok {
				return nil, library.ErrNotFound
			}
			return nil, platform.Reveal(x.Video())
		case "clip":
			// Only files the app itself exported can be shown.
			for _, x := range a.Store().All() {
				for _, c := range x.Clips {
					if c.File == in.File {
						return nil, platform.Reveal(c.File)
					}
				}
			}
			return nil, library.ErrNotFound
		case "logs":
			return nil, platform.OpenFolder(a.Data)
		}
		return nil, fmt.Errorf("cannot open %q", in.What)
	})

	m.HandleFunc("GET /media/{id}", func(w http.ResponseWriter, r *http.Request) {
		x, ok := a.Store().Get(r.PathValue("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		serveVideo(w, r, x.Video())
	})
	m.HandleFunc("GET /media/{id}/clip/{n}", func(w http.ResponseWriter, r *http.Request) {
		x, ok := a.Store().Get(r.PathValue("id"))
		n, err := strconv.Atoi(r.PathValue("n"))
		if !ok || err != nil || n < 0 || n >= len(x.Clips) {
			http.NotFound(w, r)
			return
		}
		serveVideo(w, r, x.Clips[n].File)
	})
	m.HandleFunc("GET /media/test", func(w http.ResponseWriter, r *http.Request) { serveVideo(w, r, a.TestPath()) })
	m.HandleFunc("GET /pictures/{id}/{name}", func(w http.ResponseWriter, r *http.Request) {
		x, ok := a.Store().Get(r.PathValue("id"))
		name := r.PathValue("name")
		if !ok || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(x.Dir, "pictures", name))
	})

	sub, _ := fs.Sub(dist, "dist")
	files := http.FileServer(http.FS(sub))
	m.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	return m
}

func serveVideo(w http.ResponseWriter, r *http.Request, path string) {
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mov", ".m4v":
		w.Header().Set("Content-Type", "video/mp4")
	default:
		w.Header().Set("Content-Type", "video/webm") // Edge and Chrome read Matroska under this name
	}
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	c, stop := s.app.Subscribe()
	defer stop()
	fmt.Fprint(w, "data: state\n\n")
	fl.Flush()
	keep := time.NewTicker(15 * time.Second)
	defer keep.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case m := <-c:
			fmt.Fprintf(w, "data: %s\n\n", m)
			fl.Flush()
		case <-keep.C:
			fmt.Fprint(w, ": still here\n\n")
			fl.Flush()
		}
	}
}

func body[T any](r *http.Request) (T, error) {
	var v T
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		return v, errors.New("the request could not be understood")
	}
	return v, nil
}
