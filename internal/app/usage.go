package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"huntrecorder/internal/library"
)

// Stored only on this installation, outside both settings and record backups.
// Since is zero until consent, and changes on every new opt-in.
type usageState struct {
	ID            string
	Since         time.Time
	Pending, Sent string // latest qualifying and successfully delivered UTC days
}

const activityURL = "https://hunt-recorder-usage.vercel.app/api/activity"

func (a *App) loadUsage() {
	b, err := os.ReadFile(filepath.Join(a.Data, "usage.json"))
	var saved usageState
	if err == nil && json.Unmarshal(b, &saved) == nil && len(saved.ID) == 32 {
		if _, err := hex.DecodeString(saved.ID); err == nil {
			a.usage = saved
		}
	}
}

// Caller holds a.mu. Only publish changes once they are durable.
func (a *App) saveUsage(s usageState) error {
	if err := library.WriteJSON(filepath.Join(a.Data, "usage.json"), s); err != nil {
		return err
	}
	a.usage = s
	return nil
}

func (a *App) setUsage(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.usage
	if on == !s.Since.IsZero() {
		return nil
	}
	if on {
		if s.ID == "" {
			var id [16]byte
			if _, err := rand.Read(id[:]); err != nil {
				return err
			}
			s.ID = hex.EncodeToString(id[:])
		}
		s.Since = time.Now().UTC()
	} else {
		s.Since, s.Pending = time.Time{}, ""
	}
	if err := a.saveUsage(s); err != nil {
		return err
	}
	if !on && a.usageCancel != nil {
		a.usageCancel()
	}
	return nil
}

func (a *App) SetUsage(on bool) error {
	if err := a.setUsage(on); err != nil {
		return err
	}
	a.changed()
	return nil
}

func (a *App) noteHuntActivity(s *library.Session) {
	if s.Source != "recorded" || s.VideoGone {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	next := a.usage
	if next.Since.IsZero() {
		return
	}
	now := time.Now().UTC()
	first := now.AddDate(0, 0, -29).Format(time.DateOnly)
	for _, h := range s.Hunts {
		if h.Manual {
			continue
		}
		at := s.Began.Add(time.Duration(h.Start * float64(time.Second))).UTC()
		if at.Before(next.Since) || at.After(now) {
			continue
		}
		day := at.Format(time.DateOnly)
		if day >= first && day > next.Pending && day > next.Sent {
			next.Pending = day
		}
	}
	if next.Pending == a.usage.Pending {
		return
	}
	if err := a.saveUsage(next); err != nil {
		a.Log.Printf("could not queue the usage count: %v", err)
		return
	}
	select {
	case a.usageWake <- struct{}{}:
	default:
	}
}

func (a *App) sendUsage(endpoint string) {
	a.mu.Lock()
	s := a.usage
	if s.Since.IsZero() || s.Pending == "" || s.Pending <= s.Sent || s.Pending < time.Now().UTC().AddDate(0, 0, -29).Format(time.DateOnly) {
		a.mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	a.usageCancel = cancel
	a.mu.Unlock()

	payload, _ := json.Marshal(map[string]string{"id": s.ID, "day": s.Pending})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err == nil {
		req.Header.Set("Content-Type", "application/json")
		client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		var resp *http.Response
		resp, err = client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent {
				err = errors.New("activity count was not accepted")
			}
		}
	}
	cancel()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.usageCancel = nil
	if err != nil || !s.Since.Equal(a.usage.Since) {
		return
	}
	next := a.usage
	next.Sent = s.Pending
	if next.Pending == s.Pending {
		next.Pending = ""
	}
	if err := a.saveUsage(next); err != nil {
		a.Log.Printf("could not save the usage receipt: %v", err)
	}
}

func (a *App) usageWorker() {
	retry := time.NewTicker(30 * time.Minute)
	defer retry.Stop()
	for {
		a.sendUsage(activityURL)
		select {
		case <-a.ctx.Done():
			return
		case <-a.usageWake:
		case <-retry.C:
		}
	}
}
