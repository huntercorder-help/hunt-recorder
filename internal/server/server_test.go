package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"huntrecorder/internal/app"
	"huntrecorder/internal/library"
)

// Only the app's own window may talk to the app: not a web page, not a name
// that points at this PC, and not a program that does not know the key.
func TestOnlyTheOwnWindow(t *testing.T) {
	t.Setenv("WR_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a, err := app.New()
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{app: a, token: strings.Repeat("ab", 24), addr: "127.0.0.1:5000"}
	h := s.guard(s.routes())
	ask := func(method, path string, set func(*http.Request)) *http.Response {
		r := httptest.NewRequest(method, "http://"+s.addr+path, strings.NewReader("{}"))
		if set != nil {
			set(r)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result()
	}
	key := func(r *http.Request) { r.Header.Set("X-Key", s.token) }
	cookieOf := func(v string) func(*http.Request) {
		return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: cookie, Value: v}) }
	}
	paths := []struct{ method, path string }{{"GET", "/"}, {"GET", "/app.js"}, {"GET", "/api/state"}, {"GET", "/api/events"}, {"GET", "/api/diagnostics"}, {"GET", "/media/test"},
		{"GET", "/pictures/x/name1.png"}, {"PUT", "/api/settings"}, {"POST", "/api/import"}, {"POST", "/api/record/start"}, {"POST", "/api/update/install"}, {"DELETE", "/api/sessions/x"},
		{"POST", "/api/show"}, {"POST", "/api/open"}, {"PUT", "/api/autostart"}, {"POST", "/api/clips/delete"}}
	for _, p := range paths {
		for name, set := range map[string]func(*http.Request){
			"no key": nil, "wrong key": func(r *http.Request) { r.Header.Set("X-Key", strings.Repeat("cd", 24)) }, "empty cookie": cookieOf(""), "short cookie": cookieOf("ab"),
			"key in the address": func(r *http.Request) {
				if r.URL.Path == "/" {
					r.URL.Path = "/api/state"
				}
				r.URL.RawQuery = "key=" + s.token
			},
			"another name":     func(r *http.Request) { key(r); r.Host = "evil.example:5000" },
			"localhost":        func(r *http.Request) { key(r); r.Host = "localhost:5000" },
			"another web page": func(r *http.Request) { key(r); r.Header.Set("Origin", "https://evil.example") },
			"another port":     func(r *http.Request) { key(r); r.Header.Set("Origin", "http://127.0.0.1:5001") },
			"no origin":        func(r *http.Request) { key(r); r.Header.Set("Origin", "null") },
		} {
			if res := ask(p.method, p.path, set); res.StatusCode != http.StatusForbidden {
				t.Errorf("%s %s with %s: %s", p.method, p.path, name, res.Status)
			}
		}
	}
	res := ask("GET", "/api/state", key)
	if res.StatusCode != http.StatusOK || !strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'self'") || res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("the own window: %s %v", res.Status, res.Header)
	}
	if res = ask("GET", "/?key="+s.token, nil); res.StatusCode != http.StatusFound || len(res.Cookies()) != 1 || !res.Cookies()[0].HttpOnly || res.Cookies()[0].SameSite != http.SameSiteStrictMode {
		t.Errorf("opening the window: %s %v", res.Status, res.Cookies())
	}
	for _, p := range []string{"/pictures/x/..%2f..%2fsettings.json", "/pictures/x/..%5c..%5csettings.json", "/pictures/..%2f..%2f/settings.json", "/media/..%2f..%2fsettings.json", "/..%2f..%2fserver.go",
		"/%2e%2e/%2e%2e/etc/passwd", "/media/x/clip/-1", "/media/x/clip/999", "/out/", "/out/guess", "/api/nothing"} {
		res := ask("GET", p, key)
		if b, _ := io.ReadAll(res.Body); res.StatusCode == http.StatusOK {
			t.Errorf("%s was answered: %.60q", p, b)
		}
	}
	// A page the app never made an address for cannot be reached through it.
	for _, p := range []string{"/out/https://evil.example", "/out/..%2f"} {
		if res := ask("GET", p, nil); res.StatusCode == http.StatusFound {
			t.Errorf("%s leads to %s", p, res.Header.Get("Location"))
		}
	}
	big := httptest.NewRequest("PUT", "http://"+s.addr+"/api/sessions/x/marks", io.LimitReader(endless{}, 3<<20))
	key(big)
	w := httptest.NewRecorder()
	if h.ServeHTTP(w, big); w.Code < 400 {
		t.Errorf("a huge request was taken: %d", w.Code)
	}
}

