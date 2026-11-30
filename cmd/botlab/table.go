package main

import (
	"fmt"
	"os"
	"preferans/internal/game"
	"strings"
)

// botlab table prints reference tables of deal results computed with the
// application's real scorer: all-pass deals by tricks taken, and the usual ways
// out of an all-pass deal (an own contract, made or set by one, two or three).

func newScoredState(players int) *game.State {
	s, err := game.New(players, 30)
	if err != nil {
		panic(err)
	}
	return s
}

func points(s *game.State) []float64 {
	nums := s.ResultNumerators()
	out := make([]float64, len(nums))
	for i, v := range nums {
		out[i] = float64(v) / float64(10*len(nums))
	}
	return out
}

// spread splits rest tricks between two seats as evenly as possible.
func spread(rest int) (int, int) { return rest / 2, rest - rest/2 }

func runTable(args []string) error {
	var b strings.Builder
	passPrice := 1
	fmt.Fprintf(&b, "Три игрока, правила по умолчанию. Очки — как в лаборатории: числитель результата / (10 × игроков); пуля и гора считаются 1:1, вист 0,1 очка.\n\n")

	fmt.Fprintf(&b, "## Распасы (цена за взятку %d), результат одного игрока\n\n", passPrice)
	fmt.Fprintf(&b, "Остальные взятки делятся между двумя другими игроками как можно ровнее; общий минимум взяток на столе «прощается».\n\n")
	fmt.Fprintf(&b, "| Моих взяток | Остальные | Я, очков | Каждый из двух других, очков |\n|---|---|---|---|\n")
	for t := 0; t <= 10; t++ {
		x, y := spread(10 - t)
		s := newScoredState(3)
		s.AllPass = true
		s.PassPrice = passPrice
		s.Taken = []int{t, x, y}
		s.TrickNo = 10
		game.ScoreForLab(s)
		p := points(s)
		fmt.Fprintf(&b, "| %d | %d и %d | %+.2f | %+.2f / %+.2f |\n", t, x, y, p[0], p[1], p[2])
	}

	fmt.Fprintf(&b, "\n## Уход от распасов: свой контракт, оба защитника вистуют\n\n")
	fmt.Fprintf(&b, "Заказавший берёт T взяток, остальные делят защитники поровну. Результат заказавшего и защитника.\n\n")
	fmt.Fprintf(&b, "| Контракт | Взяток | Итог | Заказавший, очков | Защитник, очков |\n|---|---|---|---|---|\n")
	for _, level := range []int{6, 7, 8} {
		for short := -1; short <= 3; short++ {
			taken := level - short
			if short == -1 {
				taken = level // made
			}
			if taken < 0 {
				continue
			}
			x, y := spread(10 - taken)
			s := newScoredState(3)
			c := game.Contract{Level: level, Suit: 0}
			s.Contract = &c
			s.Declarer = 0
			s.Defenders = []int{1, 2}
			s.Defence = []int{0, 2, 2}
			s.Taken = []int{taken, x, y}
			s.TrickNo = 10
			game.ScoreForLab(s)
			p := points(s)
			label := "сделан"
			if short > 0 {
				label = fmt.Sprintf("без %d", short)
			} else if short == 0 {
				continue
			}
			fmt.Fprintf(&b, "| %d | %d | %s | %+.2f | %+.2f |\n", level, taken, label, p[0], p[1])
		}
	}

	fmt.Fprintf(&b, "\n## Свой контракт сделан, защитники пасуют\n\n")
	fmt.Fprintf(&b, "| Контракт | Заказавший, очков | Каждый защитник, очков |\n|---|---|---|\n")
	for _, level := range []int{6, 7, 8} {
		s := newScoredState(3)
		c := game.Contract{Level: level, Suit: 0}
		s.Contract = &c
		s.Declarer = 0
		s.Defenders = []int{1, 2}
		s.Defence = []int{0, 1, 1}
		x, y := spread(10 - level)
		s.Taken = []int{level, x, y}
		s.TrickNo = 10
		game.ScoreForLab(s)
		p := points(s)
		fmt.Fprintf(&b, "| %d | %+.2f | %+.2f |\n", level, p[0], p[1])
	}
	fmt.Print(b.String())
	return os.WriteFile(".lab/table-raspasy.md", []byte(b.String()), 0o644)
}

// whists converts a seat's ResultNumerators entry to whists: the numerators have the
// player count as common denominator, and pool/mountain points are counted in tens.
func whists(s *game.State, seat int) float64 {
	return float64(s.ResultNumerators()[seat]) / float64(len(s.Players))
}

