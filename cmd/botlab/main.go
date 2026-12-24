// botlab is the offline laboratory for the Preferans bots: it plays whole deals
// headlessly, compares bot configurations and keeps every run's parameters and
// results under .lab/.
//
//	botlab eval   -players 3 -deals 500 -x "whist=first,samples=300" -y "whist=first" -name card-play-300
//	botlab report
package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"preferans/config"
	"preferans/internal/game"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"text/tabwriter"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "compare":
		err = runCompare(os.Args[2:])
	case "eval":
		err = runEval(os.Args[2:])
	case "session":
		err = runSession(os.Args[2:])
	case "arena":
		err = runArena(os.Args[2:])
	case "bidaudit":
		err = runBidAudit(os.Args[2:])
	case "discardaudit":
		err = runDiscardAudit(os.Args[2:])
	case "bidfit":
		err = runBidFit(os.Args[2:])
	case "gen":
		err = runGen(os.Args[2:])
	case "hint":
		err = runHint(os.Args[2:])
	case "table":
		err = runTable(os.Args[2:])
	case "audit":
		err = runAudit(os.Args[2:])
	case "report":
		err = runReport(os.Args[2:])
	case "deals":
		err = runDeals(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "botlab:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `usage: botlab <command> [flags]

commands:
  eval     play paired deals, X at seat 0 against two Y bots and the other way round
  session  play deals one after another on one table, carrying pool, mountain and pass streak
  arena    play several policies at different seats of one pool, rotating the seats
  bidaudit compare the bot's first bid with the real value of the alternatives, by playing whole deals
  discardaudit  compare the bot's discard with its best alternatives by real results (play the deal out for each)
  bidfit   calibrate the bid offline from bidaudit runs (needs the records bidaudit now keeps)
  gen      solve random deals exactly and write the dataset of a hand evaluator
  audit    find ace-and-one-small-card decisions and compare the bot with a much larger search
  table    print reference tables of deal results (all-pass deals and the ways out of them)
  deals    list, export, label or evaluate stored deal recordings
  report   print the table of all recorded runs

eval flags: -players -deals -first -workers -x -y -name -dir
policy spec: comma-separated key=value, keys: samples, exact, ms, whist=base|first|always
`)
}

type stat struct {
	Kind string  `json:"kind"`
	N    int     `json:"n"`
	Mean float64 `json:"mean"`
	SE   float64 `json:"se"`
}

type runParams struct {
	Command     string    `json:"command"`
	Name        string    `json:"name"`
	Players     int       `json:"players"`
	Deals       int       `json:"deals"`
	First       int       `json:"first"`
	Workers     int       `json:"workers"`
	X           string    `json:"x"`
	Y           string    `json:"y"`
	Commit      string    `json:"commit"`
	GoVersion   string    `json:"goVersion"`
	Started     time.Time `json:"started"`
	Seconds     float64   `json:"seconds"`
	Finished    int       `json:"finishedDeals"`
	Interrupted bool      `json:"interrupted"`
	Unit        string    `json:"unit"`
}

func gitCommit() string {
	out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return ""
	}
	commit := strings.TrimSpace(string(out))
	if exec.Command("git", "diff", "--quiet").Run() != nil {
		commit += "+dirty"
	}
	return commit
}

func runEval(args []string) error {
	fs := flag.NewFlagSet("eval", flag.ExitOnError)
	players := fs.Int("players", 3, "number of players (3 or 4)")
	deals := fs.Int("deals", 200, "number of deals; each is played twice")
	first := fs.Int("first", 0, "deals use seeds first+1 .. first+deals")
	workers := fs.Int("workers", max(1, runtime.NumCPU()/2), "parallel games; keep it below the core count, the search is time-limited")
	xSpec := fs.String("x", "base", "policy X")
	ySpec := fs.String("y", "base", "policy Y")
	name := fs.String("name", "", "run name (default: eval-<time>)")
	dir := fs.String("dir", ".lab", "lab directory")
	resume := fs.Bool("resume", false, "continue the run -name from its games.jsonl (same players, deals, first, X and Y)")
	stopFile := fs.String("stopfile", "", "pause the run, keeping the finished games, once this file exists; -resume continues it")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *workers < 1 {
		return fmt.Errorf("-workers must be at least 1")
	}
	if *deals < 1 {
		return fmt.Errorf("-deals must be at least 1")
	}
	if *players != 3 && *players != 4 {
		return fmt.Errorf("-players must be 3 or 4")
	}
	config.Interface.LocalBotExactCardsLimit = 40
	x, err := game.ParseLabPolicy(*xSpec)
	if err != nil {
		return err
	}
	y, err := game.ParseLabPolicy(*ySpec)
	if err != nil {
		return err
	}
	started := time.Now()
	runName := *name
	if runName == "" {
		runName = "eval-" + started.Format("20060102-150405")
	}
	runDir := filepath.Join(*dir, "runs", runName)
	var prior runParams
	results := map[job]gameRow{}
	if *resume {
		data, err := os.ReadFile(filepath.Join(runDir, "params.json"))
		if err == nil {
			err = json.Unmarshal(data, &prior)
		}
		if err != nil {
			return fmt.Errorf("cannot resume run %q: %v", runName, err)
		}
		if prior.Command != "eval" || prior.Players != *players || prior.Deals != *deals || prior.First != *first || prior.X != *xSpec || prior.Y != *ySpec {
			return fmt.Errorf("cannot resume run %q: players, deals, first, X and Y must be the same as in the run", runName)
		}
		started = prior.Started
		if err := loadGames(filepath.Join(runDir, "games.jsonl"), results); err != nil {
			return err
		}
	} else {
		if _, err := os.Stat(runDir); err == nil {
			return fmt.Errorf("run %q already exists in %s; choose another -name", runName, runDir)
		}
		if err := os.MkdirAll(runDir, 0o755); err != nil {
			return err
		}
	}
	segment := time.Now()
	elapsed := func() time.Duration { return time.Duration(prior.Seconds*float64(time.Second)) + time.Since(segment) }
	os.Remove(filepath.Join(runDir, "paused"))
	logFile, err := os.OpenFile(filepath.Join(runDir, "log.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer logFile.Close()
	gamesFile, err := os.OpenFile(filepath.Join(runDir, "games.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer gamesFile.Close()
	gamesEnc := json.NewEncoder(gamesFile)
	logf := func(format string, a ...any) {
		line := fmt.Sprintf(format, a...)
		fmt.Println(line)
		fmt.Fprintln(logFile, line)
	}
	params := runParams{Command: "eval", Name: runName, Players: *players, Deals: *deals, First: *first, Workers: *workers,
		X: *xSpec, Y: *ySpec, Commit: gitCommit(), GoVersion: runtime.Version(), Started: started, Unit: "points = numerator/(10*players)"}
	if *resume {
		params.Commit = prior.Commit
		logf("resuming run %s: %d of %d games are done, %s of work so far", runName, len(results), *deals*2, elapsed().Round(time.Second))
	}
	writeJSON(filepath.Join(runDir, "params.json"), params)
	logf("run %s: X=%q Y=%q players=%d deals=%d workers=%d commit=%s", runName, *xSpec, *ySpec, *players, *deals, *workers, params.Commit)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	jobs := make(chan job)
	var mu sync.Mutex
	var wg sync.WaitGroup
	var done atomic.Int64
	done.Store(int64(len(results)))
	total := int64(*deals) * 2
	step := max(1, total/20)
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				policies := make([]game.LabPolicy, *players)
				others, seat0 := y, x
				if j.swap {
					others, seat0 = x, y
				}
				for i := range policies {
					policies[i] = others
				}
				policies[0] = seat0
				result := game.PlayLabDeal(*players, j.seed, policies)
				row := gameRow{Seed: j.seed, Swap: j.swap, Kind: result.Kind}
				if result.Err != nil {
					row.Err = result.Err.Error()
				} else {
					row.Points = result.Points(0)
				}
				mu.Lock()
				results[j] = row
				gamesEnc.Encode(gameRecord{Seed: row.Seed, Swap: row.Swap, Kind: row.Kind, Points: row.Points, Err: row.Err})
				mu.Unlock()
				if n := done.Add(1); n%step == 0 || n == total {
					logf("  %d/%d games, %s elapsed", n, total, elapsed().Round(time.Second))
				}
			}
		}()
	}
paused := false
feed:
	for d := 0; d < *deals; d++ {
		seed := int64(*first + d + 1)
		for _, swap := range []bool{false, true} {
			if _, ok := results[job{seed, swap}]; ok {
				continue
			}
			if *stopFile != "" {
				if _, err := os.Stat(*stopFile); err == nil {
					paused = true
					break feed
				}
			}
			select {
			case jobs <- job{seed, swap}:
			case <-ctx.Done():
				break feed
			}
		}
	}
	close(jobs)
	wg.Wait()
	if paused {
		params.Seconds = elapsed().Seconds()
		params.Finished = len(results) / 2
		writeJSON(filepath.Join(runDir, "params.json"), params)
		os.WriteFile(filepath.Join(runDir, "paused"), []byte(time.Now().Format(time.RFC3339)), 0o644)
		logf("paused: %d of %d games are kept in games.jsonl; continue with -resume", len(results), *deals*2)
		return nil
	}
	params.Interrupted = ctx.Err() != nil

	diffs := map[string][]float64{}
	type dealRow struct {
		Seed int64   `json:"seed"`
		Kind string  `json:"kind"`
		Diff float64 `json:"diff"`
	}
	var perDeal []dealRow
	var failures []string
	for d := 0; d < *deals; d++ {
		seed := int64(*first + d + 1)
		a, aok := results[job{seed, false}]
		b, bok := results[job{seed, true}]
		if !aok || !bok {
			continue
		}
		if a.Err != "" || b.Err != "" {
			failures = append(failures, fmt.Sprintf("seed %d: %v %v", seed, a.Err, b.Err))
			continue
		}
		diff := a.Points - b.Points
		diffs["all"] = append(diffs["all"], diff)
		diffs[a.Kind] = append(diffs[a.Kind], diff)
		perDeal = append(perDeal, dealRow{Seed: seed, Kind: "all", Diff: diff})
		params.Finished++
	}
	var stats []stat
	for kind, values := range diffs {
		stats = append(stats, summarize(kind, values))
	}
	sort.Slice(stats, func(i, j int) bool {
		if (stats[i].Kind == "all") != (stats[j].Kind == "all") {
			return stats[i].Kind == "all"
		}
		return stats[i].Kind < stats[j].Kind
	})
	logf("X=%s  Y=%s  players=%d", *xSpec, *ySpec, *players)
	for _, s := range stats {
		logf("%-9s n=%5d  mean(X-Y)=%+.3f  se=%.3f", s.Kind, s.N, s.Mean, s.SE)
	}
	for i, f := range failures {
		if i == 3 {
			logf("... and %d more failed deals", len(failures)-3)
			break
		}
		logf("FAILED %s", f)
	}
	params.Seconds = elapsed().Seconds()
	writeJSON(filepath.Join(runDir, "params.json"), params)
	writeJSON(filepath.Join(runDir, "metrics.json"), stats)
	// Per-deal results let two runs over the same seeds be compared deal by deal, which is
	// much tighter than comparing their means: the deal-to-deal spread cancels out.
	if file, err := os.Create(filepath.Join(runDir, "deals.jsonl")); err == nil {
		enc := json.NewEncoder(file)
		for _, row := range perDeal {
			if err := enc.Encode(row); err != nil {
				break
			}
		}
		file.Close()
	} else {
		logf("no per-deal file: %v", err)
	}
	if err := appendIndex(*dir, params, stats); err != nil {
		return err
	}
	if params.Interrupted {
		logf("interrupted: results cover %d finished deal pairs", params.Finished)
	}
	if len(failures) > 0 {
		return fmt.Errorf("%d deals failed", len(failures))
	}
	return nil
}

type job struct {
	seed int64
	swap bool
}

// gameRow is what the eval keeps of a finished game: the points of seat 0 and the deal kind.
type gameRow struct {
	Seed   int64
	Swap   bool
	Kind   string
	Points float64
	Err    string
}

// gameRecord is a gameRow as one line of games.jsonl, written as each game finishes so that a
// paused or killed run can be continued with -resume.
type gameRecord struct {
	Seed   int64   `json:"seed"`
	Swap   bool    `json:"swap"`
	Kind   string  `json:"kind"`
	Points float64 `json:"points"`
	Err    string  `json:"err,omitempty"`
}

// loadGames reads games.jsonl into results; a half-written last line is ignored.
func loadGames(path string, results map[job]gameRow) error {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		var r gameRecord
		if json.Unmarshal(scanner.Bytes(), &r) != nil {
			continue
		}
		results[job{r.Seed, r.Swap}] = gameRow{Seed: r.Seed, Swap: r.Swap, Kind: r.Kind, Points: r.Points, Err: r.Err}
	}
	return scanner.Err()
}

func summarize(kind string, values []float64) stat {
	s := stat{Kind: kind, N: len(values)}
	for _, v := range values {
		s.Mean += v
	}
	s.Mean /= float64(len(values))
	if len(values) > 1 {
		variance := 0.0
		for _, v := range values {
			variance += (v - s.Mean) * (v - s.Mean)
		}
		s.SE = math.Sqrt(variance / float64(len(values)-1) / float64(len(values)))
	}
	return s
}

func writeJSON(path string, v any) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err == nil {
		err = os.WriteFile(path, data, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "botlab: cannot write", path+":", err)
	}
}

var indexHeader = []string{"time", "name", "command", "players", "deals", "x", "y", "all_mean", "all_se", "commit"}

func appendIndex(dir string, p runParams, stats []stat) error {
	path := filepath.Join(dir, "index.csv")
	_, statErr := os.Stat(path)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	if statErr != nil {
		w.Write(indexHeader)
	}
	var all stat
	for _, s := range stats {
		if s.Kind == "all" {
			all = s
		}
	}
	w.Write([]string{p.Started.Format("2006-01-02 15:04:05"), p.Name, p.Command, fmt.Sprint(p.Players), fmt.Sprint(p.Finished),
		p.X, p.Y, fmt.Sprintf("%+.3f", all.Mean), fmt.Sprintf("%.3f", all.SE), p.Commit})
	w.Flush()
	return w.Error()
}

func runReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	dir := fs.String("dir", ".lab", "lab directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(*dir, "index.csv"))
	if err != nil {
		return fmt.Errorf("no runs recorded yet (%v)", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		fmt.Fprintln(tw, strings.Join(row, "\t"))
	}
	return tw.Flush()
}
