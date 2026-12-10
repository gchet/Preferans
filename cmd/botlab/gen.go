package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"preferans/internal/game"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// botlab gen writes the dataset a hand evaluator is trained on: random deals solved exactly.
//
// Each line is one deal: the hands as dealt (by seat, empty for the dealer of a four-player
// deal), the talon, and the double-dummy tricks of every active seat as declarer under every
// trump (index 4 is no-trump). The tricks are the label: an evaluator learns "these ten cards
// are worth this many tricks in this trump", which is what the bot now takes from handTricks.
//
// The solver sees all three hands, so the label is the double-dummy result, not what a player
// who does not know the others' cards would score. It is the cheapest exact label there is and
// it is consistent across the dataset; the evaluator learns its expectation over the hidden
// hands, which is what bidding needs.

type genDeal struct {
	Seed   int64    `json:"seed"`
	Seats  []int    `json:"seats"`
	Hands  [][]int  `json:"hands"`
	Talon  []int    `json:"talon"`
	Tricks [][3]int `json:"tricks"`
}

func runGen(args []string) error {
	fs := flag.NewFlagSet("gen", flag.ExitOnError)
	players := fs.Int("players", 3, "number of players (3 or 4)")
	deals := fs.Int("deals", 1000, "deals to solve")
	first := fs.Int64("first", 1, "first seed")
	workers := fs.Int("workers", max(1, runtime.NumCPU()-2), "deals solved in parallel")
	out := fs.String("out", "gen.jsonl", "output file, one deal per line")
	resume := fs.Bool("resume", true, "keep deals already in the file and solve only the missing seeds")
	quiet := fs.Bool("quiet", false, "no progress on stderr")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *players != 3 && *players != 4 {
		return fmt.Errorf("-players must be 3 or 4")
	}
	if *deals < 1 || *workers < 1 {
		return fmt.Errorf("-deals and -workers must be at least 1")
	}
	// Each deal is written as soon as it is solved: a sleep, a kill or a restart then costs at
	// most the deals in flight, and the next run skips the seeds already in the file.
	file, solved, err := openGenFile(*out, *resume)
	if err != nil {
		return err
	}
	defer file.Close()
	w := bufio.NewWriterSize(file, 1<<20)
	var writeMu sync.Mutex
	encode := func(deal *genDeal) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if err := json.NewEncoder(w).Encode(deal); err != nil {
			return err
		}
		return w.Flush()
	}

	started := time.Now()
	var done, skipped atomic.Int64
	stop := make(chan struct{})
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)
	go func() {
		<-signals
		close(stop)
	}()

	var wg sync.WaitGroup
	seeds := make(chan int64, *workers)
	var failure atomic.Value
	for i := 0; i < *workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for seed := range seeds {
				select {
				case <-stop:
					return
				default:
				}
				deal, ok := solveGenDeal(*players, seed)
				if !ok {
					fmt.Fprintf(os.Stderr, "botlab: deal %d could not be solved, skipped\n", seed)
				} else if err := encode(deal); err != nil {
					failure.Store(err)
					return
				}
				if n := done.Add(1); !*quiet && (n%200 == 0 || n == int64(*deals)) {
					elapsed := time.Since(started).Seconds()
					fmt.Fprintf(os.Stderr, "  %d/%d deals, %.0fs elapsed (%.2f deals/s)\n", n, *deals, elapsed, float64(n)/elapsed)
				}
			}
		}()
	}
feed:
	for index := 0; index < *deals; index++ {
		seed := *first + int64(index)
		if solved[seed] {
			skipped.Add(1)
			continue
		}
		select {
		case <-stop:
			break feed
		case seeds <- seed:
		}
	}
	close(seeds)
	wg.Wait()
	if value := failure.Load(); value != nil {
		return value.(error)
	}
	elapsed := time.Since(started).Seconds()
	fmt.Printf("wrote %d deals to %s in %.0fs (%.2f deals/s), skipped %d already solved\n",
		done.Load(), *out, elapsed, float64(done.Load())/max(elapsed, 1e-9), skipped.Load())
	return nil
}

// openGenFile prepares the dataset file and returns the seeds it already holds. A process killed
// mid-write can leave a partial last line; it is truncated so that the file always parses.
func openGenFile(path string, resume bool) (*os.File, map[int64]bool, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, nil, err
	}
	if !resume {
		return file, map[int64]bool{}, file.Truncate(0)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	if cut := bytes.LastIndexByte(data, '\n'); cut >= 0 {
		data = data[:cut+1]
	} else {
		data = nil
	}
	if err := file.Truncate(int64(len(data))); err != nil {
		file.Close()
		return nil, nil, err
	}
	if _, err := file.Seek(int64(len(data)), io.SeekStart); err != nil {
		file.Close()
		return nil, nil, err
	}
	solved := map[int64]bool{}
	for _, line := range bytes.Split(data, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var deal genDeal
		if err := json.Unmarshal(line, &deal); err != nil {
			continue
		}
		solved[deal.Seed] = true
	}
	return file, solved, nil
}
// solveGenDeal solves one deal under every trump and every active declarer.
func solveGenDeal(players int, seed int64) (*genDeal, bool) {
	deck := game.LabDeckForSeed(seed)
	hands, talon, active, ok := game.LabDeal(players, deck)
	if !ok || len(active) != 3 {
		return nil, false
	}
	deal := &genDeal{Seed: seed, Seats: active, Tricks: make([][3]int, 5)}
	deal.Hands = make([][]int, players)
	for seat, cards := range hands {
		if len(cards) == 0 {
			continue
		}
		line := make([]int, len(cards))
		for i, card := range cards {
			line[i] = int(card)
		}
		deal.Hands[seat] = line
	}
	deal.Talon = []int{int(talon[0]), int(talon[1])}
	for trump := 0; trump < 5; trump++ {
		for at, seat := range active {
			tricks, ok := game.LabExactTricks(players, deck, game.Contract{Level: 6, Suit: trump}, seat)
			if !ok {
				return nil, false
			}
			deal.Tricks[trump][at] = tricks[seat]
		}
	}
	return deal, true
}