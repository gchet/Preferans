package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"preferans/internal/game"
	"runtime"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
)

// botlab arena ranks several policies in one pool: every seat runs a different variant,
// and the variants are rotated over the seats so that each plays every seat on the same
// deals. The pool, the mountain and the pass streak carry over as at a real table, so the
// ranking includes what a policy does to the table, not only the value of its own hand.

func runArena(args []string) error {
	fs := flag.NewFlagSet("arena", flag.ExitOnError)
	players := fs.Int("players", 4, "number of players; one variant per seat")
	deals := fs.Int("deals", 60, "deals in one rotation")
	target := fs.Int("target", 20, "pool target per player; a rotation stops when the pool is full")
	blocks := fs.Int("blocks", 2, "seed blocks; each block plays every rotation on the same deals")
	first := fs.Int("first", 0, "seeds start at first+1 for the first block")
	workers := fs.Int("workers", max(1, runtime.NumCPU()/4), "parallel rotations")
	variantsSpec := fs.String("variants", "", "semicolon-separated policy specs, one per seat")
	labelsSpec := fs.String("labels", "", "semicolon-separated short names for the report; empty uses the full specs")
	ms := fs.Int("ms", 0, "card-play search limit in ms; 0 keeps the application's value")
	name := fs.String("name", "", "run name (default: arena-<time>)")
	dir := fs.String("dir", ".lab", "lab directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *players != 3 && *players != 4 {
		return fmt.Errorf("-players must be 3 or 4")
	}
	if *deals < 1 || *blocks < 1 || *workers < 1 {
		return fmt.Errorf("deals, blocks and workers must be at least 1")
	}
	parts := strings.Split(*variantsSpec, ";")
	if len(parts) != *players {
		return fmt.Errorf("-variants needs exactly %d semicolon-separated specs, got %d", *players, len(parts))
	}
	labels := make([]string, *players)
	variants := make([]game.LabPolicy, *players)
	for i, raw := range parts {
		raw = strings.TrimSpace(raw)
		policy, err := game.ParseLabPolicy(raw)
		if err != nil {
			return fmt.Errorf("variant %d: %w", i, err)
		}
		if *ms > 0 {
			policy.Search.Msec = *ms
		}
		variants[i], labels[i] = policy, raw
	}
	if *labelsSpec != "" {
		names := strings.Split(*labelsSpec, ";")
		if len(names) != *players {
			return fmt.Errorf("-labels needs exactly %d semicolon-separated names, got %d", *players, len(names))
		}
		for i := range names {
			labels[i] = strings.TrimSpace(names[i])
		}
	}
	started := time.Now()
	runName := *name
	if runName == "" {
		runName = "arena-" + started.Format("20060102-150405")
	}
	runDir := filepath.Join(*dir, "runs", runName)
	if _, err := os.Stat(runDir); err == nil {
		return fmt.Errorf("run %q already exists in %s; choose another -name", runName, runDir)
	}
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return err
	}
	logFile, err := os.Create(filepath.Join(runDir, "log.txt"))
	if err != nil {
		return err
	}
	defer logFile.Close()
	logf := func(format string, a ...any) {
		line := fmt.Sprintf(format, a...)
		fmt.Println(line)
		fmt.Fprintln(logFile, line)
	}
	params := runParams{Command: "arena", Name: runName, Players: *players, Deals: *deals, First: *first, Workers: *workers,
		X: strings.Join(labels, " | "), Commit: gitCommit(), GoVersion: runtime.Version(), Started: started,
		Unit: "points = numerator/(10*players)"}
	writeJSON(filepath.Join(runDir, "params.json"), params)
	logf("run %s: %d blocks x %d rotations, deals %d, target %d, workers %d, commit %s",
		runName, *blocks, *players, *deals, *target, *workers, params.Commit)
	for i, label := range labels {
		logf("  seat variant %d: %s", i, label)
	}

	type rotationJob struct{ block, rotation int }
	total := *blocks * *players
	results := make([][]sessionDeal, total)
	recorders := make([]*sessionRecorder, total)
	for i := range recorders {
		recorders[i] = newSessionRecorder()
	}
	jobs := make(chan rotationJob)
	var wg sync.WaitGroup
	for w := 0; w < min(*workers, total); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				index := j.block**players + j.rotation
				seatPolicies := make([]game.LabPolicy, *players)
				for seat := range seatPolicies {
					seatPolicies[seat] = variants[(seat+j.rotation)%*players]
				}
				// Every rotation of a block starts from the same deals; only the seats differ.
				seedBase := int64(*first + j.block**deals)
				start := time.Now()
				rows, err := playSession(*players, *deals, *target, seedBase, seatPolicies, recorders[index], index)
				if err != nil {
					logf("block %d rotation %d failed: %v", j.block, j.rotation, err)
				}
				for i := range rows {
					rows[i].Block, rows[i].Rotation = j.block, j.rotation
				}
				results[index] = rows
				logf("block %d rotation %d: %d deals, %s", j.block, j.rotation, len(rows), time.Since(start).Round(time.Second))
			}
		}()
	}
	for b := 0; b < *blocks; b++ {
		for r := 0; r < *players; r++ {
			jobs <- rotationJob{block: b, rotation: r}
		}
	}
	close(jobs)
	wg.Wait()

	var rows []sessionDeal
	var bids []sessionBid
	for i := range results {
		rows = append(rows, results[i]...)
		bids = append(bids, recorders[i].bids...)
	}
	writeJSONLines(filepath.Join(runDir, "deals.jsonl"), rows)
	writeJSONLines(filepath.Join(runDir, "bids.jsonl"), bids)
	report := arenaReport(rows, labels, *players)
	logf("%s", strings.Join(report, "\n"))
	logf("%s", strings.Join(sessionReport(rows, nil, nil, *players), "\n"))
	return nil
}

