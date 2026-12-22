package game

import (
	"encoding/json"
	"errors"
	"io"
	"time"

	"preferans/locales"
)

// DealVersion identifies the on-disk deal recording schema.
const DealVersion = "deal-1"

const (
	SourceHuman          = "human"
	SourceLocalBot       = "local-bot"
	SourceAIModel        = "ai-model"
	SourceForcedFallback = "forced-fallback"
)

// DealRecord stores one complete or in-progress deal. The start state is a
// full authoritative snapshot taken when the auction begins, so replay does not
// depend on any earlier saved state.
type DealRecord struct {
	ID         string       `json:"id"`
	Version    string       `json:"version"`
	Table      string       `json:"table,omitempty"`
	Round      int          `json:"round"`
	CreatedAt  int64        `json:"createdAt,omitempty"`
	FinishedAt int64        `json:"finishedAt,omitempty"`
	Complete   bool         `json:"complete,omitempty"`
	FinalStage string       `json:"finalStage,omitempty"`
	Players    []DealPlayer `json:"players"`
	Start      DealStart    `json:"start"`
	Events     []DealEvent  `json:"events"`
	Ledger     *Ledger      `json:"ledger,omitempty"`
}

type DealPlayer struct {
	Seat     int    `json:"seat"`
	Name     string `json:"name"`
	Bot      bool   `json:"bot,omitempty"`
	BotModel string `json:"botModel,omitempty"`
}

type DealStart struct {
	State *State `json:"state"`
	At    int64  `json:"at,omitempty"`
}

type DealSearch struct {
	Samples   int   `json:"samples,omitempty"`
	Nodes     int   `json:"nodes,omitempty"`
	ElapsedMs int64 `json:"elapsedMs,omitempty"`
}

type DealEvent struct {
	ID         string      `json:"id"`
	Round      int         `json:"round,omitempty"`
	Seat       int         `json:"seat"`
	Action     string      `json:"action"`
	Cards      []Card      `json:"cards,omitempty"`
	Contract   *Contract   `json:"contract,omitempty"`
	Tricks     int         `json:"tricks,omitempty"`
	Aim        *int        `json:"aim,omitempty"`
	Source     string      `json:"source,omitempty"`
	Model      string      `json:"model,omitempty"`
	Why        string      `json:"why,omitempty"`
	Search     *DealSearch `json:"search,omitempty"`
	TalonShown *bool       `json:"talonShown,omitempty"`
	At         int64       `json:"at,omitempty"`
}

type DealEventInfo struct {
	Source string
	Model  string
	Why    string
	Search *SearchStats
}

// DealServiceAction reports commands that never enter the event journal.
// pause/show-talon only change local display or clock state, collect is
// deterministic and replayed automatically, and the rest control the table.
func DealServiceAction(action string) bool {
	switch action {
	case "pause", "resume-play", "teeth", "debug-bots", "rules", "ready",
		"start", "next", "expire", "show-talon", "collect":
		return true
	}
	return false
}

func NewDealRecord(s *State) *DealRecord {
	rec := &DealRecord{ID: ID(), Version: DealVersion, CreatedAt: time.Now().UnixMilli()}
	if s != nil {
		rec.Round = s.Round
		rec.Table = s.ID
		rec.Players = make([]DealPlayer, len(s.Players))
		for i, p := range s.Players {
			rec.Players[i] = DealPlayer{Seat: i, Name: p.Name, Bot: p.Bot, BotModel: p.BotModel}
		}
		rec.Start = DealStart{State: s.Clone(), At: rec.CreatedAt}
	}
	return rec
}

func (r *DealRecord) Clone() *DealRecord {
	if r == nil {
		return nil
	}
	out := *r
	out.Players = append([]DealPlayer(nil), r.Players...)
	out.Events = make([]DealEvent, len(r.Events))
	for i, ev := range r.Events {
		out.Events[i] = ev.Clone()
	}
	if r.Ledger != nil {
		l := cloneLedger(*r.Ledger)
		out.Ledger = &l
	}
	// Start.State is an immutable snapshot after NewDealRecord and Replay
	// clones it before applying decisions.
	return &out
}

func (e DealEvent) Clone() DealEvent {
	out := e
	out.Cards = append([]Card(nil), e.Cards...)
	if e.Contract != nil {
		c := *e.Contract
		out.Contract = &c
	}
	if e.Aim != nil {
		a := *e.Aim
		out.Aim = &a
	}
	if e.TalonShown != nil {
		v := *e.TalonShown
		out.TalonShown = &v
	}
	if e.Search != nil {
		search := *e.Search
		out.Search = &search
	}
	return out
}

func cloneLedger(l Ledger) Ledger {
	out := l
	out.Pool = append([]int(nil), l.Pool...)
	out.Mountain = append([]int(nil), l.Mountain...)
	out.Whists = make([][]int, len(l.Whists))
	for i, row := range l.Whists {
		out.Whists[i] = append([]int(nil), row...)
	}
	return out
}

