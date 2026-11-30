package game

import (
	"fmt"
	"math"
)

// HintRow is one line of the pass-or-play hint: the result of the first player in whole
// whists for one scenario, under every raspasy price of the table. A nil value means the
// scenario is not offered under that price: a six is the way out of the cheap raspasy,
// a seven of the dearer ones.
type HintRow struct {
	Kind   string `json:"kind"`   // "raspasy" (N tricks taken), "set" (contract set by N), "exit" (contract, "without three")
	Level  int    `json:"level"`  // contract level of a set or an exit: 6 or 7; zero for raspasy
	N      int    `json:"n"`      // tricks taken in the raspasy, or tricks short in the set
	Values []*int `json:"values"` // whole whists, one per price in Hint.Prices, nil where not offered
	// WithClean is, for raspasy only, the result when one of the other players stays clean
	// (takes no trick and writes to the pool) while Values holds the result when none does;
	// nil where that case is impossible. Sets and exits have no such pair.
	WithClean []*int `json:"withClean"`
}

// Hint is the table the interface shows when the player taps the city name in the header.
type Hint struct {
	Players int       `json:"players"`
	Prices  []int     `json:"prices"`
	Rows    []HintRow `json:"rows"`
}

func hintState(players int, rules Rules) (*State, error) {
	s, err := New(players, 30)
	if err != nil {
		return nil, err
	}
	s.Rules = &rules
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	if players == 4 {
		s.Dealer = 3
	}
	return s, nil
}

func hintWhists(s *State, seat int) int {
	return int(math.Round(float64(s.ResultNumerators()[seat]) / float64(len(s.Players))))
}

// hintSplit shares the rest of the tricks between the two other players as evenly as possible.
func hintSplit(rest int) (int, int) { return rest / 2, rest - rest/2 }

// hintSet is the result of the declarer of an own contract of the given level that is set by
// short tricks, both defenders whisting.
func hintSet(players int, rules Rules, level, short int) (int, error) {
	s, err := hintState(players, rules)
	if err != nil {
		return 0, err
	}
	contract := Contract{Level: level, Suit: 0}
	taken := level - short
	x, y := hintSplit(10 - taken)
	s.Contract = &contract
	s.Declarer = 0
	s.Defenders = []int{1, 2}
	s.TrickNo = 10
	if players == 4 {
		s.Defence = []int{0, 2, 2, 0}
		s.Taken = []int{taken, x, y, 0}
	} else {
		s.Defence = []int{0, 2, 2}
		s.Taken = []int{taken, x, y}
	}
	s.score()
	return hintWhists(s, 0), nil
}

// hintExit is the engine's own "without three" action: three tricks to the declarer's
// mountain, no whists for the defenders, and with four players the talon in the dealer's face.
func hintExit(players int, rules Rules, level int) (int, error) {
	s, err := hintState(players, rules)
	if err != nil {
		return 0, err
	}
	bid := Contract{Level: level, Suit: 0}
	s.Bid = &bid
	s.Declarer = 0
	s.Turn = 0
	s.Stage = "discard"
	next, err := Apply(s, Command{ID: ID(), Seat: 0, Revision: s.Revision, Action: "without-three"}, nil)
	if err != nil {
		return 0, err
	}
	return hintWhists(next, 0), nil
}

// BuildHint computes the table with the application's real scoring under the given
// agreements: an all-pass deal by tricks taken at each price; a six set by one, by two and
// its "without three" exit, offered under the lowest price only (the way out of cheap
// raspasy); and the same for a seven, offered under the dearer prices.
func BuildHint(rules Rules, players int) (Hint, error) {
	if players != 3 && players != 4 {
		return Hint{}, fmt.Errorf("hint: %d players", players)
	}
	if len(rules.PassPrices) == 0 {
		rules = DefaultRules()
	}
	var prices []int
	seen := map[int]bool{}
	for _, p := range rules.PassPrices {
		if p > 0 && !seen[p] {
			seen[p] = true
			prices = append(prices, p)
		}
	}
	h := Hint{Players: players, Prices: prices}

	// Raspasy: the first player takes t tricks. Without a clean opponent the rest is shared
	// evenly (both others take something); with one, the other player takes all the rest.
	// Two clean opponents (the first player takes everything) are not offered.
	raspasy := func(price int, taken [3]int) (*int, error) {
		s, err := hintState(players, rules)
		if err != nil {
			return nil, err
		}
		s.AllPass = true
		s.PassPrice = price
		s.TrickNo = 10
		if players == 4 {
			s.Taken = []int{taken[0], taken[1], taken[2], 0}
		} else {
			s.Taken = []int{taken[0], taken[1], taken[2]}
		}
		s.score()
		value := hintWhists(s, 0)
		return &value, nil
	}
	for t := 0; t <= 9; t++ {
		row := HintRow{Kind: "raspasy", N: t}
		for _, price := range prices {
			var plain *int
			if t <= 8 {
				x, y := hintSplit(10 - t)
				value, err := raspasy(price, [3]int{t, x, y})
				if err != nil {
					return Hint{}, err
				}
				plain = value
			}
			clean, err := raspasy(price, [3]int{t, 10 - t, 0})
			if err != nil {
				return Hint{}, err
			}
			row.Values = append(row.Values, plain)
			row.WithClean = append(row.WithClean, clean)
		}
		h.Rows = append(h.Rows, row)
	}
	// The column of the price 2 (or of the lowest price when the table has no 2).
	low := 0
	for i, p := range prices {
		if p == 2 {
			low = i
		}
	}
	offered := func(level, column int) bool {
		if len(prices) < 2 {
			return true
		}
		if level == 6 {
			return column == low
		}
		return column != low
	}
	add := func(kind string, level, n int, value int) {
		row := HintRow{Kind: kind, Level: level, N: n}
		for column := range prices {
			if offered(level, column) {
				v := value
				row.Values = append(row.Values, &v)
			} else {
				row.Values = append(row.Values, nil)
			}
		}
		h.Rows = append(h.Rows, row)
	}
	for _, level := range []int{6, 7} {
		for short := 1; short <= 2; short++ {
			value, err := hintSet(players, rules, level, short)
			if err != nil {
				return Hint{}, err
			}
			add("set", level, short, value)
		}
		value, err := hintExit(players, rules, level)
		if err != nil {
			return Hint{}, err
		}
		add("exit", level, 3, value)
	}
	return h, nil
}
