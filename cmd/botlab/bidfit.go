package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// botlab bidfit reads the results of one or more bidaudit runs and calibrates the bot's
// bidding offline. Every audited hand has, for passing and for the best few contracts, the
// value the simulation gave and the real mean result of bidding it. So any decision rule of
// the form "choose the option with the largest simulated value plus a bias by level" can be
// scored on the recorded hands without playing anything: the real result of the option it
// picks. The biases are fitted on one half of the hands and judged on the other.

func loadAudits(dir string, names []string, file string) ([]bidHandResult, error) {
	var all []bidHandResult
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, "runs", name, file))
		if err != nil {
			return nil, err
		}
		var part []bidHandResult
		if err := json.Unmarshal(data, &part); err != nil {
			return nil, err
		}
		for _, r := range part {
			if len(r.Opts) > 0 {
				all = append(all, r)
			}
		}
	}
	return all, nil
}

// pickValue is the real result of the option the rule picks on one hand. bias[level-5] is
// added to the simulated value of a contract of that level, passBias to the value of passing.
func pickValue(r bidHandResult, bias [6]float64) float64 {
	best, value := math.Inf(-1), 0.0
	for _, o := range r.Opts {
		score := o.Sim
		if o.Level == 0 {
			score += bias[0]
		} else if o.Level >= 6 && o.Level <= 10 {
			score += bias[o.Level-5]
		}
		if score > best {
			best, value = score, o.Real
		}
	}
	return value
}

func meanPick(rs []bidHandResult, bias [6]float64) float64 {
	if len(rs) == 0 {
		return 0
	}
	sum := 0.0
	for _, r := range rs {
		sum += pickValue(r, bias)
	}
	return sum / float64(len(rs))
}

// fitBias is a coordinate descent over a grid; index 0 (passing) stays at zero, only the
// contract levels move relative to it.
func fitBias(rs []bidHandResult) [6]float64 {
	var bias [6]float64
	best := meanPick(rs, bias)
	for round := 0; round < 4; round++ {
		improved := false
		for i := 1; i < 6; i++ {
			for b := -3.0; b <= 6.0; b += 0.25 {
				try := bias
				try[i] = b
				// Prefer the smaller bias on ties, so that an unused level stays at zero.
				if v := meanPick(rs, try); v > best+1e-9 || (math.Abs(v-best) < 1e-9 && math.Abs(b) < math.Abs(bias[i])) {
					if v > best+1e-9 {
						improved = true
					}
					best, bias = v, try
				}
			}
		}
		if !improved {
			break
		}
	}
	return bias
}

