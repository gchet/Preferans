package main

import (
	"flag"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"preferans/internal/game"
)

// runDealsWhist puts every recorded whist, pass and half decision to the released rule and to
// the OwnChoice rule at each -risk, and totals by position what each answered at the first
// answer of the defence and what the answers lose with all cards open (game.AuditDefence).
func runDealsWhist(args []string) error {
	fs := flag.NewFlagSet("deals whist", flag.ContinueOnError)
	dir := fs.String("dir", filepath.Join(".lab", "server-deals"), "directory of recorded deals")
	risks := fs.String("risk", "1,0.5,0.25,0", "ownrisk values of the OwnChoice rule to try")
	if err := fs.Parse(args); err != nil {
		return err
	}
	records, err := loadDealRecords(*dir, nil)
	if err != nil {
		return err
	}
	variant := func(own bool, risk float64) game.SimOptions {
		o := game.DefaultSimOptions()
		o.Samples, o.Belief = 100, 0.7
		o.OwnChoice, o.NoHalfPass, o.RetPass, o.OwnRisk = own, own, own, risk
		o.SecondPass = false // the released baseline being audited still let the second defender whist
		return o
	}
	names, variants := []string{"released"}, []game.SimOptions{variant(false, 1)}
	for _, s := range strings.Split(*risks, ",") {
		risk, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return err
		}
		names, variants = append(names, "risk "+s), append(variants, variant(true, risk))
	}
	type total struct {
		n, whist, pass, half int
		lost                 float64
	}
	totals := map[string]*total{}
	for _, rec := range records {
		rows, err := game.AuditDefence(rec, 1, variants)
		if err != nil {
			fmt.Printf("%s: %v\n", rec.ID, err)
			continue
		}
		for _, r := range rows {
			value := map[string]float64{"whist": r.Whist, "pass": r.Pass}
			if r.CanHalf {
				value["half"] = r.Half
			}
			best := r.Whist
			for _, v := range value {
				best = max(best, v)
			}
			fmt.Printf("%.8s r%-3d %-14s %-9s %d/%d first=%-5v %-6s act=%-5s now=%s whist=%.2f pass=%.2f half=%.2f\n",
				r.Deal, r.Round, r.Name, r.Source, r.Level, r.Suit, r.First, r.Stage, r.Action, strings.Join(r.Answers, ","), r.Whist, r.Pass, r.Half)
			if r.Stage != "defend" {
				continue
			}
			position := "second"
			if r.First {
				position = "first"
			}
			who := "bots"
			if r.Source == "human" {
				who = "humans"
			}
			answers := append([]string{r.Action}, r.Answers...)
			labels := append([]string{"recorded " + who}, names...)
			for k, answer := range answers {
				key := position + " | " + labels[k]
				t := totals[key]
				if t == nil {
					t = &total{}
					totals[key] = t
				}
				t.n++
				switch answer {
				case "whist":
					t.whist++
				case "pass":
					t.pass++
				case "half":
					t.half++
				}
				if v, ok := value[answer]; ok {
					t.lost += best - v
				}
			}
		}
	}
	fmt.Println("\nTOTAL first answer of the defence")
	for _, position := range []string{"first", "second"} {
		for _, label := range append([]string{"recorded humans", "recorded bots"}, names...) {
			if t := totals[position+" | "+label]; t != nil {
				fmt.Printf("TOTAL %-6s %-16s n=%3d whist=%3d%% half=%3d%% lost=%6.1f per decision=%.2f\n",
					position, label, t.n, 100*t.whist/t.n, 100*t.half/t.n, t.lost, t.lost/float64(t.n))
			}
		}
	}
	return nil
}