// arenaReport ranks the variants. Every rotation puts each variant at one seat, so a
// variant's games cover all seats equally and seat bias cancels. Scores are paired by seed:
// the same deal played by all variants with different seat orders.
func arenaReport(rows []sessionDeal, labels []string, players int) []string {
	n := len(labels)
	type acc struct {
		games, passes, declared, made, failed int
		sum                                   float64
	}
	per := make([]acc, n)
	bySeed := map[int64][]map[int]float64{}
	for _, row := range rows {
		seed := bySeed[row.Seed]
		if seed == nil {
			seed = make([]map[int]float64, n)
			for i := range seed {
				seed[i] = map[int]float64{}
			}
			bySeed[row.Seed] = seed
		}
		for seat, points := range row.Points {
			v := (seat + row.Rotation) % n
			a := &per[v]
			a.games++
			a.sum += points
			if row.Kind == "pass" {
				a.passes++
			}
			if row.Declarer == seat {
				a.declared++
				if row.Taken[seat] >= row.Level {
					a.made++
				} else {
					a.failed++
				}
			}
			if _, ok := seed[row.Rotation][v]; !ok {
				seed[row.Rotation][v] = points
			}
		}
	}

	// One observation per seed: the variant's mean over the rotations that reached it.
	seeds := make([]int64, 0, len(bySeed))
	for seed := range bySeed {
		seeds = append(seeds, seed)
	}
	sort.Slice(seeds, func(i, j int) bool { return seeds[i] < seeds[j] })
	perSeed := make([][]float64, n)
	for _, seed := range seeds {
		for v := 0; v < n; v++ {
			sum, count := 0.0, 0
			for _, seat := range bySeed[seed] {
				if points, ok := seat[v]; ok {
					sum += points
					count++
				}
			}
			if count > 0 {
				perSeed[v] = append(perSeed[v], sum/float64(count))
			}
		}
	}
	mean := func(x []float64) float64 {
		if len(x) == 0 {
			return 0
		}
		s := 0.0
		for _, y := range x {
			s += y
		}
		return s / float64(len(x))
	}
	se := func(x []float64) float64 {
		if len(x) < 2 {
			return math.NaN()
		}
		m := mean(x)
		s := 0.0
		for _, y := range x {
			s += (y - m) * (y - m)
		}
		return math.Sqrt(s / float64(len(x)-1) / float64(len(x)))
	}

	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "variant\tgames\tmean\tse\ttotal\tdeclared\tmade\tfailed\tpass at seat\n")
	for v := 0; v < n; v++ {
		a := per[v]
		fmt.Fprintf(tw, "%s\t%d\t%+.3f\t%.3f\t%+.1f\t%d\t%d\t%d\t%d\n",
			labels[v], a.games, mean(perSeed[v]), se(perSeed[v]), a.sum, a.declared, a.made, a.failed, a.passes)
	}
	tw.Flush()
	lines := []string{fmt.Sprintf("arena: %d variants, %d seeds, %d games, seats rotated", n, len(seeds), len(rows)*n)}
	lines = append(lines, strings.Split(strings.TrimRight(b.String(), "\n"), "\n")...)

	// Paired differences against the first variant on the same seeds.
	for v := 1; v < n; v++ {
		var diffs []float64
		for i := range perSeed[0] {
			if i < len(perSeed[v]) {
				diffs = append(diffs, perSeed[v][i]-perSeed[0][i])
			}
		}
		if len(diffs) > 1 {
			lines = append(lines, fmt.Sprintf("%s - %s: %+.3f +- %.3f (paired over %d seeds)",
				labels[v], labels[0], mean(diffs), se(diffs), len(diffs)))
		}
	}
	return lines
}
