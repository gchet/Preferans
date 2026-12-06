package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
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

// botlab bidaudit measures how much better the first bidder could do than the bot does.
//
// For a hand dealt to the first bidder it samples the hidden cards K times and, with the same
// samples for every option, plays whole deals to the end with the first bid forced: pass, and
// the bidder's best few contracts by the bot's own simulation. All later decisions, and the
// other seats, use the ordinary bot. The mean result of each option is the real value of the
// bid against that bot, which no estimate by rollouts can match. The audit reports how often
// and by how much the best option beats what the bot does. The best option is picked on half
// of the samples and judged on the other half, so that picking the maximum of noisy means
// does not make the regret look bigger than it is.

type bidHandResult struct {
	Seed       int64              `json:"seed"`
	Hand       []string           `json:"hand"`
	Bot        string             `json:"bot"`       // what the bot bids
	Best       string             `json:"best"`      // option that looked best on half of the samples
	Means      map[string]float64 `json:"means"`     // mean points over all samples, per option (and "bot")
	Regret     float64            `json:"regret"`    // judged on the other half, averaged over both ways of splitting
	RawRegret  float64            `json:"rawRegret"` // best mean minus the bot's, on all samples (biased up)
	OptionList []string           `json:"options"`
	Aces       int                `json:"aces"`
	// Opts lists every compared option with the simulated value the bot saw and the real mean.
	Opts []auditOpt `json:"opts"`
}

// auditOpt is one compared first bid: Level 0 is passing.
type auditOpt struct {
	Name  string  `json:"name"`
	Level int     `json:"level"`
	Sim   float64 `json:"sim"`
	Real  float64 `json:"real"`
}

func forcedFirstBid(first *game.Contract, base game.LabPolicy) game.LabPolicy {
	p := base
	used := false
	baseBid := base.Bid
	p.Bid = func(c game.LabContext) (game.Command, bool) {
		if c.View.Stage == "auction" && !used {
			used = true
			if first == nil {
				return game.Command{Action: "pass"}, true
			}
			contract := *first
			return game.Command{Action: "bid", Contract: &contract}, true
		}
		if baseBid != nil {
			return baseBid(c)
		}
		return game.Command{}, false
	}
	return p
}

func runBidAudit(args []string) error {
	fs := flag.NewFlagSet("bidaudit", flag.ExitOnError)
	players := fs.Int("players", 3, "number of players (3 or 4)")
	hands := fs.Int("hands", 60, "first-bidder hands to audit")
	k := fs.Int("k", 24, "hidden-card samples per hand, the same for every option (even number)")
	top := fs.Int("top", 3, "contracts compared with passing, best by the bot's simulation")
	first := fs.Int("first", 0, "hands use seeds first+1, first+2, ...")
	minTricks := fs.Float64("min-tricks", 0, "audit only hands whose estimate of tricks in the best suit is at least this (0: every hand)")
	workers := fs.Int("workers", max(1, runtime.NumCPU()/2), "parallel hands")
	spec := fs.String("policy", "bid=sim,trump=sim,passaces=1,samples=30,ms=300", "policy of every seat except the forced first bid")
	rankSamples := fs.Int("rank-samples", 60, "samples of the simulation that picks the contracts to compare")
	name := fs.String("name", "", "run name (default: bidaudit-<time>)")
	dir := fs.String("dir", ".lab", "lab directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *workers < 1 || *hands < 1 || *k < 2 || *k%2 != 0 || *top < 1 || (*players != 3 && *players != 4) {
		return fmt.Errorf("need -workers >= 1, -hands >= 1, an even -k >= 2, -top >= 1 and -players 3 or 4")
	}
	config.Interface.LocalBotExactCardsLimit = 40
	base, err := game.ParseLabPolicy(*spec)
	if err != nil {
		return err
	}
	runName := *name
	if runName == "" {
		runName = "bidaudit-" + time.Now().Format("20060102-150405")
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
	var results []bidHandResult
	var failed []string
	jobs := make(chan int64)
	var wg sync.WaitGroup
	started := time.Now()
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for seed := range jobs {
				res, err := auditHand(*players, seed, *k, *top, *rankSamples, base)
				mu.Lock()
				if err != nil {
					failed = append(failed, fmt.Sprintf("hand %d: %v", seed, err))
				} else {
					results = append(results, res)
				}
				done := len(results) + len(failed)
				mu.Unlock()
				fmt.Printf("  %d/%d hands, %s elapsed\n", done, *hands, time.Since(started).Round(time.Second))
			}
		}()
	}