type endless struct{}

func (endless) Read(b []byte) (int, error) {
	for i := range b {
		b[i] = '['
	}
	return len(b), nil
}

// A review window may hold an old list while a hotkey or another window edits it.
func TestEditBookmarks(t *testing.T) {
	t.Setenv("WR_HOME", t.TempDir())
	a, err := app.New()
	if err != nil {
		t.Fatal(err)
	}
	session, err := a.Store().New("wilds", "Wilds", "recorded", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Store().Update(session.ID, func(s *library.Session) error {
		s.Duration = 20
		s.Marks = []library.Mark{{T: 10, Label: "Save this hunt", Save: true}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	h := (&Server{app: a}).routes()
	base := "/api/sessions/" + session.ID + "/marks"
	request := func(method, suffix, payload string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, base+suffix, strings.NewReader(payload)))
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, suffix, w.Code, w.Body.String())
		}
	}
	request("POST", "", `{"t":3.25}`, 200)
	request("POST", "", `{"t":3.25}`, 200)
	request("POST", "", `{"t":21}`, 400)
	request("PATCH", "/0", `{"t":10,"previous":"Save this hunt","label":"  Opening  "}`, 200)
	request("PATCH", "/0", `{"t":10,"previous":"Save this hunt","label":"stale"}`, 400)
	request("PATCH", "/0", `{"t":10,"previous":"Opening"}`, 400)
	got, _ := a.Store().Get(session.ID)
	if len(got.Marks) != 2 || got.Marks[0] != (library.Mark{T: 10, Label: "Opening", Save: true}) || got.Marks[1].T != 3.25 {
		t.Fatalf("bookmarks after edits: %+v", got.Marks)
	}
	got.Marks[0].FinishSave()
	if got.Marks[0].Label != "Opening" || got.Marks[0].Save {
		t.Errorf("bookmark after export: %+v", got.Marks[0])
	}
}

func TestReviewResult(t *testing.T) {
	t.Setenv("WR_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a, err := app.New()
	if err != nil {
		t.Fatal(err)
	}
	session, err := a.Store().New("wilds", "Wilds", "recorded", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	handler := (&Server{app: a}).routes()
	path := "/api/sessions/" + session.ID + "/hunts/h"
	for _, tc := range []struct {
		body          string
		status        int
		outcome       string
		ms, suggested int
	}{
		{`{"Outcome":"review"}`, 400, "review", 0, 120000},
		{`{"Outcome":"failed","ClearMs":120000}`, 400, "review", 0, 120000},
		{`{"Outcome":"clear","Faints":-2}`, 400, "review", 0, 120000},
		{`{"Outcome":"clear","ClearMs":120000,"Faints":-1}`, 200, "clear", 120000, 0},
		{`{"Outcome":"clear","ClearMs":0}`, 200, "clear", 0, 0},
		{`{"Outcome":"gaveup"}`, 200, "gaveup", 0, 0},
		{`{"Outcome":"failed"}`, 200, "failed", 0, 0},
	} {
		_, err = a.Store().Update(session.ID, func(s *library.Session) error {
			s.Duration = 200
			s.Hunts = []library.Hunt{{ID: "h", Outcome: "review", Quest: "q", SuggestedMs: 120000, Start: 10, End: 125, Exact: true, Faints: -1}}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("PATCH", path, strings.NewReader(tc.body)))
		s, _ := a.Store().Get(session.ID)
		h := s.Hunts[0]
		if w.Code != tc.status || h.Outcome != tc.outcome || h.SuggestedMs != tc.suggested || h.ClearMs != tc.ms || h.Edited != (tc.status == 200) || h.Faints != -1 {
			t.Errorf("%s returned %d, saved %+v", tc.body, w.Code, h)
		}
		if ms, ok := a.Store().Best("q", "", ""); ok != (tc.ms > 0) || ok && ms != tc.ms {
			t.Errorf("wrong best: %d, %t", ms, ok)
		}
	}
}
