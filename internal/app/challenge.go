// Practice goals use the same saved hunts as Records. Recomputing the first N
// attempts in play order also handles late analysis and corrected results.
package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"

	"huntrecorder/internal/library"
	"huntrecorder/internal/questcatalog"
)

type ChallengeGoal struct {
	Kind   string `json:"kind"`
	Quest  string `json:"quest"`
	Weapon string `json:"weapon"`
	Solo   bool   `json:"solo"`
	TimeMs int    `json:"timeMs"`
	Target int    `json:"target"`
	Limit  int    `json:"limit"`
}

type Challenge struct {
	ChallengeGoal
	Started  time.Time   `json:"started"`
	Revision int         `json:"revision"`
	Resets   []time.Time `json:"resets,omitempty"`
}

// ChallengeResult freezes the totals on End, even if the recording is later removed.
type ChallengeResult struct {
	ChallengeGoal
	Started   time.Time `json:"started"`
	Ended     time.Time `json:"ended"`
	Attempts  int       `json:"attempts"`
	Successes int       `json:"successes"`
	Manual    int       `json:"manual"`
}

// Keep the v1.8.9 active goal at the root. A single atomic write both
// archives the result and clears the goal. The legacy null file is valid too.
type challengeFile struct {
	*Challenge
	History []ChallengeResult `json:"history,omitempty"`
}

type ChallengeAttempt struct {
	At      time.Time `json:"at"`
	Session string    `json:"session,omitempty"`
	Hunt    string    `json:"hunt,omitempty"`
	Outcome string    `json:"outcome"`
	Met     bool      `json:"met"`
	ClearMs int       `json:"clearMs,omitempty"`
	Faints  int       `json:"faints"`
}

type ChallengeView struct {
	*Challenge
	Attempts  []ChallengeAttempt `json:"attempts"`
	Successes int                `json:"successes"`
}

func (c *Challenge) view(sessions []*library.Session, quests []library.Quest) *ChallengeView {
	if c == nil {
		return nil
	}
	v := &ChallengeView{Challenge: c, Attempts: []ChallengeAttempt{}}
	covered := make([]bool, len(c.Resets))
	// Catalog goals can be set before the first recording. Local quest IDs
	// are assigned during analysis and may differ across game languages.
	matching := map[string]bool{c.Quest: true}
	if match := questcatalog.Matcher(c.Quest); match != nil {
		for _, q := range quests {
			if match(q.Name, q.Stars) {
				matching[q.ID] = true
			}
		}
	}
	for _, s := range sessions {
		if s.Source != "recorded" {
			continue
		}
		for _, h := range s.Hunts {
			if h.Outcome != "clear" && h.Outcome != "failed" && h.Outcome != "gaveup" {
				continue
			}
			at := s.Began.Add(time.Duration(h.Start * float64(time.Second)))
			if at.Before(c.Started) || (c.Quest != "" && !matching[h.Quest]) ||
				(c.Weapon != "" && h.Weapon != c.Weapon) || (c.Solo && h.Party != 1) {
				continue
			}
			// A reset marked while playing may later acquire a detected result.
			// Only suppress it inside a matching hunt, never by proximity alone.
			end := s.Began.Add(time.Duration(h.End * float64(time.Second)))
			for i, reset := range c.Resets {
				if !reset.Before(at) && !reset.After(end) {
					covered[i] = true
				}
			}
			met := h.Outcome == "clear" && (c.Kind == "clear" || c.Kind == "streak" ||
				(c.Kind == "faintless" && h.Faints == 0) ||
				(c.Kind == "time" && h.ClearMs > 0 && h.ClearMs < c.TimeMs))
			v.Attempts = append(v.Attempts, ChallengeAttempt{At: at, Session: s.ID, Hunt: h.ID, Outcome: h.Outcome, Met: met, ClearMs: h.ClearMs, Faints: h.Faints})
		}
	}
	for i, at := range c.Resets {
		if !covered[i] {
			v.Attempts = append(v.Attempts, ChallengeAttempt{At: at, Outcome: "reset", Faints: -1})
		}
	}
	sort.SliceStable(v.Attempts, func(i, j int) bool {
		a, b := v.Attempts[i], v.Attempts[j]
		if !a.At.Equal(b.At) {
			return a.At.Before(b.At)
		}
		if a.Session != b.Session {
			return a.Session < b.Session
		}
		return a.Hunt < b.Hunt
	})
	if len(v.Attempts) > c.Limit {
		v.Attempts = v.Attempts[:c.Limit]
	}
	// A streak goal stays reached even if the next attempt fails.
	run := 0
	for _, a := range v.Attempts {
		if !a.Met {
			run = 0
			continue
		}
		run++
		if c.Kind == "streak" {
			v.Successes = max(v.Successes, run)
		} else {
			v.Successes++
		}
	}
	return v
}

