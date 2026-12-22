package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"preferans/internal/game"
	"preferans/internal/storage"
)

// recordTestDeal plays one deterministic deal with the rule bot and returns a
// finished recording, similar to what the host stores under deals/.
func recordTestDeal(t *testing.T) *game.DealRecord {
	t.Helper()
	s, err := game.New(4, 30)
	if err != nil {
		t.Fatal(err)
	}
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	deck := make([]game.Card, 32)
	for i := range deck {
		deck[i] = game.Card(31 - i)
	}
	start := game.Command{ID: game.ID(), Seat: 0, Revision: s.Revision, Action: "start"}
	s, err = game.Apply(s, start, deck)
	if err != nil {
		t.Fatal(err)
	}
	if s.Stage != "auction" {
		t.Fatalf("start left stage %q", s.Stage)
	}
	rec := game.NewDealRecord(s)
	for step := 0; step < 4000; step++ {
		if s.Stage == "round" || s.Stage == "finished" {
			rec.Finalize(s)
			return rec
		}
		var c game.Command
		if s.Stage == "trick" {
			c = game.Command{ID: game.ID(), Seat: 0, Revision: s.Revision, Action: "collect"}
		} else {
			c = game.BotCommand(s.View(s.Actor()))
			if c.ID == "" {
				c.ID = game.ID()
			}
			c.Revision = s.Revision
		}
		next, err := game.Apply(s, c, nil)
		if err != nil {
			t.Fatalf("step %d action %q: %v", step, c.Action, err)
		}
		if !game.DealServiceAction(c.Action) {
			rec.AddEvent(s, c, game.DealEventInfo{Source: game.SourceLocalBot})
		}
		s = next
	}
	t.Fatal("deal did not finish")
	return nil
}

func TestDealsExportLabelEval(t *testing.T) {
	rec := recordTestDeal(t)
	dir := t.TempDir()
	store := storage.Store{Dir: dir}
	if err := store.Save(rec.ID, rec); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadDealRecords(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 || loaded[0].ID != rec.ID || !loaded[0].Complete {
		t.Fatalf("loadDealRecords = %+v", loaded)
	}

	// export: one JSON line per recorded decision with the position before it.
	exported := filepath.Join(t.TempDir(), "deals.jsonl")
	if err := runDealsExport([]string{"-dir", dir, "-out", exported, "-complete"}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(exported)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	lines := 0
	for sc.Scan() {
		var row game.DealSample
		if err := json.Unmarshal(sc.Bytes(), &row); err != nil {
			t.Fatalf("export line %d: %v", lines, err)
		}
		if row.Deal != rec.ID || row.State == nil || row.Event.Action == "" {
			t.Fatalf("export line %d incomplete: %+v", lines, row)
		}
		lines++
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if lines == 0 || lines != len(rec.Events) {
		t.Fatalf("export lines = %d, events = %d", lines, len(rec.Events))
	}

	// label: an active seat's initial hand with the tricks it actually took.
	row, ok, err := dealLabelRow(rec)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("deal was not labelled")
	}
	if row.Trump < 0 || row.Trump > 4 || len(row.Hands) != 3 || len(row.Hands) != len(row.Taken) || len(row.Hands) != len(row.Seats) {
		t.Fatalf("unexpected label row: %+v", row)
	}
	for i, hand := range row.Hands {
		if len(hand) != 10 {
			t.Fatalf("seat %d hand has %d cards", row.Seats[i], len(hand))
		}
		if row.Taken[i] < 0 || row.Taken[i] > 10 {
			t.Fatalf("seat %d taken = %d", row.Seats[i], row.Taken[i])
		}
	}
	labelled := filepath.Join(t.TempDir(), "labels.jsonl")
	if err := runDealsLabel([]string{"-dir", dir, "-out", labelled}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(labelled)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("label wrote no rows")
	}
	var check dealLabel
	if err := json.Unmarshal(data[:len(data)-1], &check); err != nil {
		t.Fatalf("label row: %v", err)
	}
	if check.Deal != rec.ID || len(check.Hands) != len(row.Hands) {
		t.Fatalf("label row mismatch: %+v", check)
	}

	// eval: compare the recorded rule-bot choices with the current bot in the same position.
	evals := filepath.Join(t.TempDir(), "eval.jsonl")
	if err := runDealsEval([]string{"-dir", dir, "-deals", "1", "-out", evals, "-samples", "1", "-ms", "10"}); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(evals)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("eval wrote no rows")
	}
	var evalRow dealEvalRow
	first := data
	if i := bytes.IndexByte(first, '\n'); i >= 0 {
		first = first[:i]
	}
	if err := json.Unmarshal(first, &evalRow); err != nil {
		t.Fatalf("eval row: %v", err)
	}
	if evalRow.Deal != rec.ID || evalRow.Bot == "" || evalRow.Recorded == "" {
		t.Fatalf("eval row incomplete: %+v", evalRow)
	}
}
