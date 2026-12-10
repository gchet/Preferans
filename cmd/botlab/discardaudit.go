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

// botlab discardaudit measures how good the bot's discard and final contract are.
//
// Whole deals are played with the ordinary bot at every seat. At the first discard of each deal
// (the declarer holds twelve cards) the state is cloned and the deal is played to the end once
// for each of the declarer's best few discards by the bot's own simulation, the same hidden
// cards for every option; the first option is what the bot does. Each deal is one realisation
// of the hidden cards, so only many deals tell the options apart. The results go in the same
// form as bidaudit's, and botlab bidfit -file discardaudit.json calibrates the simulation and
// judges decision rules on them.

func runDiscardAudit(args []string) error {
	fs := flag.NewFlagSet("discardaudit", flag.ExitOnError)
	players := fs.Int("players", 3, "number of players (3 or 4)")
	deals := fs.Int("deals", 200, "deals to play (only those with a discard are audited)")
	top := fs.Int("top", 4, "discards compared, best by the bot's simulation")
	first := fs.Int("first", 0, "deals use seeds first+1, first+2, ...")
	workers := fs.Int("workers", max(1, runtime.NumCPU()/2), "parallel deals")
	spec := fs.String("policy", "bid=sim,trump=sim,whist=sim,passsim=1,samples=30,ms=300", "policy of every seat")
	name := fs.String("name", "", "run name (default: discardaudit-<time>)")
	dir := fs.String("dir", ".lab", "lab directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *workers < 1 || *deals < 1 || *top < 2 || (*players != 3 && *players != 4) {
		return fmt.Errorf("need -workers >= 1, -deals >= 1, -top >= 2 and -players 3 or 4")
	}
	config.Interface.LocalBotExactCardsLimit = 40
	base, err := game.ParseLabPolicy(*spec)
	if err != nil {
		return err
	}
	if base.Discard == nil {
		return fmt.Errorf("policy %q has no simulated discard (add trump=sim)", *spec)
	}
	runName := *name
	if runName == "" {
		runName = "discardaudit-" + time.Now().Format("20060102-150405")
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
	played := 0
	jobs := make(chan int64)
	var wg sync.WaitGroup
	started := time.Now()
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for seed := range jobs {
				res, ok, err := auditDiscard(*players, seed, *top, base)
				mu.Lock()
				played++
				switch {
				case err != nil:
					failed = append(failed, fmt.Sprintf("deal %d: %v", seed, err))
				case ok:
					results = append(results, res)
				}
				fmt.Printf("  %d/%d deals, %d with a discard, %s elapsed\n", played, *deals, len(results), time.Since(started).Round(time.Second))
				mu.Unlock()
			}
		}()
	}
feed:
	for i := 0; i < *deals; i++ {
		select {
		case jobs <- int64(*first + i + 1):
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()

	sort.Slice(results, func(i, j int) bool { return results[i].Seed < results[j].Seed })
	data, _ := json.MarshalIndent(results, "", "  ")
	_ = os.WriteFile(filepath.Join(runDir, "discardaudit.json"), data, 0o644)

	var b strings.Builder
	fmt.Fprintf(&b, "discardaudit %s: %d deals played, %d discards audited, top %d, policy %q, %d players\n", runName, played, len(results), *top, *spec, *players)
	if len(results) > 0 {
		bot, best, differs := make([]float64, len(results)), make([]float64, len(results)), 0
		for i, r := range results {
			top := math.Inf(-1)
			for _, o := range r.Opts {
				top = math.Max(top, o.Real)
			}
			bot[i], best[i] = r.Opts[0].Real, top
			if r.Opts[0].Real < top-1e-9 {
				differs++
			}
		}
		mb, seb := meanSE(bot)
		mt, set := meanSE(best)
		fmt.Fprintf(&b, "the bot's discard: %+.3f ± %.3f points per discard; the best of the compared options in hindsight: %+.3f ± %.3f (optimistic: it knows the hidden cards);\nthe bot's choice is not the best in hindsight in %d of %d\n", mb, seb, mt, set, differs, len(results))
	}
	for i, f := range failed {
		if i == 3 {
			fmt.Fprintf(&b, "... and %d more failed deals\n", len(failed)-3)
			break
		}
		fmt.Fprintf(&b, "FAILED %s\n", f)
	}
	b.WriteString("next: botlab bidfit -file discardaudit.json -runs " + runName + "\n")
	fmt.Print(b.String())
	return os.WriteFile(filepath.Join(runDir, "log.txt"), []byte(b.String()), 0o644)
}

// auditDiscard plays the deal of the seed and, at its first discard, every compared option.
func auditDiscard(players int, seed int64, top int, base game.LabPolicy) (bidHandResult, bool, error) {
	var res bidHandResult
	audited := false
	var declarer int
	var failure error
	hook := func(c game.LabContext) (game.Command, bool) {
		if !audited {
			audited = true
			options := game.LabDiscardOptions(c.View, c.Seed, base.Sim, top)
			if len(options) >= 2 {
				declarer = c.Seat
				clone := c.State.Clone()
				for k, o := range options {
					policies := make([]game.LabPolicy, players)
					for i := range policies {
						policies[i] = base
					}
					forced := base
					forced.Discard = game.LabForceDiscard(o)
					policies[c.Seat] = forced
					r := game.ResumeLabDeal(clone.Clone(), seed, policies)
					if r.Err != nil {
						failure = fmt.Errorf("option %d: %w", k, r.Err)
						return game.Command{}, false
					}
					res.Opts = append(res.Opts, auditOpt{
						Name:  fmt.Sprintf("%s %s %s", o.Contract.String(), o.Cards[0].String(), o.Cards[1].String()),
						Level: o.Contract.Level, Sim: o.Value, Real: r.Points(c.Seat),
					})
				}
				for _, card := range c.View.Hand {
					res.Hand = append(res.Hand, card.String())
					if card.Rank() == 7 {
						res.Aces++
					}
				}
			}
		}
		return base.Discard(c)
	}
	policies := make([]game.LabPolicy, players)
	for i := range policies {
		policies[i] = base
		policies[i].Discard = hook
	}
	r := game.PlayLabDeal(players, seed, policies)
	if failure != nil {
		return res, false, failure
	}
	if r.Err != nil {
		return res, false, r.Err
	}
	if len(res.Opts) < 2 {
		return res, false, nil
	}
	res.Seed = seed
	res.Bot = res.Opts[0].Name
	res.Means = map[string]float64{"bot": math.Round(r.Points(declarer)*100) / 100}
	for _, o := range res.Opts {
		res.OptionList = append(res.OptionList, o.Name)
		res.Means[o.Name] = math.Round(o.Real*100) / 100
	}
	return res, true, nil
}
