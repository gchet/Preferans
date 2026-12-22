package app

import (
	"context"
	"errors"
	"hash/fnv"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"preferans/config"
	"preferans/internal/game"
)

// DealReviewStep is one position of a recorded deal. Every recorded event has
// a position before it, and a play that completes a trick also has a position
// right after the third card before the trick is collected (Trick). The last
// step is the final position. EventIndex identifies the recorded event the
// position belongs to; Event is the decision available at the position (nil
// for a completed trick and the final position). Every view is built for the
// same main seat so the chosen player stays at the bottom of the review
// table, while all hands are open for local analysis.
type DealReviewStep struct {
	Index      int             `json:"index"`
	EventIndex int             `json:"eventIndex"`
	Final      bool            `json:"final,omitempty"`
	Trick      bool            `json:"trick,omitempty"`
	Event      *game.DealEvent `json:"event,omitempty"`
	View       game.View       `json:"view"`
}

type DealReviewPlayer struct {
	Seat int    `json:"seat"`
	Name string `json:"name"`
	Bot  bool   `json:"bot,omitempty"`
}

type DealReview struct {
	Deal       DealInfo           `json:"deal"`
	Seat       int                `json:"seat"`
	Matched    bool               `json:"matched"`
	Players    []DealReviewPlayer `json:"players"`
	Steps      []DealReviewStep   `json:"steps"`
	Ledger     *game.Ledger       `json:"ledger,omitempty"`
	FinalStage string             `json:"finalStage,omitempty"`
}

type DealHint struct {
	Step    int              `json:"step"`
	Event   game.DealEvent   `json:"event"`
	Command game.Command     `json:"command"`
	Source  string           `json:"source"`
	Model   string           `json:"model,omitempty"`
	Why     string           `json:"why,omitempty"`
	Search  *game.DealSearch `json:"search,omitempty"`
	Matches bool             `json:"matches"`
}

// dealReviewView opens every hand for the local step-by-step viewer. The
// review RPC is served only by the local app and is never pushed to guests.
func dealReviewView(s *game.State, seat int) game.View {
	v := s.View(seat)
	if v.Seat < 0 || v.Seat >= len(s.Players) {
		v.Seat = 0
	}
	v.Players = make([]game.SeatView, len(s.Players))
	for i, p := range s.Players {
		sv := game.SeatView{Player: p}
		if i < len(s.Hands) {
			sv.Count = len(s.Hands[i])
			sv.Cards = append([]game.Card(nil), s.Hands[i]...)
		}
		v.Players[i] = sv
	}
	if v.Seat < len(s.Hands) {
		v.Hand = append([]game.Card(nil), s.Hands[v.Seat]...)
	}
	v.Talon = append([]game.Card(nil), s.Talon...)
	return v
}

func (a *App) loadDealRecord(id string) (*game.DealRecord, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var rec game.DealRecord
	if err := a.deals.Load(id, &rec); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, dealError("go.internal.app.deals.text002")
		}
		return nil, err
	}
	if rec.Version != game.DealVersion || rec.Start.State == nil {
		return nil, dealError("go.internal.app.deals.text002")
	}
	return &rec, nil
}

// DealReview replays a stored deal with the main seat chosen automatically by
// the local profile name.
func (a *App) DealReview(id string) (*DealReview, error) {
	return a.DealReviewAt(id, -1)
}

// DealReviewAt replays a stored deal for the fixed main seat. A negative seat
// selects the recorded player whose name matches the local profile; when no
// name matches it falls back to the first human player (or seat 0) and marks
// Matched false so the client can ask who the main player is.
func (a *App) DealReviewAt(id string, seat int) (*DealReview, error) {
	rec, err := a.loadDealRecord(id)
	if err != nil {
		// A deal opened from the shared service list may not exist locally yet.
		// Fetch its key and import it through the normal encrypted path first.
		if _, importErr := a.DealRemoteImport(id); importErr == nil {
			rec, err = a.loadDealRecord(id)
		}
	}
	if err != nil {
		return nil, err
	}
	review := &DealReview{FinalStage: rec.FinalStage, Ledger: rec.Ledger}
	if rec.Ledger != nil {
		l := *rec.Ledger
		review.Ledger = &l
	}
	a.mu.Lock()
	review.Deal = a.dealInfoLocked(rec)
	profileName := strings.TrimSpace(a.appearance.Name)
	a.mu.Unlock()
	players := dealReviewPlayers(rec)
	review.Players = players
	if seat < 0 || seat >= len(players) {
		seat, review.Matched = dealReviewAutoSeat(players, profileName)
	} else {
		review.Matched = dealReviewNameMatches(players[seat].Name, profileName)
	}
	review.Seat = seat
	n := len(rec.Events)
	review.Steps = make([]DealReviewStep, 0, n+1)
	_, err = game.WalkReview(rec, func(eventIndex int, s *game.State, afterTrick bool) error {
		step := DealReviewStep{
			Index: len(review.Steps), EventIndex: eventIndex, View: dealReviewView(s, seat),
		}
		if afterTrick {
			step.Trick = true
		} else if eventIndex < n {
			ev := rec.Events[eventIndex].Clone()
			step.Event = &ev
		} else {
			step.Final = true
		}
		review.Steps = append(review.Steps, step)
		return nil
	})
	if err != nil {
		return nil, dealError("go.internal.app.deals.text002")
	}
	return review, nil
}