// AddEvent appends a successful player decision. before is the state the
// command was applied to; it is used to preserve display toggles that affect
// the engine without being recorded as events themselves.
func (r *DealRecord) AddEvent(before *State, c Command, info DealEventInfo) bool {
	if r == nil || c.Action == "" || DealServiceAction(c.Action) {
		return false
	}
	if r.Start.State != nil && r.Start.State.Applied != nil {
		// A colliding command ID would be swallowed as idempotent by Apply.
		if _, ok := r.Start.State.Applied[c.ID]; ok {
			c.ID = ""
		}
	}
	used := map[string]bool{}
	for _, ev := range r.Events {
		used[ev.ID] = true
	}
	if before != nil {
		for id := range before.Applied {
			used[id] = true
		}
	}
	if c.ID == "" || used[c.ID] {
		for {
			c.ID = ID()
			if !used[c.ID] {
				break
			}
		}
	}
	source := info.Source
	if source == "" {
		source = SourceHuman
	}
	ev := DealEvent{
		ID: c.ID, Round: c.Round, Seat: c.Seat, Action: c.Action,
		Cards: append([]Card(nil), c.Cards...), Tricks: c.Tricks,
		Source: source, Model: info.Model, Why: info.Why,
		At: time.Now().UnixMilli(),
	}
	if c.Contract != nil {
		contract := *c.Contract
		ev.Contract = &contract
	}
	if c.Aim != nil {
		aim := *c.Aim
		ev.Aim = &aim
	}
	if info.Search != nil {
		ev.Search = &DealSearch{Samples: info.Search.Samples, Nodes: info.Search.Nodes, ElapsedMs: info.Search.Elapsed.Milliseconds()}
	}
	if before != nil && c.Action == "declare" && len(before.Players) == 4 {
		shown := before.TalonShown
		ev.TalonShown = &shown
	}
	r.Events = append(r.Events, ev)
	return true
}

func (e DealEvent) Command() Command {
	c := Command{
		ID: e.ID, Seat: e.Seat, Action: e.Action, Round: e.Round,
		Cards: append([]Card(nil), e.Cards...), Tricks: e.Tricks,
	}
	if e.Contract != nil {
		contract := *e.Contract
		c.Contract = &contract
	}
	if e.Aim != nil {
		aim := *e.Aim
		c.Aim = &aim
	}
	return c
}

// Finalize marks the deal complete and copies the ledger of its round.
func (r *DealRecord) Finalize(s *State) {
	if r == nil || s == nil {
		return
	}
	r.Complete = true
	r.FinishedAt = time.Now().UnixMilli()
	if s.Stage == "round" || s.Stage == "finished" {
		r.FinalStage = s.Stage
	}
	for i := len(s.History) - 1; i >= 0; i-- {
		if s.History[i].Round == r.Round {
			l := cloneLedger(s.History[i])
			r.Ledger = &l
			break
		}
	}
}

func freshDealID(used map[string]bool) string {
	for {
		id := ID()
		if !used[id] {
			used[id] = true
			return id
		}
	}
}

// Replay rebuilds the position from the start snapshot and recorded decisions.
// Revisions are normalized to the current position, collect is applied
// automatically after each completed trick, and a 4-player declare restores the
// pre-decision talon visibility so the engine discards the same cards.
func Replay(rec *DealRecord) (*State, error) {
	return replay(rec, nil)
}

var errReplayStop = errors.New("replay stopped")