// hintRaspasy is the result of seat 0 in whists in an all-pass deal when it takes t tricks
// and the others share the rest as evenly as possible.
func hintRaspasy(players, price, t int) float64 {
	s := newScoredState(players)
	s.AllPass = true
	s.PassPrice = price
	x, y := spread(10 - t)
	if players == 4 {
		s.Dealer = 3
		s.Taken = []int{t, x, y, 0}
	} else {
		s.Taken = []int{t, x, y}
	}
	s.TrickNo = 10
	game.ScoreForLab(s)
	return whists(s, 0)
}

// hintExit is the result of the declarer (seat 0) of an own contract of the given level
// that is set by `short` tricks, both defenders whisting and sharing their tricks evenly.
func hintExit(players, level, short int) float64 {
	s := newScoredState(players)
	c := game.Contract{Level: level, Suit: 0}
	s.Contract = &c
	s.Declarer = 0
	s.Defenders = []int{1, 2}
	taken := level - short
	x, y := spread(10 - taken)
	if players == 4 {
		s.Dealer = 3
		s.Defence = []int{0, 2, 2, 0}
		s.Taken = []int{taken, x, y, 0}
	} else {
		s.Defence = []int{0, 2, 2}
		s.Taken = []int{taken, x, y}
	}
	s.TrickNo = 10
	game.ScoreForLab(s)
	return whists(s, 0)
}

func runHint(args []string) error {
	var b strings.Builder
	prices := []int{2, 4, 8}
	for _, players := range []int{3, 4} {
		exit, err := hintWithoutThree(players, 7, "")
		if err != nil {
			return err
		}
		exitMountain, _ := hintWithoutThree(players, 7, "mountain")
		set := hintExit(players, 7, 3)
		fmt.Fprintf(&b, "## %d игрока: пас (распасы) или семерная с уходом без трёх\n\n", players)
		fmt.Fprintf(&b, "Результат первого игрока в вистах. Цена распаса — за каждую взятку.\n\n")
		fmt.Fprintf(&b, "| Взято взяток на распасах | Распасы по 2 | Распасы по 4 | Распасы по 8 |\n|---|---|---|---|\n")
		for t := 0; t <= 10; t++ {
			fmt.Fprintf(&b, "| %d |", t)
			for _, p := range prices {
				fmt.Fprintf(&b, " %+.0f |", hintRaspasy(players, p, t))
			}
			fmt.Fprintf(&b, "\n")
		}
		fmt.Fprintf(&b, "| **Семерная, уход без трёх** | **%+.0f** | **%+.0f** | **%+.0f** |\n", exit, exit, exit)
		fmt.Fprintf(&b, "| Для сравнения: обычная подсадка без трёх (с вистами) | %+.0f | %+.0f | %+.0f |\n\n", set, set, set)
		if players == 4 {
			fmt.Fprintf(&b, "Штраф за прикуп «в морду» сдающему: в вистах (по умолчанию) %+.0f; в гору %+.0f.\n\n", exit, exitMountain)
		}
		fmt.Fprintf(&b, "Распас выгоднее ухода, пока взято не больше:")
		for _, p := range prices {
			best := -1
			for t := 0; t <= 10; t++ {
				if hintRaspasy(players, p, t) >= exit {
					best = t
				}
			}
			fmt.Fprintf(&b, " по %d — %d взяток;", p, best)
		}
		fmt.Fprintf(&b, "\n\n")
	}
	fmt.Print(b.String())
	return os.WriteFile(".lab/table-hint.md", []byte(b.String()), 0o644)
}

// hintWithoutThree is the result of the declarer (seat 0) of an own contract of the given
// level who announces "without three" (the application's own action, not an ordinary
// set): the declarer writes 3 tricks to the mountain, the defenders write no whists, and
// with four players the talon is thrown in the dealer's face (penalty "whists" or
// "mountain"). It runs the real engine action.
func hintWithoutThree(players, level int, penalty string) (float64, error) {
	s := newScoredState(players)
	rules := s.Agreements()
	rules.TalonPenalty = penalty
	s.Rules = &rules
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	bid := game.Contract{Level: level, Suit: 0}
	s.Bid = &bid
	s.Declarer = 0
	s.Turn = 0
	s.Stage = "discard"
	if players == 4 {
		s.Dealer = 3
	}
	next, err := game.Apply(s, game.Command{ID: game.ID(), Seat: 0, Revision: s.Revision, Action: "without-three"}, nil)
	if err != nil {
		return 0, err
	}
	return whists(next, 0), nil
}
