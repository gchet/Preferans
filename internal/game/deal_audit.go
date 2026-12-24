package game

import (
	"context"
	"errors"
	"math/rand"
	"time"
)

// DefenceAudit judges one recorded whist, pass or half decision with every card known: what the
// seat would get for each answer, the partner keeping the answer he really ended with, when all
// three then play perfectly with open cards. It is hindsight: the player did not see the cards.
type DefenceAudit struct {
	Deal                   string
	Round                  int
	Seat                   int
	Name, Source           string
	Level, Suit            int
	First                  bool // the first defender
	Stage, Action          string
	Answers                []string // what each variant answers in the same position
	PartnerEnd             int    // the partner's final answer: 1 pass, 2 whist, 3 half
	Tricks                 int    // tricks of the two defenders with open cards
	Whist, Pass, Half      float64
	CanHalf                bool
}

// AuditDefence returns one row for every recorded defence decision of the deal.
func AuditDefence(rec *DealRecord, seed int64, variants []SimOptions) ([]DefenceAudit, error) {
	var rows []DefenceAudit
	var states []*State
	var events []DealEvent
	_, err := replay(rec, func(index int, s *State, ev DealEvent) error {
		if s.Contract == nil || s.AllPass || s.Contract.Misere {
			return nil
		}
		if s.Stage == "defend" || s.Stage == "return" || s.Stage == "option" {
			states = append(states, s.Clone())
			events = append(events, ev)
		}
		return nil
	})
	if err != nil || len(states) == 0 {
		return nil, err
	}
	// the final answer of every seat is its last recorded one
	var final [4]int
	for _, ev := range events {
		if answer := map[string]int{"pass": 1, "whist": 2, "half": 3}[ev.Action]; answer != 0 && ev.Seat < 4 {
			final[ev.Seat] = answer
		}
	}
	base := states[0]
	declarer, contract := base.Declarer, *base.Contract
	view, _ := base.BotChoices(base.Defenders[0], nil)
	e := newSimEvaluator(view.View, seed)
	var hands [4]uint32
	for seat := range base.Hands {
		if seat < 4 {
			hands[seat] = simMask(base.Hands[seat])
		}
	}
	// the table-backed exact solver (as LabExactTricks): the playout's plain minimax is far too
	// slow for a whole deal
	p := searchPosition{dealer: -1, declarer: declarer, turn: e.active[0], contract: contract, active: e.active, hands: hands}
	if e.n == 4 {
		p.dealer = e.v.Dealer
	}
	solver := &searchEngine{ctx: context.Background(), view: base.View(declarer), rng: rand.New(rand.NewSource(seed))}
	defer solver.release()
	solved, ok := solver.exact(p)
	if !ok {
		return nil, errors.New("the deal could not be solved")
	}
	taken, ok := labTricksFromValue(solver, p, solved)
	if !ok {
		return nil, errors.New("the trick distribution of the solved deal was not found")
	}
	tricks := 0
	for seat, n := range taken {
		if seat != declarer {
			tricks += n
		}
	}
	for i, s := range states {
		ev := events[i]
		if ev.Action != "whist" && ev.Action != "pass" && ev.Action != "half" {
			continue
		}
		seat := ev.Seat
		partner := s.Defenders[0] + s.Defenders[1] - seat
		end := 1
		if partner < 4 && final[partner] != 0 {
			end = final[partner]
		}
		value := func(mine int) float64 {
			var def [4]int
			def[seat], def[partner] = mine, end
			t := taken
			if mine != 2 && end != 2 {
				t = [4]int{}
				t[declarer] = contract.Level
			}
			return e.score(contract, declarer, t, def)[seat]
		}
		situation, _ := s.BotChoices(seat, nil)
		answers := make([]string, len(variants))
		for k := range variants {
			opt := variants[k]
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			command, ok := simWhist(ctx, &opt, situation.View, seed+int64(i))
			cancel()
			if !ok {
				command = BotCommand(situation.View)
			}
			answers[k] = command.Action
		}
		row := DefenceAudit{Deal: rec.ID, Round: rec.Round, Seat: seat, Source: ev.Source, Level: contract.Level, Suit: contract.Suit,
			First: seat == s.Defenders[0], Stage: s.Stage, Action: ev.Action, Answers: answers, PartnerEnd: end, Tricks: tricks,
			Whist: value(2), Pass: value(1), CanHalf: hasAction(situation.View, "half")}
		if row.CanHalf {
			row.Half = value(3)
		}
		for _, p := range rec.Players {
			if p.Seat == seat {
				row.Name = p.Name
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}