func (g ChallengeGoal) valid() bool {
	return (g.Kind == "clear" || g.Kind == "streak" || g.Kind == "faintless" || (g.Kind == "time" && g.TimeMs > 0 && g.TimeMs <= 24*60*60*1000)) && g.Target >= 1 && g.Target <= g.Limit && g.Limit <= 100
}

func (a *App) loadChallenge() {
	b, err := os.ReadFile(filepath.Join(a.Data, "challenge.json"))
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var file challengeFile
	if err == nil {
		err = json.Unmarshal(b, &file)
	}
	c := file.Challenge
	if err != nil || (c != nil && (!c.ChallengeGoal.valid() || c.Started.IsZero())) {
		a.Log.Printf("could not load hunt challenge: %v", err)
		return
	}
	a.challenge, a.challengeHistory = c, file.History
}

// Caller holds a.mu. Published challenge values are immutable.
func (a *App) saveChallenge(c *Challenge, history []ChallengeResult) error {
	if err := library.WriteJSON(filepath.Join(a.Data, "challenge.json"), challengeFile{c, history}); err != nil {
		return err
	}
	a.challenge, a.challengeHistory = c, history
	return nil
}

func (a *App) StartChallenge(g ChallengeGoal) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.challenge != nil {
		return errors.New("A challenge already exists.")
	}
	if !g.valid() {
		return errors.New("Check the challenge goal and attempt limit.")
	}
	return a.saveChallenge(&Challenge{ChallengeGoal: g, Started: time.Now().UTC()}, a.challengeHistory)
}

// Reject stale requests from another window, including a retry after an undo.
func (a *App) ChangeChallenge(action string, started time.Time, revision int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.challenge
	if c == nil || !c.Started.Equal(started) || c.Revision != revision {
		return errors.New("The challenge changed. Try again.")
	}
	next := *c
	next.Revision++
	switch action {
	case "reset":
		if len(c.view(a.store.All(), a.store.Quests()).Attempts) >= c.Limit {
			return errors.New("The attempt limit has been reached.")
		}
		next.Resets = append(append([]time.Time(nil), c.Resets...), time.Now().UTC())
	case "undo":
		if len(c.Resets) == 0 {
			return errors.New("There is no manual reset to undo.")
		}
		next.Resets = c.Resets[:len(c.Resets)-1]
	case "end":
		v := c.view(a.store.All(), a.store.Quests())
		result := ChallengeResult{ChallengeGoal: c.ChallengeGoal, Started: c.Started, Ended: time.Now().UTC(), Attempts: len(v.Attempts), Successes: v.Successes}
		for _, attempt := range v.Attempts {
			if attempt.Outcome == "reset" {
				result.Manual++
			}
		}
		return a.saveChallenge(nil, append([]ChallengeResult{result}, a.challengeHistory...))
	default:
		return errors.New("Unknown challenge action.")
	}
	return a.saveChallenge(&next, a.challengeHistory)
}
