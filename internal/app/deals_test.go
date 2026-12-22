package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"preferans/internal/game"
)

func prepareDealApp(t *testing.T, dir string, n, target int) *App {
	t.Helper()
	a := New(dir)
	if err := a.Create(n, target, "Host", false); err != nil {
		a.Close()
		t.Fatal(err)
	}
	a.mu.Lock()
	s := a.saved.State
	for i := range s.Players {
		s.Players[i].Bot = false
		s.Players[i].Ready = true
		a.connected[i] = true
	}
	// Make the first deal end the party so background auto-next cannot race assertions.
	s.Pool[0] = 10
	a.mu.Unlock()
	return a
}

func startDealLocked(t *testing.T, a *App) {
	t.Helper()
	s := a.saved.State
	if err := a.commandLocked(game.Command{ID: game.ID(), Seat: 0, Revision: s.Revision, Action: "start"}); err != nil {
		t.Fatal(err)
	}
	if a.saved.Deal == nil {
		t.Fatal("deal record was not started")
	}
}

func playDealLocked(t *testing.T, a *App) {
	t.Helper()
	for step := 0; step < 4000; step++ {
		s := a.saved.State
		if s.Stage == "round" || s.Stage == "finished" {
			return
		}
		var c game.Command
		if s.Stage == "trick" {
			c = game.Command{ID: game.ID(), Seat: 0, Revision: s.Revision, Action: "collect"}
		} else {
			c = game.BotCommand(s.View(s.Actor()))
		}
		if c.Action == "" {
			t.Fatalf("no action at stage %s", s.Stage)
		}
		if err := a.commandLocked(c); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("deal did not finish")
}

func setDealAppearance(t *testing.T, a *App, change func(*Appearance)) {
	t.Helper()
	p := a.Status().Appearance
	change(&p)
	if err := a.SetAppearance(p); err != nil {
		t.Fatal(err)
	}
}

func TestDealAutoSaveAndRPC(t *testing.T) {
	a := prepareDealApp(t, t.TempDir(), 3, 1)
	defer a.Close()
	a.mu.Lock()
	startDealLocked(t, a)
	playDealLocked(t, a)
	s := a.saved.State
	finalHistory := append([]game.Ledger(nil), s.History...)
	finalStage := s.Stage
	rec := a.saved.Deal.Clone()
	a.mu.Unlock()
	if rec == nil || !rec.Complete || rec.FinalStage != finalStage || rec.Ledger == nil || len(rec.Events) == 0 {
		t.Fatalf("deal was not finalized: %+v", rec)
	}
	if rec.Ledger.Round != rec.Round {
		t.Fatal("wrong ledger was copied")
	}
	ids, err := a.deals.IDs()
	if err != nil || len(ids) != 1 || ids[0] != rec.ID {
		t.Fatalf("auto-saved deals: %v %v", ids, err)
	}
	replayed, err := game.Replay(rec)
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Stage != finalStage || !reflect.DeepEqual(replayed.History, finalHistory) || !reflect.DeepEqual(replayed.Pool, s.Pool) {
		t.Fatal("replayed deal differs from the played one")
	}
	list, err := a.DealList()
	if err != nil || len(list) != 1 || list[0].ID != rec.ID || !list[0].Complete || list[0].Events != len(rec.Events) || list[0].TableName != "Host" || list[0].Table == "" {
		t.Fatalf("deal list: %+v %v", list, err)
	}
	got, err := a.DealGet(rec.ID)
	if err != nil || got.ID != rec.ID || len(got.Events) != len(rec.Events) {
		t.Fatalf("deal get: %+v %v", got, err)
	}
	raw, err := a.RPC(Request{Action: "deal-list"})
	if err != nil {
		t.Fatal(err)
	}
	if listed, ok := raw.([]DealInfo); !ok || len(listed) != 1 {
		t.Fatalf("deal-list RPC: %#v", raw)
	}
	if _, err := a.RPC(Request{Action: "deal-get", ID: rec.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RPC(Request{Action: "deal-delete", ID: rec.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RPC(Request{Action: "deal-get", ID: rec.ID}); err == nil {
		t.Fatal("deleted deal was loaded")
	}
}

func TestDealManualSaveAndOffClearDraft(t *testing.T) {
	dir := t.TempDir()
	a := prepareDealApp(t, dir, 3, 1)
	setDealAppearance(t, a, func(p *Appearance) { p.DealSaveMode = "manual" })
	a.mu.Lock()
	startDealLocked(t, a)
	playDealLocked(t, a)
	rec := a.saved.Deal.Clone()
	a.mu.Unlock()
	if rec == nil || !rec.Complete {
		t.Fatal("manual draft was not finalized")
	}
	if ids, _ := a.deals.IDs(); len(ids) != 0 {
		t.Fatalf("manual mode saved without confirmation: %v", ids)
	}
	info, err := a.DealSave()
	if err != nil || info.ID != rec.ID {
		t.Fatalf("manual save: %+v %v", info, err)
	}
	if ids, _ := a.deals.IDs(); len(ids) != 1 || ids[0] != rec.ID {
		t.Fatalf("manual save missing: %v", ids)
	}
	setDealAppearance(t, a, func(p *Appearance) { p.DealSaveMode = "off" })
	a.mu.Lock()
	if a.saved.Deal != nil {
		t.Fatal("switching recording off left the draft")
	}
	var sv Saved
	if err := a.store.Load(a.saved.State.ID, &sv); err != nil {
		t.Fatal(err)
	}
	if sv.Deal != nil {
		t.Fatal("cleared draft was not persisted")
	}
	a.mu.Unlock()
	a.Close()

	// Off from the start records nothing at all.
	b := prepareDealApp(t, t.TempDir(), 3, 1)
	defer b.Close()
	setDealAppearance(t, b, func(p *Appearance) { p.DealSaveMode = "off" })
	b.mu.Lock()
	s := b.saved.State
	if err := b.commandLocked(game.Command{ID: game.ID(), Seat: 0, Revision: s.Revision, Action: "start"}); err != nil {
		t.Fatal(err)
	}
	if b.saved.Deal != nil {
		t.Fatal("recording off created a draft")
	}
	playDealLocked(t, b)
	if b.saved.Deal != nil {
		t.Fatal("recording off collected events")
	}
	b.mu.Unlock()
	if ids, _ := b.deals.IDs(); len(ids) != 0 {
		t.Fatalf("recording off saved deals: %v", ids)
	}
}

func TestDealLimitTrimsOldest(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	setDealAppearance(t, a, func(p *Appearance) {
		p.DealSaveMode = "all"
		p.DealLimit = 2
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dealLimit() != 2 {
		t.Fatalf("deal limit %d", a.dealLimit())
	}
	for i := 0; i < 3; i++ {
		rec := game.NewDealRecord(nil)
		rec.ID = "deal-" + string(rune('a'+i))
		rec.CreatedAt = int64(i + 1)
		rec.FinishedAt = int64(i + 1)
		rec.Complete = true
		if err := a.saveDealLocked(rec); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := a.deals.IDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] == "deal-a" || ids[1] == "deal-a" {
		t.Fatalf("oldest deal was not trimmed: %v", ids)
	}
}

func TestDealEventSourcesAndSearchStats(t *testing.T) {
	a := prepareDealApp(t, t.TempDir(), 4, 30)
	defer a.Close()
	a.mu.Lock()
	defer a.mu.Unlock()
	startDealLocked(t, a)
	s := a.saved.State
	actor := s.Actor()
	bid := game.Command{ID: game.ID(), Seat: actor, Revision: s.Revision, Round: s.Round, Action: "bid", Contract: &game.Contract{Level: 6, Suit: 0}}
	if err := a.commandLocked(bid); err != nil {
		t.Fatal(err)
	}
	pass := func(origin commandOrigin) {
		t.Helper()
		s := a.saved.State
		c := game.Command{ID: game.ID(), Seat: s.Actor(), Revision: s.Revision, Round: s.Round, Action: "pass"}
		if err := a.commandFromLocked(c, origin); err != nil {
			t.Fatal(err)
		}
	}
	stats := &game.SearchStats{Samples: 12, Nodes: 345, Elapsed: 7 * time.Millisecond}
	pass(commandOrigin{Source: game.SourceLocalBot, Search: stats})
	pass(commandOrigin{Source: game.SourceAIModel, Model: "test-model", Why: "reason"})
	s = a.saved.State
	if s.Stage != "discard" {
		t.Fatalf("auction ended at %s", s.Stage)
	}
	declare := game.Command{ID: game.ID(), Seat: s.Declarer, Revision: s.Revision, Round: s.Round, Action: "declare", Contract: s.Bid, Cards: append([]game.Card{}, s.Hands[s.Declarer][:2]...)}
	if err := a.commandFromLocked(declare, commandOrigin{Source: game.SourceForcedFallback}); err != nil {
		t.Fatal(err)
	}
	rec := a.saved.Deal
	if rec == nil || len(rec.Events) != 4 {
		t.Fatalf("events: %+v", rec)
	}
	wantSources := []string{game.SourceHuman, game.SourceLocalBot, game.SourceAIModel, game.SourceForcedFallback}
	for i, source := range wantSources {
		if rec.Events[i].Source != source {
			t.Fatalf("event %d source %q, want %q", i, rec.Events[i].Source, source)
		}
	}
	if ev := rec.Events[1]; ev.Search == nil || ev.Search.Samples != 12 || ev.Search.Nodes != 345 || ev.Search.ElapsedMs != 7 {
		t.Fatalf("search stats: %+v", ev.Search)
	}
	if ev := rec.Events[2]; ev.Model != "test-model" || ev.Why != "reason" {
		t.Fatalf("model attribution: %+v", ev)
	}
}

func TestDealDraftSurvivesRestartAndResume(t *testing.T) {
	dir := t.TempDir()
	a := prepareDealApp(t, dir, 3, 1)
	a.mu.Lock()
	startDealLocked(t, a)
	s := a.saved.State
	c := game.BotCommand(s.View(s.Actor()))
	if err := a.commandLocked(c); err != nil {
		t.Fatal(err)
	}
	table := s.ID
	draft := a.saved.Deal.Clone()
	a.mu.Unlock()
	a.Close()

	b := New(dir)
	defer b.Close()
	if err := b.Resume(table); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	for i := 1; i < len(b.connected); i++ {
		b.connected[i] = true
	}
	b.syncPauseLocked()
	if b.saved.Deal == nil || b.saved.Deal.ID != draft.ID || len(b.saved.Deal.Events) != len(draft.Events) {
		t.Fatalf("draft was lost across restart: %+v", b.saved.Deal)
	}
	// Finish the resumed deal; auto-save must store the complete journal.
	playDealLocked(t, b)
	rec := b.saved.Deal.Clone()
	b.mu.Unlock()
	if rec == nil || !rec.Complete || len(rec.Events) <= len(draft.Events) {
		t.Fatalf("resumed deal did not finalize: %+v", rec)
	}
	if _, err := b.DealGet(rec.ID); err != nil {
		t.Fatal(err)
	}
	replayed, err := game.Replay(rec)
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Stage != rec.FinalStage {
		t.Fatalf("replay ended at %s, want %s", replayed.Stage, rec.FinalStage)
	}
}

func TestDealAppearanceValidationAndProjection(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	p := a.Status().Appearance
	p.DealSaveMode = "bad"
	if err := a.SetAppearance(p); err == nil {
		t.Fatal("invalid save mode accepted")
	}
	p.DealSaveMode = "manual"
	p.DealLimit = 5001
	if err := a.SetAppearance(p); err == nil {
		t.Fatal("oversized limit accepted")
	}
	p.DealLimit = 50
	p.DealServiceURL = "ftp://example.test"
	if err := a.SetAppearance(p); err == nil {
		t.Fatal("non-http service URL accepted")
	}
	p.DealServiceURL = " https://deals.example.test/path "
	p.DealAutoUpload = true
	if err := a.SetAppearance(p); err != nil {
		t.Fatal(err)
	}
	got := a.Status().Appearance
	if got.DealSaveMode != "manual" || got.DealLimit != 50 || !got.DealAutoUpload || got.DealServiceURL != "https://deals.example.test/path" {
		t.Fatalf("deal appearance not projected: %+v", got)
	}
	raw, _ := json.Marshal(got)
	if !strings.Contains(string(raw), `"dealServiceURL":"https://deals.example.test/path"`) {
		t.Fatalf("deal settings were not persisted with appearance: %s", raw)
	}
}
