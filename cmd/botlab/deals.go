package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"preferans/config"
	"preferans/internal/game"
	"preferans/internal/storage"
)

// botlab deals reads the deal recordings the host keeps under <data>/deals.
//
//	botlab deals list   -dir deals
//	botlab deals export -dir deals -out deals.jsonl
//	botlab deals label  -dir deals -out deals-labels.jsonl
//	botlab deals eval   -dir deals -deals 20
//
// list prints the stored deals. export writes one JSON line per recorded
// decision with the full position before it (game.DealSample). label turns
// finished deals into hand-evaluator rows: the initial ten cards of every
// active seat and the tricks it actually took in the played contract. eval
// compares the recorded choice with the bot's recommendation in the same
// position without playing the deal out; the defaults keep it cheap.
func runDeals(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: botlab deals fetch|list|export|label|eval [flags]")
	}
	switch args[0] {
	case "fetch":
		return runDealsFetch(args[1:])
	case "whist":
		return runDealsWhist(args[1:])
	case "list":
		return runDealsList(args[1:])
	case "export":
		return runDealsExport(args[1:])
	case "label":
		return runDealsLabel(args[1:])
	case "eval":
		return runDealsEval(args[1:])
	}
	return fmt.Errorf("unknown deals command %q", args[0])
}

func loadDealRecords(dir string, ids []string) ([]*game.DealRecord, error) {
	store := storage.Store{Dir: dir}
	if len(ids) == 0 {
		var err error
		ids, err = store.IDs()
		if err != nil {
			return nil, err
		}
	}
	records := make([]*game.DealRecord, 0, len(ids))
	for _, id := range ids {
		var rec game.DealRecord
		if err := store.Load(id, &rec); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		if rec.Version != game.DealVersion || rec.Start.State == nil {
			return nil, fmt.Errorf("%s: unsupported deal record", id)
		}
		records = append(records, &rec)
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].FinishedAt != records[j].FinishedAt {
			return records[i].FinishedAt < records[j].FinishedAt
		}
		if records[i].CreatedAt != records[j].CreatedAt {
			return records[i].CreatedAt < records[j].CreatedAt
		}
		return records[i].ID < records[j].ID
	})
	return records, nil
}

func dealRecordNames(rec *game.DealRecord) string {
	names := make([]string, 0, len(rec.Players))
	for _, p := range rec.Players {
		names = append(names, p.Name)
	}
	return strings.Join(names, " · ")
}