feed:
	for seed, sent := int64(*first+1), 0; sent < *hands; seed++ {
		if *minTricks > 0 && game.LabHandTricks(game.LabDeckForSeed(seed)[:10]) < *minTricks {
			continue
		}
		select {
		case jobs <- seed:
			sent++
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()

	sort.Slice(results, func(i, j int) bool { return results[i].Seed < results[j].Seed })
	data, _ := json.MarshalIndent(results, "", "  ")
	_ = os.WriteFile(filepath.Join(runDir, "bidaudit.json"), data, 0o644)

	var b strings.Builder
	if *minTricks > 0 {
		fmt.Fprintf(&b, "only hands with an estimate of at least %.2f tricks in the best suit\n", *minTricks)
	}
	fmt.Fprintf(&b, "bidaudit %s: %d hands, %d samples per option, top %d, policy %q, %d players\n", runName, len(results), *k, *top, *spec, *players)
	if len(results) > 0 {
		regrets := make([]float64, len(results))
		raw := make([]float64, len(results))
		big, equal := 0, 0
		for i, r := range results {
			regrets[i], raw[i] = r.Regret, r.RawRegret
			if r.Regret > 1 {
				big++
			}
			if r.Best == r.Bot {
				equal++
			}
		}
		m, se := meanSE(regrets)
		rm, rse := meanSE(raw)
		fmt.Fprintf(&b, "regret (best option picked on half the samples, judged on the other): %+.3f ± %.3f points per hand\n", m, se)
		fmt.Fprintf(&b, "raw regret (biased up by picking the maximum of noisy means):            %+.3f ± %.3f\n", rm, rse)
		fmt.Fprintf(&b, "hands where the judged regret exceeds one point: %d of %d; the best option equals the bot's bid: %d\n", big, len(results), equal)
		sort.Slice(results, func(i, j int) bool { return results[i].Regret > results[j].Regret })
		fmt.Fprintf(&b, "\nlargest regrets (hand, bot bids, best option, regret):\n")
		for i, r := range results {
			if i >= 10 {
				break
			}
			fmt.Fprintf(&b, "  %-40s bot: %-8s best: %-8s %+.2f\n", strings.Join(r.Hand, " "), r.Bot, r.Best, r.Regret)
		}
	}
	for i, f := range failed {
		if i == 3 {
			fmt.Fprintf(&b, "... and %d more failed hands\n", len(failed)-3)
			break
		}
		fmt.Fprintf(&b, "FAILED %s\n", f)
	}
	fmt.Print(b.String())
	return os.WriteFile(filepath.Join(runDir, "log.txt"), []byte(b.String()), 0o644)
}

func auditHand(players int, seed int64, k, top, rankSamples int, base game.LabPolicy) (bidHandResult, error) {
	deck0 := game.LabDeckForSeed(seed)
	hand := append([]game.Card(nil), deck0[:10]...)
	simOpt := base.Sim
	simOpt.Samples = rankSamples
	estimates, passSim, err := game.LabBidEstimates(players, deck0, seed, top, simOpt)
	if err != nil {
		return bidHandResult{}, err
	}
	var options []game.Contract
	for _, e := range estimates {
		options = append(options, e.Contract)
	}
	type option struct {
		name     string
		contract *game.Contract
	}
	opts := []option{{"pass", nil}}
	for i := range options {
		c := options[i]
		opts = append(opts, option{c.String(), &c})
	}
	start, err := game.LabAuctionStart(players, deck0)
	if err != nil {
		return bidHandResult{}, err
	}
	me := game.LabFirstBidder(start)
	// points[option][sample]; the last row is the bot itself
	points := make([][]float64, len(opts)+1)
	botBid := ""
	for o := range points {
		points[o] = make([]float64, k)
		for s := 0; s < k; s++ {
			deck := game.LabDeckWithHand(hand, seed*1000+int64(s)+1)
			policies := make([]game.LabPolicy, players)
			for i := range policies {
				policies[i] = base
			}
			if o < len(opts) {
				policies[me] = forcedFirstBid(opts[o].contract, base)
			} else {
				p := base
				baseBid := base.Bid
				p.Bid = func(c game.LabContext) (game.Command, bool) {
					if baseBid == nil {
						return game.Command{}, false
					}
					cmd, ok := baseBid(c)
					if c.View.Stage == "auction" && botBid == "" {
						switch {
						case ok && cmd.Contract != nil:
							botBid = cmd.Contract.String()
						default:
							botBid = "pass/rules"
						}
					}
					return cmd, ok
				}
				policies[me] = p
			}
			r := game.PlayLabDeck(players, deck, seed*7919+int64(s)+1, policies)
			if r.Err != nil {
				label := "bot"
				if o < len(opts) {
					label = opts[o].name
				}
				return bidHandResult{}, fmt.Errorf("option %s, sample %d: %w", label, s, r.Err)
			}
			points[o][s] = r.Points(me)
		}
	}
	mean := func(values []float64, parity int) float64 {
		sum, n := 0.0, 0
		for s, v := range values {
			if parity < 0 || s%2 == parity {
				sum += v
				n++
			}
		}
		return sum / float64(n)
	}
	bestOn := func(parity int) int {
		best := 0
		for o := 1; o < len(opts); o++ {
			if mean(points[o], parity) > mean(points[best], parity) {
				best = o
			}
		}
		return best
	}
	bot := len(opts)
	regret := 0.0
	for _, pick := range []int{0, 1} {
		b := bestOn(pick)
		regret += (mean(points[b], 1-pick) - mean(points[bot], 1-pick)) / 2
	}
	allBest := bestOn(-1)
	res := bidHandResult{Seed: seed, Bot: botBid, Best: opts[allBest].name, Means: map[string]float64{}, Regret: regret,
		RawRegret: mean(points[allBest], -1) - mean(points[bot], -1)}
	for _, c := range hand {
		res.Hand = append(res.Hand, c.String())
	}
	for o := range opts {
		res.Means[opts[o].name] = math.Round(mean(points[o], -1)*100) / 100
		res.OptionList = append(res.OptionList, opts[o].name)
	}
	res.Means["bot"] = math.Round(mean(points[bot], -1)*100) / 100
	for _, c := range hand {
		if c.Rank() == 7 {
			res.Aces++
		}
	}
	res.Opts = append(res.Opts, auditOpt{Name: "pass", Level: 0, Sim: passSim, Real: mean(points[0], -1)})
	for i, e := range estimates {
		res.Opts = append(res.Opts, auditOpt{Name: e.Contract.String(), Level: e.Contract.Level, Sim: e.Value, Real: mean(points[i+1], -1)})
	}
	return res, nil
}
