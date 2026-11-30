package game

import "testing"

// hintValue returns the value of a row under a price; ok is false for an empty cell.
func hintValue(t *testing.T, h Hint, kind string, level, n, price int) (int, bool) {
	t.Helper()
	column := -1
	for i, p := range h.Prices {
		if p == price {
			column = i
		}
	}
	if column < 0 {
		t.Fatalf("price %d is not in %v", price, h.Prices)
	}
	for _, row := range h.Rows {
		if row.Kind == kind && row.Level == level && row.N == n {
			if row.Values[column] == nil {
				return 0, false
			}
			return *row.Values[column], true
		}
	}
	t.Fatalf("no %s row of level %d with n=%d", kind, level, n)
	return 0, false
}

// The hint is computed with the real scorer, so its numbers are pinned here: they are
// the reference values worked out for the players' hint (whists, first player).
func TestBuildHintThreePlayers(t *testing.T) {
	h, err := BuildHint(DefaultRules(), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Prices) != 3 || h.Prices[0] != 2 || h.Prices[1] != 4 || h.Prices[2] != 8 {
		t.Fatalf("prices = %v", h.Prices)
	}
	for _, c := range []struct {
		kind            string
		level, n, price int
		want            int
	}{
		{"raspasy", 0, 0, 2, 93}, {"raspasy", 0, 0, 4, 187}, {"raspasy", 0, 3, 4, 13}, {"raspasy", 0, 10, 8, -640},
		{"set", 7, 1, 4, -101}, {"set", 7, 2, 4, -179}, {"exit", 7, 3, 4, -160},
		{"set", 6, 1, 2, -55}, {"set", 6, 2, 2, -93}, {"exit", 6, 3, 2, -80},
	} {
		got, ok := hintValue(t, h, c.kind, c.level, c.n, c.price)
		if !ok || got != c.want {
			t.Errorf("%s of %d, n=%d at price %d = %d (present %v), want %d", c.kind, c.level, c.n, c.price, got, ok, c.want)
		}
	}
	if len(h.Rows) != 11+2*3 {
		t.Fatalf("%d rows", len(h.Rows))
	}
}

// A six is the way out of the cheap raspasy and a seven of the dearer ones: each is
// offered under its own prices only.
func TestBuildHintOffersSixesAndSevensUnderTheirOwnPrices(t *testing.T) {
	h, err := BuildHint(DefaultRules(), 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range h.Rows {
		for column, price := range h.Prices {
			present := row.Values[column] != nil
			want := true
			switch {
			case row.Kind != "raspasy" && row.Level == 6:
				want = price == 2
			case row.Kind != "raspasy" && row.Level == 7:
				want = price != 2
			}
			if present != want {
				t.Errorf("%s of %d, n=%d under price %d: present %v, want %v", row.Kind, row.Level, row.N, price, present, want)
			}
		}
	}
}

func TestBuildHintFourPlayers(t *testing.T) {
	h, err := BuildHint(DefaultRules(), 4)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := hintValue(t, h, "raspasy", 0, 0, 2); got != 80 {
		t.Errorf("raspasy 0 at price 2 = %d, want 80", got)
	}
	// With four players the talon is thrown in the dealer's face: -164 with the default
	// penalty in whists, against -160 with three players; a six gives -82 against -80.
	if got, _ := hintValue(t, h, "exit", 7, 3, 4); got != -164 {
		t.Errorf("exit of a seven = %d, want -164", got)
	}
	if got, _ := hintValue(t, h, "exit", 6, 3, 2); got != -82 {
		t.Errorf("exit of a six = %d, want -82", got)
	}
	mountain := DefaultRules()
	mountain.TalonPenalty = "mountain"
	hm, err := BuildHint(mountain, 4)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := hintValue(t, hm, "exit", 7, 3, 4); got != -160 {
		t.Errorf("exit with the penalty in the mountain = %d, want -160", got)
	}
}

func TestBuildHintRejectsOtherPlayerCounts(t *testing.T) {
	if _, err := BuildHint(DefaultRules(), 5); err == nil {
		t.Fatal("five players accepted")
	}
}