func dealOpenOutput(path string) (io.WriteCloser, error) {
	if path == "-" {
		return nopWriteCloser{os.Stdout}, nil
	}
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	return f, nil
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

func runDealsList(args []string) error {
	fs := flag.NewFlagSet("deals list", flag.ExitOnError)
	dir := fs.String("dir", "deals", "deal store directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	records, err := loadDealRecords(*dir, fs.Args())
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tROUND\tCOMPLETE\tEVENTS\tFINISHED\tPLAYERS")
	for _, rec := range records {
		finished := "-"
		if rec.FinishedAt > 0 {
			finished = time.UnixMilli(rec.FinishedAt).Local().Format("2006-01-02 15:04")
		}
		fmt.Fprintf(tw, "%s\t%d\t%t\t%d\t%s\t%s\n", rec.ID, rec.Round, rec.Complete, len(rec.Events), finished, dealRecordNames(rec))
	}
	return tw.Flush()
}

func runDealsExport(args []string) error {
	fs := flag.NewFlagSet("deals export", flag.ExitOnError)
	dir := fs.String("dir", "deals", "deal store directory")
	out := fs.String("out", "deals.jsonl", "output JSONL file (- for stdout)")
	complete := fs.Bool("complete", false, "skip deals that have not reached the round result")
	if err := fs.Parse(args); err != nil {
		return err
	}
	records, err := loadDealRecords(*dir, fs.Args())
	if err != nil {
		return err
	}
	file, err := dealOpenOutput(*out)
	if err != nil {
		return err
	}
	defer file.Close()
	w := bufio.NewWriterSize(file, 1<<20)
	exported, skipped := 0, 0
	for _, rec := range records {
		if *complete && !rec.Complete {
			skipped++
			continue
		}
		if err := rec.ExportJSONL(w); err != nil {
			return fmt.Errorf("%s: %w", rec.ID, err)
		}
		exported++
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "exported %d deals (%d skipped) to %s\n", exported, skipped, *out)
	return nil
}

type dealLabel struct {
	Deal  string        `json:"deal"`
	Round int           `json:"round"`
	Level int           `json:"level"`
	Trump int           `json:"trump"`
	Seats []int         `json:"seats"`
	Hands [][]game.Card `json:"hands"`
	Taken []int         `json:"taken"`
}

func runDealsLabel(args []string) error {
	fs := flag.NewFlagSet("deals label", flag.ExitOnError)
	dir := fs.String("dir", "deals", "deal store directory")
	out := fs.String("out", "deals-labels.jsonl", "output JSONL file (- for stdout)")
	maxDeals := fs.Int("deals", 0, "limit the number of deals processed (0 = all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	records, err := loadDealRecords(*dir, fs.Args())
	if err != nil {
		return err
	}
	file, err := dealOpenOutput(*out)
	if err != nil {
		return err
	}
	defer file.Close()
	w := bufio.NewWriterSize(file, 1<<20)
	encoded := json.NewEncoder(w)
	deals, hands, skipped := 0, 0, 0
	for _, rec := range records {
		if *maxDeals > 0 && deals >= *maxDeals {
			break
		}
		row, ok, err := dealLabelRow(rec)
		if err != nil {
			return fmt.Errorf("%s: %w", rec.ID, err)
		}
		if !ok {
			skipped++
			continue
		}
		if err := encoded.Encode(row); err != nil {
			return fmt.Errorf("%s: %w", rec.ID, err)
		}
		deals++
		hands += len(row.Hands)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "labelled %d deals (%d hands, %d skipped) to %s\n", deals, hands, skipped, *out)
	return nil
}

// dealLabelRow uses the tricks taken by each active seat during the recorded
// contract as the label of its initial hand under the contract's trump. Deals
// without a played contract (all-pass, misere, unfinished) have no usable
// label and are skipped.
func dealLabelRow(rec *game.DealRecord) (*dealLabel, bool, error) {
	if !rec.Complete {
		return nil, false, nil
	}
	final, err := game.Replay(rec)
	if err != nil {
		return nil, false, err
	}
	if final.AllPass || final.Contract == nil || final.Contract.Misere {
		return nil, false, nil
	}
	contract := final.Contract
	if contract.Suit < 0 || contract.Suit > 4 {
		return nil, false, nil
	}
	start := rec.Start.State
	row := &dealLabel{Deal: rec.ID, Round: rec.Round, Level: contract.Level, Trump: contract.Suit}
	for _, seat := range start.Active() {
		if seat >= len(start.Hands) || len(start.Hands[seat]) != 10 {
			continue
		}
		taken := 0
		if seat < len(final.Taken) {
			taken = final.Taken[seat]
		}
		row.Seats = append(row.Seats, seat)
		row.Hands = append(row.Hands, append([]game.Card(nil), start.Hands[seat]...))
		row.Taken = append(row.Taken, taken)
	}
	if len(row.Hands) == 0 {
		return nil, false, nil
	}
	return row, true, nil
}

type dealEvalRow struct {
	Deal     string `json:"deal"`
	Step     int    `json:"step"`
	Seat     int    `json:"seat"`
	Action   string `json:"action"`
	Source   string `json:"source,omitempty"`
	Model    string `json:"model,omitempty"`
	Recorded string `json:"recorded"`
	Bot      string `json:"bot"`
	Matches  bool   `json:"matches"`
	SearchMs int64  `json:"searchMs,omitempty"`
	Samples  int    `json:"samples,omitempty"`
	Nodes    int    `json:"nodes,omitempty"`
}

type dealEvalCount struct {
	Events  int
	Matches int
}

func (c dealEvalCount) rate() float64 {
	if c.Events == 0 {
		return 0
	}
	return 100 * float64(c.Matches) / float64(c.Events)
}

func dealCommandText(c game.Command) string {
	parts := []string{c.Action}
	if c.Contract != nil {
		parts = append(parts, c.Contract.String())
	}
	if c.Tricks != 0 {
		parts = append(parts, fmt.Sprintf("tricks=%d", c.Tricks))
	}
	if c.Aim != nil {
		parts = append(parts, fmt.Sprintf("aim=%d", *c.Aim))
	}
	if len(c.Cards) > 0 {
		cards := make([]string, len(c.Cards))
		for i, card := range c.Cards {
			cards[i] = fmt.Sprintf("%d", card)
		}
		parts = append(parts, "cards="+strings.Join(cards, ","))
	}
	return strings.Join(parts, " ")
}

func sameDealCards(a, b []game.Card) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[game.Card]int, len(a))
	for _, c := range a {
		seen[c]++
	}
	for _, c := range b {
		if seen[c] == 0 {
			return false
		}
		seen[c]--
	}
	return true
}

func dealCommandsMatch(a, b game.Command) bool {
	if a.Action != b.Action || a.Tricks != b.Tricks || !sameDealCards(a.Cards, b.Cards) {
		return false
	}
	if (a.Contract == nil) != (b.Contract == nil) {
		return false
	}
	if a.Contract != nil && *a.Contract != *b.Contract {
		return false
	}
	if (a.Aim == nil) != (b.Aim == nil) {
		return false
	}
	return a.Aim == nil || *a.Aim == *b.Aim
}

func dealEvalSeed(id string, step int) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))
	_, _ = h.Write([]byte{byte(step), byte(step >> 8), byte(step >> 16), byte(step >> 24)})
	return int64(h.Sum64())
}

