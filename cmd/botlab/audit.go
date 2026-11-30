package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"preferans/config"
	"preferans/internal/game"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// botlab audit looks for one kind of card-play decision and asks whether the
// bot's normal search agrees with a much larger search of the same position.
//
// The decision: the mover follows suit in a non-trump suit, holds exactly the ace
// and one smaller card of it, and the card led is higher than the small one, so the
// small card loses and the ace wins. Playing the small card ("ducking") keeps the
// ace but lets it be ruffed later; the user has seen the bot do that too often.

type auditCase struct {
	Deal       int64    `json:"deal"`
	Seat       int      `json:"seat"`
	Role       string   `json:"role"` // declarer or defender
	Contract   string   `json:"contract"`
	TrickNo    int      `json:"trickNo"`
	Hand       []string `json:"hand"`
	Trick      []string `json:"trick"`
	Played     string   `json:"played"`
	Reference  string   `json:"reference"`
	PlayedCard string   `json:"playedCard"`
	Gain       float64  `json:"gain"`   // playout value of the ace minus the small card, in points
	GainSE     float64  `json:"gainSE"` // its standard error over the playouts
	RefCard    string   `json:"referenceCard"`
}

func isAceDuck(c game.LabContext) (small, ace game.Card, ok bool) {
	v := c.View
	if v.Stage != "play" || v.Claim != nil || v.Contract == nil || v.Contract.Misere || v.AllPass || len(v.Trick) == 0 || len(v.Legal) != 2 {
		return 0, 0, false
	}
	led := v.Trick[0].Card
	suit := led.Suit()
	if suit == v.Contract.Suit {
		return 0, 0, false
	}
	var mine []game.Card
	// The legal cards are those of the hand being played, which with an open
	// defence is the partner's, not v.Hand.
	for _, card := range v.Legal {
		if card.Suit() == suit {
			mine = append(mine, card)
		}
	}
	if len(mine) != 2 {
		return 0, 0, false
	}
	hi, lo := mine[0], mine[1]
	if lo.Rank() > hi.Rank() {
		hi, lo = lo, hi
	}
	if hi.Rank() != 7 || led.Rank() < lo.Rank() || led.Rank() == 7 {
		return 0, 0, false
	}
	// Somebody already trumped: the ace cannot win, so ducking is not a choice.
	for _, p := range v.Trick {
		if p.Card.Suit() == v.Contract.Suit {
			return 0, 0, false
		}
	}
	return lo, hi, true
}

func runAudit(args []string) error {
	fs := flag.NewFlagSet("audit", flag.ExitOnError)
	players := fs.Int("players", 3, "number of players (3 or 4)")
	deals := fs.Int("deals", 200, "deals to play")
	first := fs.Int("first", 0, "deals use seeds first+1 .. first+deals")
	workers := fs.Int("workers", max(1, runtime.NumCPU()/2), "parallel deals")
	spec := fs.String("policy", "bid=sim,trump=sim", "policy of every seat")
	refSamples := fs.Int("ref-samples", 1500, "samples of the reference search")
	refMs := fs.Int("ref-ms", 40000, "time limit of the reference search in ms")
	mode := fs.String("mode", "search", "search: compare with a larger search; playout: play the rest of the deal out after each option")
	playouts := fs.Int("playouts", 12, "playout mode: continuations played per option")
	maxTrick := fs.Int("max-trick", 2, "playout mode: only decisions in tricks up to this index (0 is the first)")
	name := fs.String("name", "", "run name (default: audit-<time>)")
	dir := fs.String("dir", ".lab", "lab directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *workers < 1 || *deals < 1 || (*players != 3 && *players != 4) {
		return fmt.Errorf("need -workers >= 1, -deals >= 1 and -players 3 or 4")
	}
	config.Interface.LocalBotExactCardsLimit = 40
	base, err := game.ParseLabPolicy(*spec)
	if err != nil {
		return err
	}
	runName := *name
	if runName == "" {
		runName = "audit-" + time.Now().Format("20060102-150405")
	}
	runDir := filepath.Join(*dir, "runs", runName)
	if _, err := os.Stat(runDir); err == nil {
		return fmt.Errorf("run %q already exists in %s", runName, runDir)
	}
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var mu sync.Mutex
	var cases []auditCase
	jobs := make(chan int64)
	var wg sync.WaitGroup
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for seed := range jobs {
				policy := base
				policy.Observe = func(c game.LabContext, chosen game.Command) {
					small, ace, ok := isAceDuck(c)
					if !ok || len(chosen.Cards) != 1 {
						return
					}
					if *mode == "playout" {
						if c.View.TrickNo > *maxTrick {
							return
						}
						gain, gainSE, ok := forkGain(c, chosen, small, ace, base, *playouts, seed)
						if !ok {
							return
						}
						role := "defender"
						if c.View.Seat == c.View.Declarer {
							role = "declarer"
						}
						played := "ace"
						if chosen.Cards[0] == small {
							played = "small"
						}
						var trick []string
						for _, p := range c.View.Trick {
							trick = append(trick, p.Card.String())
						}
						entry := auditCase{Deal: seed, Seat: c.View.Seat, Role: role, Contract: c.View.Contract.String(), TrickNo: c.View.TrickNo,
							Trick: trick, Played: played, PlayedCard: chosen.Cards[0].String(), Gain: gain, GainSE: gainSE}
						mu.Lock()
						cases = append(cases, entry)
						mu.Unlock()
						return
					}
					rctx, cancel := context.WithTimeout(context.Background(), time.Duration(*refMs)*time.Millisecond)
					ref, _ := game.SearchBotCommand(rctx, c.Situation(), game.SearchOptions{Samples: *refSamples, ExactCards: config.Interface.LocalBotExactCards, Seed: seed*7 + 1})
					cancel()
					if len(ref.Cards) != 1 {
						return
					}
					label := func(card game.Card) string {
						switch card {
						case small:
							return "small"
						case ace:
							return "ace"
						}
						return "other"
					}
					role := "defender"
					if c.View.Seat == c.View.Declarer {
						role = "declarer"
					}
					var hand, trick []string
					for _, card := range c.View.Hand {
						hand = append(hand, card.String())
					}
					for _, p := range c.View.Trick {
						trick = append(trick, p.Card.String())
					}
					entry := auditCase{Deal: seed, Seat: c.View.Seat, Role: role, Contract: c.View.Contract.String(), TrickNo: c.View.TrickNo,
						Hand: hand, Trick: trick, Played: label(chosen.Cards[0]), Reference: label(ref.Cards[0]), PlayedCard: chosen.Cards[0].String(), RefCard: ref.Cards[0].String()}
					mu.Lock()
					cases = append(cases, entry)
					mu.Unlock()
				}
				policies := make([]game.LabPolicy, *players)
				for i := range policies {
					policies[i] = policy
				}
				game.PlayLabDeal(*players, seed, policies)
			}
		}()
	}