func runBidFit(args []string) error {
	fs := flag.NewFlagSet("bidfit", flag.ExitOnError)
	runs := fs.String("runs", "", "comma-separated bidaudit run names to pool")
	dir := fs.String("dir", ".lab", "lab directory")
	file := fs.String("file", "bidaudit.json", "results file of the runs (bidaudit.json, or discardaudit.json)")
	apply := fs.String("apply", "", "also judge these fixed biases on the pooled hands, e.g. bias8=6,bias9=3 (use hands that were not used to fit them)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *runs == "" {
		return fmt.Errorf("need -runs name[,name...]")
	}
	rs, err := loadAudits(*dir, strings.Split(*runs, ","), *file)
	if err != nil {
		return err
	}
	if len(rs) < 4 {
		return fmt.Errorf("only %d hands with simulation records (run bidaudit again with this version)", len(rs))
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].Seed < rs[j].Seed })
	var b strings.Builder
	fmt.Fprintf(&b, "bidfit: %d hands from %s\n\n", len(rs), *runs)

	// Calibration table: the simulation against the real mean, by kind of option.
	type acc struct {
		n                int
		sim, real, diffs []float64
	}
	classes := map[string]*acc{}
	add := func(key string, o auditOpt) {
		a := classes[key]
		if a == nil {
			a = &acc{}
			classes[key] = a
		}
		a.n++
		a.sim = append(a.sim, o.Sim)
		a.real = append(a.real, o.Real)
		a.diffs = append(a.diffs, o.Real-o.Sim)
	}
	for _, r := range rs {
		for _, o := range r.Opts {
			if o.Level == 0 {
				add(fmt.Sprintf("pass, %d aces", r.Aces), o)
				add("pass, all", o)
			} else {
				add(fmt.Sprintf("level %d", o.Level), o)
			}
		}
	}
	keys := make([]string, 0, len(classes))
	for k := range classes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Fprintf(&b, "calibration: simulated value against the real mean result, points\n%-16s %5s %9s %9s %16s\n", "option", "n", "simulated", "real", "real - simulated")
	for _, k := range keys {
		a := classes[k]
		ms, _ := meanSE(a.sim)
		mr, _ := meanSE(a.real)
		md, se := meanSE(a.diffs)
		fmt.Fprintf(&b, "%-16s %5d %+9.2f %+9.2f %+8.2f ± %.2f\n", k, a.n, ms, mr, md, se)
	}

	// Decision rules on the recorded hands.
	var zero [6]float64
	var even, odd []bidHandResult
	for i, r := range rs {
		if i%2 == 0 {
			even = append(even, r)
		} else {
			odd = append(odd, r)
		}
	}
	bestPossible := 0.0
	passAlways := 0.0
	botBid := 0.0
	for _, r := range rs {
		top := math.Inf(-1)
		for _, o := range r.Opts {
			top = math.Max(top, o.Real)
			if o.Level == 0 {
				passAlways += o.Real
			}
		}
		bestPossible += top
		botBid += r.Means["bot"]
	}
	n := float64(len(rs))
	fmt.Fprintf(&b, "\nmean real result per hand (points):\n  the bot as played in the audit:      %+.3f\n  rule with no bias (simulation only): %+.3f\n  always pass:                         %+.3f\n  best of the compared options:        %+.3f (optimistic, picked on the same noisy means)\n",
		botBid/n, meanPick(rs, zero)-0, passAlways/n, bestPossible/n)
	fitEven, fitOdd := fitBias(even), fitBias(odd)
	cv := (meanPick(odd, fitEven)*float64(len(odd)) + meanPick(even, fitOdd)*float64(len(even))) / n
	base := meanPick(rs, zero)
	fmt.Fprintf(&b, "\ncross-check (biases fitted on one half of the hands, judged on the other half): %+.3f, against %+.3f with no bias: %+.3f points per hand\n", cv, base, cv-base)
	if *apply != "" {
		var fixed [6]float64
		for _, part := range strings.Split(*apply, ",") {
			var level int
			var value float64
			if _, err := fmt.Sscanf(strings.TrimSpace(part), "bias%d=%f", &level, &value); err != nil || level < 6 || level > 10 {
				return fmt.Errorf("bad -apply item %q, want biasN=value with N from 6 to 10", part)
			}
			fixed[level-5] = value
		}
		per := make([]float64, len(rs))
		for i, r := range rs {
			per[i] = pickValue(r, fixed) - pickValue(r, zero)
		}
		m, se := meanSE(per)
		fmt.Fprintf(&b, "\nfixed biases %s judged on these hands: %+.3f ± %.3f points per hand against no bias (%+.3f against %+.3f)\n", *apply, m, se, meanPick(rs, fixed), meanPick(rs, zero))
	}
	full := fitBias(rs)
	fmt.Fprintf(&b, "biases fitted on all hands (add to the simulated value of a contract of the level):\n")
	for lvl := 6; lvl <= 10; lvl++ {
		fmt.Fprintf(&b, "  bias%-2d=%+.2f\n", lvl, full[lvl-5])
	}
	fmt.Fprintf(&b, "policy keys: bias6=%.2f,bias7=%.2f,bias8=%.2f,bias9=%.2f,bias10=%.2f\n", full[1], full[2], full[3], full[4], full[5])
	fmt.Print(b.String())
	return os.WriteFile(filepath.Join(*dir, "runs", strings.Split(*runs, ",")[0], "bidfit.txt"), []byte(b.String()), 0o644)
}