// runDealsEval replays each recorded decision and asks the current bot what
// it would play there. It never plays the recorded deal out, so the cost is
// one search per decision, bounded by -ms and controlled by -samples/-sim-samples.
func runDealsEval(args []string) error {
	fs := flag.NewFlagSet("deals eval", flag.ExitOnError)
	dir := fs.String("dir", "deals", "deal store directory")
	out := fs.String("out", "", "optional JSONL file with every decision (- for stdout)")
	maxDeals := fs.Int("deals", 0, "limit the number of deals evaluated (0 = all)")
	samples := fs.Int("samples", 64, "card-play search samples per decision (0 keeps the engine default)")
	simSamples := fs.Int("sim-samples", 0, "simulation samples for bid/discard/whist (0 = rule bot)")
	ms := fs.Int("ms", 250, "time limit per decision in milliseconds (0 = no limit)")
	risk := fs.Float64("risk", 0.05, "bot bid risk, 0..1")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *ms < 0 || *samples < 0 || *simSamples < 0 || *maxDeals < 0 {
		return fmt.Errorf("-ms, -samples, -sim-samples and -deals must not be negative")
	}
	if *risk < 0 || *risk > 1 {
		return fmt.Errorf("-risk must be between 0 and 1")
	}
	records, err := loadDealRecords(*dir, fs.Args())
	if err != nil {
		return err
	}
	var outFile io.WriteCloser = nopWriteCloser{io.Discard}
	if *out != "" {
		outFile, err = dealOpenOutput(*out)
		if err != nil {
			return err
		}
		defer outFile.Close()
	}
	outWriter := bufio.NewWriterSize(outFile, 1<<20)
	encoded := json.NewEncoder(outWriter)

	var total dealEvalCount
	byAction := map[string]*dealEvalCount{}
	bySource := map[string]*dealEvalCount{}
	deals, evaluated, skipped := 0, 0, 0
	started := time.Now()
	for _, rec := range records {
		if *maxDeals > 0 && deals >= *maxDeals {
			break
		}
		deals++
		_, err := game.WalkReplay(rec, func(step int, state *game.State) error {
			if step >= len(rec.Events) {
				return nil
			}
			ev := rec.Events[step]
			seat := ev.Seat
			if seat < 0 || seat >= len(state.Players) {
				skipped++
				return nil
			}
			if ev.TalonShown != nil && ev.Action == "declare" && len(state.Players) == 4 {
				state.TalonShown = *ev.TalonShown
			}
			situation, choices := state.BotChoices(seat, nil)
			if len(choices) == 0 {
				skipped++
				return nil
			}
			ctx := context.Background()
			cancel := func() {}
			if *ms > 0 {
				ctx, cancel = context.WithTimeout(ctx, time.Duration(*ms)*time.Millisecond)
			}
			defer cancel()
			options := game.SearchOptions{
				Samples: *samples, ExactCards: config.Interface.LocalBotExactCards,
				Seed: dealEvalSeed(rec.ID, step), EarlyExit: true,
				Escape: *simSamples > 0, ClaimAll: *simSamples > 0,
				SimSamples: *simSamples, OwnWhist: *simSamples > 0,
				Enumerate: config.Interface.LocalBotEnumerateLimit,
				Belief:    config.Interface.LocalBotBelief, DiscardBeta: config.Interface.LocalBotDiscardBeta,
				DefendSim: config.Interface.LocalBotDefendSim, BidSigma: config.Interface.LocalBotBidSigma,
				BidRisk: *risk,
				UseEval: config.Interface.LocalBotEval10, EvalCalibrate: config.Interface.LocalBotEval10,
			}
			bot, stats := game.SearchBotCommand(ctx, situation, options)
			if bot.Action == "" {
				skipped++
				return nil
			}
			recorded := ev.Command()
			matches := dealCommandsMatch(bot, recorded)
			row := dealEvalRow{
				Deal: rec.ID, Step: step, Seat: seat, Action: ev.Action,
				Source: ev.Source, Model: ev.Model,
				Recorded: dealCommandText(recorded), Bot: dealCommandText(bot),
				Matches: matches, SearchMs: stats.Elapsed.Milliseconds(),
				Samples: stats.Samples, Nodes: stats.Nodes,
			}
			if err := encoded.Encode(row); err != nil {
				return err
			}
			evaluated++
			total.Events++
			if matches {
				total.Matches++
			}
			action := byAction[ev.Action]
			if action == nil {
				action = &dealEvalCount{}
				byAction[ev.Action] = action
			}
			action.Events++
			if matches {
				action.Matches++
			}
			source := ev.Source
			if source == "" {
				source = game.SourceHuman
			}
			bySourceCount := bySource[source]
			if bySourceCount == nil {
				bySourceCount = &dealEvalCount{}
				bySource[source] = bySourceCount
			}
			bySourceCount.Events++
			if matches {
				bySourceCount.Matches++
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("%s: %w", rec.ID, err)
		}
	}
	if err := outWriter.Flush(); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "deals\t%d\nevents\t%d\nmatched\t%d\nrate\t%.1f%%\nskipped\t%d\nseconds\t%.1f\n", deals, evaluated, total.Matches, total.rate(), skipped, time.Since(started).Seconds())
	if *out != "" {
		fmt.Fprintf(tw, "out\t%s\n", *out)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	printDealEvalGroup("BY ACTION", byAction)
	printDealEvalGroup("BY SOURCE", bySource)
	return nil
}

func printDealEvalGroup(title string, groups map[string]*dealEvalCount) {
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fmt.Println(title)
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	for _, key := range keys {
		group := groups[key]
		fmt.Fprintf(tw, "  %s\tevents %d\tmatched %d\t%.1f%%\n", key, group.Events, group.Matches, group.rate())
	}
	_ = tw.Flush()
}