feed:
	for d := 0; d < *deals; d++ {
		select {
		case jobs <- int64(*first + d + 1):
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()

	sort.Slice(cases, func(i, j int) bool { return cases[i].Deal < cases[j].Deal })
	data, _ := json.MarshalIndent(cases, "", "  ")
	_ = os.WriteFile(filepath.Join(runDir, "audit.json"), data, 0o644)
	var b strings.Builder
	fmt.Fprintf(&b, "audit %s: %d deals, policy %q, reference %d samples\n", runName, *deals, *spec, *refSamples)
	fmt.Fprintf(&b, "decisions found (ace and one smaller card of a non-trump suit, the small card loses): %d\n", len(cases))
	for _, role := range []string{"all", "declarer", "defender"} {
		counts := map[string]int{}
		n := 0
		for _, c := range cases {
			if role != "all" && c.Role != role {
				continue
			}
			n++
			counts["played "+c.Played]++
			counts["reference "+c.Reference]++
			if c.Played != c.Reference {
				counts["disagree"]++
			}
			if c.Played == "small" && c.Reference == "ace" {
				counts["small-but-ref-ace"]++
			}
			if c.Played == "ace" && c.Reference == "small" {
				counts["ace-but-ref-small"]++
			}
		}
		fmt.Fprintf(&b, "%-8s n=%-4d played small %-4d ace %-4d | reference small %-4d ace %-4d | disagree %-4d (small where ref ace %d, ace where ref small %d)\n",
			role, n, counts["played small"], counts["played ace"], counts["reference small"], counts["reference ace"], counts["disagree"], counts["small-but-ref-ace"], counts["ace-but-ref-small"])
	}
	if *mode == "playout" {
		b.Reset()
		fmt.Fprintf(&b, "audit %s (playout): %d deals, policy %q, %d playouts per option, tricks up to %d\n", runName, *deals, *spec, *playouts, *maxTrick)
		fmt.Fprintf(&b, "gain = value of playing the ace minus value of the small card, in points for the mover's side\n")
		for _, group := range []struct{ name, role, played string }{
			{"all", "", ""}, {"bot played small", "", "small"}, {"bot played ace", "", "ace"},
			{"declarer, played small", "declarer", "small"}, {"defender, played small", "defender", "small"},
		} {
			var gains []float64
			for _, c := range cases {
				if (group.role == "" || c.Role == group.role) && (group.played == "" || c.Played == group.played) {
					gains = append(gains, c.Gain)
				}
			}
			if len(gains) == 0 {
				fmt.Fprintf(&b, "%-26s n=0\n", group.name)
				continue
			}
			mean, se := meanSE(gains)
			fmt.Fprintf(&b, "%-26s n=%-4d mean gain %+.3f  se %.3f\n", group.name, len(gains), mean, se)
		}
	}
	fmt.Print(b.String())
	return os.WriteFile(filepath.Join(runDir, "log.txt"), []byte(b.String()), 0o644)
}
