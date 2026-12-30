package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"huntrecorder/internal/library"
)

func TestUsageConsentAndDelivery(t *testing.T) {
	a := &App{Data: t.TempDir(), ctx: context.Background(), usageWake: make(chan struct{}, 1)}
	now := time.Now().UTC()
	recent := &library.Session{Source: "recorded", Began: now, Hunts: []library.Hunt{{Outcome: "clear"}}}
	a.noteHuntActivity(recent)
	if a.usage.ID != "" || a.usage.Pending != "" {
		t.Fatal("activity without opt-in")
	}
	if err := a.setUsage(true); err != nil {
		t.Fatal(err)
	}
	a.noteHuntActivity(recent)
	if a.usage.Pending != "" {
		t.Fatal("backfilled activity before consent")
	}
	recent.Began = time.Now().UTC()
	imported := *recent
	imported.Source = "imported"
	a.noteHuntActivity(&imported)
	empty := *recent
	empty.Hunts = nil
	a.noteHuntActivity(&empty)
	if a.usage.Pending != "" {
		t.Fatal("import or empty session counted")
	}
	a.noteHuntActivity(recent)
	day := recent.Began.Format(time.DateOnly)
	if a.usage.Pending != day {
		t.Fatal("missing pending activity")
	}
	restarted := &App{Data: a.Data, ctx: context.Background()}
	restarted.loadUsage()
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		var v map[string]string
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil || len(v) != 2 || v["day"] != day || v["id"] != a.usage.ID {
			t.Errorf("unexpected payload")
		}
		if count == 1 {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	restarted.sendUsage(server.URL)
	if restarted.usage.Pending != day {
		t.Fatal("lost offline report")
	}
	restarted.sendUsage(server.URL)
	restarted.noteHuntActivity(recent)
	restarted.sendUsage(server.URL)
	if count != 2 || restarted.usage.Sent != day {
		t.Fatal("delivery or daily suppression failed")
	}
	if err := a.setUsage(false); err != nil {
		t.Fatal(err)
	}
	a.sendUsage(server.URL)
	if count != 2 || a.usage.Pending != "" || !a.usage.Since.IsZero() {
		t.Fatal("opt-out retained queued reporting")
	}
}