func dealReviewPlayers(rec *game.DealRecord) []DealReviewPlayer {
	if len(rec.Players) > 0 {
		out := make([]DealReviewPlayer, 0, len(rec.Players))
		for i, p := range rec.Players {
			seat := p.Seat
			if seat < 0 || seat >= len(rec.Players) {
				seat = i
			}
			out = append(out, DealReviewPlayer{Seat: seat, Name: p.Name, Bot: p.Bot})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Seat < out[j].Seat })
		return out
	}
	if rec.Start.State != nil {
		out := make([]DealReviewPlayer, 0, len(rec.Start.State.Players))
		for i, p := range rec.Start.State.Players {
			out = append(out, DealReviewPlayer{Seat: i, Name: p.Name, Bot: p.Bot})
		}
		return out
	}
	return nil
}

func dealReviewNameMatches(name, profile string) bool {
	name = strings.TrimSpace(name)
	profile = strings.TrimSpace(profile)
	return name != "" && profile != "" && strings.EqualFold(name, profile)
}

func dealReviewAutoSeat(players []DealReviewPlayer, profile string) (int, bool) {
	fallback := -1
	botMatch := -1
	for _, p := range players {
		if !dealReviewNameMatches(p.Name, profile) {
			continue
		}
		if !p.Bot {
			return p.Seat, true
		}
		if botMatch < 0 {
			botMatch = p.Seat
		}
	}
	if botMatch >= 0 {
		return botMatch, true
	}
	for _, p := range players {
		if !p.Bot {
			fallback = p.Seat
			break
		}
	}
	if fallback < 0 && len(players) > 0 {
		fallback = players[0].Seat
	}
	if fallback < 0 {
		fallback = 0
	}
	return fallback, false
}

func sameCards(a, b []game.Card) bool {
	if len(a) != len(b) {
		return false
	}
	ac := append([]game.Card(nil), a...)
	bc := append([]game.Card(nil), b...)
	sort.Slice(ac, func(i, j int) bool { return ac[i] < ac[j] })
	sort.Slice(bc, func(i, j int) bool { return bc[i] < bc[j] })
	for i := range ac {
		if ac[i] != bc[i] {
			return false
		}
	}
	return true
}

func sameContract(a, b *game.Contract) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func commandsMatch(a, b game.Command) bool {
	if a.Action != b.Action || a.Tricks != b.Tricks || !sameContract(a.Contract, b.Contract) || !sameCards(a.Cards, b.Cards) {
		return false
	}
	if (a.Aim == nil) != (b.Aim == nil) {
		return false
	}
	if a.Aim != nil && *a.Aim != *b.Aim {
		return false
	}
	return true
}

// DealHint suggests the move a local bot would choose in the position before
// the recorded decision at step. For a recorded AI move the saved explanation
// is returned instead of running a local search.
func (a *App) DealHint(id string, step int) (*DealHint, error) {
	rec, err := a.loadDealRecord(id)
	if err != nil {
		return nil, err
	}
	if step < 0 || step >= len(rec.Events) {
		return nil, dealError("go.internal.app.deals.text017")
	}
	ev := rec.Events[step].Clone()
	if ev.Source == game.SourceAIModel {
		return &DealHint{
			Step: step, Event: ev, Command: ev.Command(),
			Source: game.SourceAIModel, Model: ev.Model, Why: ev.Why, Matches: true,
		}, nil
	}
	state, err := game.StateAt(rec, step)
	if err != nil {
		return nil, err
	}
	seat := ev.Seat
	if seat < 0 || seat >= len(state.Players) {
		return nil, dealError("go.internal.app.deals.text017")
	}
	a.mu.Lock()
	risk := a.appearance.BotBidRiskValue()
	a.mu.Unlock()
	situation, choices := state.BotChoices(seat, nil)
	if len(choices) == 0 {
		return nil, dealError("go.internal.app.deals.text017")
	}
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(rec.ID))
	_, _ = hash.Write([]byte{byte(step), byte(step >> 8), byte(step >> 16), byte(step >> 24)})
	_, _ = hash.Write([]byte(strconv.FormatUint(state.Revision, 10)))
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(config.Interface.LocalBotSearchTimeMs)*time.Millisecond)
	defer cancel()
	command, stats := game.SearchBotCommand(ctx, situation, localSearchOptions(int64(hash.Sum64()), true, risk))
	if command.Action == "" {
		return nil, dealError("go.internal.app.deals.text017")
	}
	search := &game.DealSearch{Samples: stats.Samples, Nodes: stats.Nodes, ElapsedMs: stats.Elapsed.Milliseconds()}
	return &DealHint{
		Step: step, Event: ev, Command: command, Source: game.SourceLocalBot,
		Search: search, Matches: commandsMatch(command, ev.Command()),
	}, nil
}
