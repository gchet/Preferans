package game

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// The Go feature vector must match the one the network was trained on: a mismatch would feed
// the weights an input they never saw and quietly ruin every estimate.
func TestEval10FeaturesMatchTraining(t *testing.T) {
	data, err := os.ReadFile("testdata/eval10_features.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []struct {
			Hand     []int     `json:"hand"`
			Trump    int       `json:"trump"`
			Features []float64 `json:"features"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) == 0 {
		t.Fatal("no golden cases")
	}
	for i, c := range file.Cases {
		hand := make([]Card, len(c.Hand))
		for j, card := range c.Hand {
			hand[j] = Card(card)
		}
		got := eval10Features(hand, c.Trump)
		if len(c.Features) != len(got) {
			t.Fatalf("case %d: %d features, want %d", i, len(got), len(c.Features))
		}
		for j, want := range c.Features {
			if math.Abs(float64(got[j])-want) > 1e-5 {
				t.Fatalf("case %d (trump %d) feature %d = %v, want %v", i, c.Trump, j, got[j], want)
			}
		}
	}
}

// The embedded weights must load, and the estimate must stay in the range tricks live in: the
// blob is shipped inside the binary, so a broken one has to fail here, not at a table.
func TestEval10LoadsAndEstimates(t *testing.T) {
	net, err := eval10()
	if err != nil {
		t.Fatal(err)
	}
	if net.width <= 0 || net.depth <= 0 {
		t.Fatalf("net %dx%d", net.width, net.depth)
	}
	if !net.trained {
		t.Skip("placeholder weights: the ordering holds only for a trained model")
	}
	strong := []Card{7, 15, 23, 31, 6, 14, 22, 30, 5, 13}
	weak := []Card{0, 1, 2, 3, 8, 9, 10, 11, 16, 17}
	for suit := 0; suit < 5; suit++ {
		value, ok := eval10Tricks(strong, suit)
		if !ok {
			t.Fatal("no estimate")
		}
		if math.IsNaN(value) || math.IsInf(value, 0) || value < -1 || value > 11 {
			t.Fatalf("estimate %v for a strong hand in suit %d", value, suit)
		}
		weakValue, _ := eval10Tricks(weak, suit)
		if weakValue > value+1e-9 {
			t.Fatalf("suit %d: the weak hand %v is rated above the strong one %v", suit, weakValue, value)
		}
	}
}
// The evaluator is a drop-in replacement for handTricks and must not be used unless asked:
// the application leaves it off, and a stale weight file must never change the shipped bot.
func TestSimTricksUsesTheEvaluatorOnlyWhenAsked(t *testing.T) {
	hand := []Card{7, 15, 23, 31, 6, 14, 22, 30, 5, 13}
	off := &SimOptions{}
	if got := simTricks(off, true, hand, 0); got != handTricks(hand, 0) {
		t.Fatalf("without the option the estimate %v differs from handTricks %v", got, handTricks(hand, 0))
	}
	on := &SimOptions{UseEval: true}
	value := simTricks(on, true, hand, 0)
	if math.IsNaN(value) || math.IsInf(value, 0) {
		t.Fatalf("evaluator estimate %v", value)
	}
	if net, err := eval10(); err == nil && !net.trained {
		// Placeholder weights: the number is meaningless, only the plumbing is being tested.
		if value == handTricks(hand, 0) && value != 0 {
			t.Fatal("the evaluator returned exactly handTricks; the option is not wired")
		}
	}
}

// The Go forward pass must reproduce the trained network exactly enough: the weights are the
// model, and a mismatched activation or layout would change every estimate silently.
func TestEval10MatchesTheExport(t *testing.T) {
	data, err := os.ReadFile("testdata/eval10_estimates.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Trained bool `json:"trained"`
		Cases   []struct {
			Hand     []int   `json:"hand"`
			Trump    int     `json:"trump"`
			Estimate float64 `json:"estimate"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if !file.Trained {
		t.Skip("golden estimates belong to placeholder weights")
	}
	for i, c := range file.Cases {
		hand := make([]Card, len(c.Hand))
		for j, card := range c.Hand {
			hand[j] = Card(card)
		}
		got, ok := eval10Tricks(hand, c.Trump)
		if !ok {
			t.Fatalf("case %d: no estimate", i)
		}
		if math.Abs(got-c.Estimate) > 1e-4 {
			t.Fatalf("case %d (trump %d): %v, python says %v", i, c.Trump, got, c.Estimate)
		}
	}
}