// StateAt rebuilds the position before the recorded event at step
// (0..len(events)); step == len(events) returns the final position.
func StateAt(rec *DealRecord, step int) (*State, error) {
	if rec == nil || step < 0 || step > len(rec.Events) {
		return nil, locales.Errorf("go.internal.game.deal.text001")
	}
	if step == len(rec.Events) {
		return replay(rec, nil)
	}
	var captured *State
	_, err := replay(rec, func(index int, state *State, ev DealEvent) error {
		if index == step {
			captured = state
			return errReplayStop
		}
		return nil
	})
	if errors.Is(err, errReplayStop) && captured != nil {
		return captured, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, locales.Errorf("go.internal.game.deal.text001")
}

// WalkReplay rebuilds the deal and calls onState for the position before each
// recorded event (step 0..len(events)-1) and once more for the final position
// (step len(events)).
func WalkReplay(rec *DealRecord, onState func(step int, s *State) error) (*State, error) {
	if onState == nil {
		return replay(rec, nil)
	}
	s, err := replay(rec, func(index int, state *State, ev DealEvent) error {
		return onState(index, state)
	})
	if err != nil {
		return nil, err
	}
	if err := onState(len(rec.Events), s); err != nil {
		return nil, err
	}
	return s, nil
}

func replay(rec *DealRecord, onEvent func(index int, state *State, ev DealEvent) error) (*State, error) {
	return replayWithHooks(rec, replayHooks{onEvent: onEvent})
}

// WalkReview rebuilds the deal and visits the positions shown by the
// step-by-step review: before every recorded event, right after a play that
// completes a trick (before the automatic collect, so the three cards of the
// trick are still on the table), and the final position. eventIndex is the
// recorded event the position belongs to; afterTrick is true only for the
// completed-trick position. The final position uses eventIndex == len(Events).
func WalkReview(rec *DealRecord, onStep func(eventIndex int, s *State, afterTrick bool) error) (*State, error) {
	if onStep == nil {
		return replay(rec, nil)
	}
	s, err := replayWithHooks(rec, replayHooks{
		onEvent: func(index int, state *State, ev DealEvent) error {
			return onStep(index, state, false)
		},
		onTrick: func(index int, state *State, ev DealEvent) error {
			return onStep(index, state, true)
		},
	})
	if err != nil {
		return nil, err
	}
	if err := onStep(len(rec.Events), s, false); err != nil {
		return nil, err
	}
	return s, nil
}

type replayHooks struct {
	onEvent func(index int, state *State, ev DealEvent) error
	onTrick func(index int, state *State, ev DealEvent) error
}

func replayWithHooks(rec *DealRecord, hooks replayHooks) (*State, error) {
	if rec == nil || rec.Start.State == nil {
		return nil, locales.Errorf("go.internal.game.deal.text001")
	}
	start := rec.Start.State
	if start.Stage != "auction" {
		return nil, locales.Errorf("go.internal.game.deal.text001")
	}
	s := start.Clone()
	// Pause and wall-clock state are deliberately not recorded; neutralize them
	// so replay is deterministic for time-limited parties as well.
	s.ManualPaused = false
	s.PausedAt = 0
	s.PauseSeconds = 0
	s.Deadline = 0
	used := map[string]bool{}
	for id := range s.Applied {
		used[id] = true
	}
	autoCollect := func() error {
		for s.Stage == "trick" {
			id := freshDealID(used)
			next, err := Apply(s, Command{ID: id, Seat: 0, Round: s.Round, Revision: s.Revision, Action: "collect"}, nil)
			if err != nil {
				return locales.Errorf("go.internal.game.deal.text002", 0, "collect", err)
			}
			s = next
		}
		return nil
	}
	for index, ev := range rec.Events {
		if err := autoCollect(); err != nil {
			return nil, err
		}
		if hooks.onEvent != nil {
			if err := hooks.onEvent(index, s.Clone(), ev); err != nil {
				return nil, err
			}
		}
		if ev.Action == "show-talon" {
			continue
		}
		if ev.TalonShown != nil && ev.Action == "declare" && len(s.Players) == 4 {
			s.TalonShown = *ev.TalonShown
		}
		c := ev.Command()
		c.Revision = s.Revision
		if c.ID == "" || used[c.ID] {
			c.ID = freshDealID(used)
		} else {
			used[c.ID] = true
		}
		next, err := Apply(s, c, nil)
		if err != nil {
			return nil, locales.Errorf("go.internal.game.deal.text002", index+1, ev.Action, err)
		}
		s = next
		if hooks.onTrick != nil && s.Stage == "trick" {
			if err := hooks.onTrick(index, s.Clone(), ev); err != nil {
				return nil, err
			}
		}
	}
	if err := autoCollect(); err != nil {
		return nil, err
	}
	if (rec.FinalStage == "round" || rec.FinalStage == "finished") && (s.Stage == "round" || s.Stage == "finished") {
		s.Stage = rec.FinalStage
	}
	if s.Stage == "finished" && s.FinishedAt == 0 && rec.FinishedAt > 0 {
		s.FinishedAt = rec.FinishedAt / 1000
	}
	return s, nil
}

type DealSample struct {
	Deal    string       `json:"deal"`
	Table   string       `json:"table,omitempty"`
	Round   int          `json:"round"`
	Players []DealPlayer `json:"players"`
	Index   int          `json:"eventIndex"`
	Event   DealEvent    `json:"event"`
	State   *State       `json:"state"`
	Outcome *Ledger      `json:"outcome,omitempty"`
}

// ExportJSONL writes one JSON object per recorded decision with the full
// position before it, suitable for offline bot evaluation and training.
func (r *DealRecord) ExportJSONL(w io.Writer) error {
	if r == nil {
		return locales.Errorf("go.internal.game.deal.text003")
	}
	_, err := replay(r, func(index int, state *State, ev DealEvent) error {
		sample := DealSample{
			Deal: r.ID, Table: r.Table, Round: r.Round, Players: r.Players,
			Index: index, Event: ev, State: state, Outcome: r.Ledger,
		}
		data, err := json.Marshal(sample)
		if err != nil {
			return err
		}
		data = append(data, '\n')
		_, err = w.Write(data)
		return err
	})
	return err
}
