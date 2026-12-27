package app

import (
	"fmt"
	"strings"

	"preferans/internal/game"
)

// raspasyMany: more than four tricks in an all-pass deal is worth an emotional remark.
const raspasyMany = 5

// banter is a table situation worth a remark. It is built from public data only.
type banter struct {
	Kind      string  // phrase bank key without the _self/_other suffix
	Subject   int     // seat the situation is about, -1 for none
	Personal  bool    // the bank has separate _self and _other lines
	Amount    int     // tricks taken, or tricks short of the contract
	Intensity int     // 0 routine .. 3 very emotional
	Big       bool    // ignores the cooldown and is voiced by the model when possible
	Chance    float64 // probability of a routine remark
}

var leadKinds = []string{"lead_spades", "lead_clubs", "lead_diamonds", "lead_hearts"}

// detectBanter compares the state before and after a command.
func detectBanter(prev, next *game.State, action string) (banter, bool) {
	n := len(next.Players)
	ended := next.Stage == "round" || next.Stage == "finished"
	wasEnded := prev.Stage == "round" || prev.Stage == "finished"
	declarer := next.Declarer
	hasDeclarer := declarer >= 0 && declarer < n
	if ended && !wasEnded {
		if next.Stage == "finished" {
			return banter{Kind: "party_end", Subject: -1, Big: true, Intensity: 2}, true
		}
		if action == "without-three" && hasDeclarer {
			return banter{Kind: "set", Subject: declarer, Personal: true, Amount: 3, Intensity: 3, Big: true}, true
		}
		if next.AllPass {
			return banter{Kind: "raspasy_end", Subject: -1, Chance: 0.6}, true
		}
		if next.Contract == nil || !hasDeclarer || declarer >= len(next.Taken) {
			return banter{}, false
		}
		taken := next.Taken[declarer]
		if next.Contract.Misere {
			if taken == 0 {
				return banter{Kind: "misere_made", Subject: declarer, Personal: true, Big: true, Intensity: 2}, true
			}
			return banter{Kind: "misere_caught", Subject: declarer, Personal: true, Amount: taken, Big: true, Intensity: min(3, taken+1)}, true
		}
		short := next.Contract.Level - taken
		if short > 0 && (next.TrickNo > 0 || len(next.Trick) > 0) {
			return banter{Kind: "set", Subject: declarer, Personal: true, Amount: short, Intensity: min(3, short), Big: true}, true
		}
		return banter{Kind: "made", Subject: declarer, Personal: true, Chance: 0.6}, true
	}
	if next.Stage == "auction" && prev.Stage != "auction" {
		return banter{Kind: "deal_start", Subject: -1, Chance: 0.3}, true
	}
	if next.AllPass && !prev.AllPass {
		return banter{Kind: "raspasy_start", Subject: -1, Chance: 0.8}, true
	}
	if prev.Contract == nil && next.Contract != nil && hasDeclarer {
		if next.Contract.Misere {
			return banter{Kind: "misere", Subject: declarer, Personal: true, Big: true, Intensity: 2}, true
		}
		return banter{Kind: "contract", Subject: declarer, Personal: true, Chance: 0.5}, true
	}
	if next.AllPass && len(prev.Taken) == len(next.Taken) {
		for seat, taken := range next.Taken {
			if taken > prev.Taken[seat] && taken >= raspasyMany {
				level := 1
				if taken >= 8 {
					level = 3
				} else if taken >= 6 {
					level = 2
				}
				return banter{Kind: fmt.Sprintf("take%d", level), Subject: seat, Personal: true, Amount: taken, Intensity: level, Big: true}, true
			}
		}
	}
	if len(prev.Defence) == len(next.Defence) {
		for seat, d := range next.Defence {
			if d == prev.Defence[seat] || !next.Players[seat].Bot {
				continue
			}
			kind := map[int]string{1: "pass_self", 2: "whist_self", 3: "half_self"}[d]
			if kind != "" {
				return banter{Kind: kind, Subject: seat, Chance: 0.35}, true
			}
		}
	}
	if next.Stage == "play" && len(next.Trick) == 1 && len(prev.Trick) != 1 {
		suit := next.Trick[0].Card.Suit()
		chance := 0.08
		if suit == 2 {
			chance = 0.3
		}
		return banter{Kind: leadKinds[suit], Subject: next.Trick[0].Seat, Chance: chance}, true
	}
	return banter{}, false
}

func pluralSlavic(n int, one, few, many string) string {
	if n%10 == 1 && n%100 != 11 {
		return one
	}
	if n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14) {
		return few
	}
	return many
}

// fillBanter substitutes {name}, {tricks} and {short} in a bank line.
func fillBanter(line, language, name string, amount int) string {
	var tricks, short string
	words := map[string][]string{
		"ru": {"", "без одной", "без двух", "без трёх", "без четырёх"},
		"uk": {"", "без однієї", "без двох", "без трьох", "без чотирьох"},
		"en": {"", "one short", "two short", "three short", "four short"},
	}[language]
	if amount > 0 && amount < len(words) {
		short = words[amount]
	} else if language == "en" {
		short = fmt.Sprintf("%d short", amount)
	} else {
		short = fmt.Sprintf("без %d", amount)
	}
	switch language {
	case "en":
		tricks = fmt.Sprintf("%d tricks", amount)
		if amount == 1 {
			tricks = "1 trick"
		}
	case "uk":
		tricks = fmt.Sprintf("%d %s", amount, pluralSlavic(amount, "взятка", "взятки", "взяток"))
	default:
		tricks = fmt.Sprintf("%d %s", amount, pluralSlavic(amount, "взятка", "взятки", "взяток"))
	}
	out := strings.NewReplacer("{name}", name, "{tricks}", tricks, "{short}", short).Replace(line)
	runes := []rune(out)
	if len(runes) > 0 {
		out = strings.ToUpper(string(runes[:1])) + string(runes[1:])
	}
	return out
}
