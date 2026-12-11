package main

import (
	"encoding/json"
	"flag"
	"fmt"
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

// session deals are played one after another on one table: the pool, the mountain and the
// pass streak carry over, as they do in a real party. This is the only lab mode where the
// bidding sees the consequences of a pass (a raspasy series), so it is what the passivity
// seen at a real table must be measured in.

type sessionBid struct {
	Deal       int     `json:"deal"`
	Seat       int     `json:"seat"`
	Dealer     int     `json:"dealer"`
	After      int     `json:"after"` // calls already made in this auction
	HaveBid    bool    `json:"haveBid"`
	PassStreak int     `json:"passStreak"`
	Action     string  `json:"action"` // bid, pass or fallback (the heuristic bidder)
	Level      int     `json:"level,omitempty"`
	Suit       int     `json:"suit,omitempty"`
	Strength   float64 `json:"strength"` // handTricks of the ten-card hand
	BestSuit   int     `json:"bestSuit"`
}

type sessionDeal struct {
	Session     int                `json:"session"`
	Deal        int                `json:"deal"`
	Block       int                `json:"block"`
	Rotation    int                `json:"rotation"`
	Seed        int64              `json:"seed"`
	Dealer      int                `json:"dealer"`
	Kind        string             `json:"kind"`
	Declarer    int                `json:"declarer"`
	Level       int                `json:"level"`
	Suit        int                `json:"suit"`
	PassPrice   int                `json:"passPrice"`
	PassStreak  int                `json:"passStreak"` // at the start of the deal
	Pool        []int              `json:"pool"`
	Mountain    []int              `json:"mountain"`
	Points      []float64          `json:"points"`          // the deal itself
	Total       []float64          `json:"total,omitempty"` // running balance after it
	Calls       []game.AuctionCall `json:"calls"`
	Taken       []int              `json:"taken"`
	Hand        []game.Card        `json:"hand,omitempty"`
	TrumpLen    int                `json:"trumpLen,omitempty"`
	Longest     int                `json:"longest,omitempty"`
	Whisters    int                `json:"whisters,omitempty"`    // defenders who whisted
	Escapes     int                `json:"escapes,omitempty"`     // "without three" exits taken
	Claims      int                `json:"claims,omitempty"`      // claims proposed
	ClaimTricks int                `json:"claimTricks,omitempty"` // tricks left at the claim
	Err         string             `json:"error,omitempty"`
}

type sessionRecorder struct {
	mu           sync.Mutex
	deal         int
	bids         []sessionBid
	dealerChoice map[string]int
}

func newSessionRecorder() *sessionRecorder {
	return &sessionRecorder{dealerChoice: map[string]int{}}
}

// policy wraps the hooks of one session, recording the auction and the dealer's choice.
func (r *sessionRecorder) policy(p game.LabPolicy) game.LabPolicy {
	innerBid := p.Bid
	p.Bid = func(c game.LabContext) (game.Command, bool) {
		cmd, ok := game.Command{}, false
		if innerBid != nil {
			cmd, ok = innerBid(c)
		}
		if c.View.Stage != "auction" || len(c.View.Hand) != 10 {
			return cmd, ok
		}
		strength, suit := game.LabHandStrength(c.View.Hand)
		action := cmd.Action
		if !ok {
			action = "fallback"
		}
		ev := sessionBid{Deal: r.deal, Seat: c.Seat, Dealer: c.State.Dealer, After: len(c.State.Auction),
			HaveBid: c.View.Bid != nil, PassStreak: c.View.PassStreak, Action: action, Strength: strength, BestSuit: suit}
		if cmd.Contract != nil {
			ev.Level, ev.Suit = cmd.Contract.Level, cmd.Contract.Suit
		}
		r.mu.Lock()
		r.bids = append(r.bids, ev)
		r.mu.Unlock()
		return cmd, ok
	}
	innerWhist := p.Whist
	p.Whist = func(c game.LabContext) (game.Command, bool) {
		if c.View.Stage == "dealer-choice" {
			choice := game.BotCommand(c.View).Action
			r.mu.Lock()
			r.dealerChoice[choice]++
			r.mu.Unlock()
		}
		if innerWhist == nil {
			return game.Command{}, false
		}
		return innerWhist(c)
	}
	return p
}

func suitLengths(hand []game.Card) [4]int {
	var l [4]int
	for _, c := range hand {
		l[c.Suit()]++
	}
	return l
}

func runSession(args []string) error {
	fs := flag.NewFlagSet("session", flag.ExitOnError)
	players := fs.Int("players", 4, "number of players (3 or 4)")
	deals := fs.Int("deals", 20, "deals in one session")
	sessions := fs.Int("sessions", 4, "parallel sessions; each deals its own sequence")
	first := fs.Int("first", 0, "seeds start at first+1")
	workers := fs.Int("workers", 4, "parallel sessions actually run at once")
	spec := fs.String("policy", "bid=sim,trump=sim,passsim=1,bias8=6,bias9=3", "policy of every seat")
	seat0Spec := fs.String("seat0", "", "policy of seat 0 only; empty uses -policy for every seat")
	seat1Spec := fs.String("seat1", "", "policy of seat 1 only; empty uses -policy for every seat")
	seat2Spec := fs.String("seat2", "", "policy of seat 2 only; empty uses -policy for every seat")
	seat3Spec := fs.String("seat3", "", "policy of seat 3 only; empty uses -policy for every seat")
	ms := fs.Int("ms", 0, "card-play search limit in ms; 0 keeps the application's value")
	target := fs.Int("target", 30, "pool target per player; a session stops when the pool is full")
	name := fs.String("name", "", "run name (default: session-<time>)")
	dir := fs.String("dir", ".lab", "lab directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *players != 3 && *players != 4 {
		return fmt.Errorf("-players must be 3 or 4")
	}
	if *deals < 1 || *sessions < 1 || *workers < 1 {
		return fmt.Errorf("deals, sessions and workers must be at least 1")
	}
	base, err := game.ParseLabPolicy(*spec)
	if err != nil {
		return err
	}
	if *ms > 0 {
		base.Search.Msec = *ms
	}
	seatPolicies := make([]game.LabPolicy, *players)
	for i := range seatPolicies {
		seatPolicies[i] = base
	}
	for seat, seatSpec := range []string{*seat0Spec, *seat1Spec, *seat2Spec, *seat3Spec} {
		if seat >= *players || seatSpec == "" {
			continue
		}
		policy, err := game.ParseLabPolicy(seatSpec)
		if err != nil {
			return fmt.Errorf("seat %d: %w", seat, err)
		}
		if *ms > 0 {
			policy.Search.Msec = *ms
		}
		seatPolicies[seat] = policy
	}
	started := time.Now()
	runName := *name
	if runName == "" {
		runName = "session-" + started.Format("20060102-150405")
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
	params := runParams{Command: "session", Name: runName, Players: *players, Deals: *deals, First: *first, Workers: *workers,
		X: *spec, Commit: gitCommit(), GoVersion: runtime.Version(), Started: started, Unit: "points = numerator/(10*players)"}
	writeJSON(filepath.Join(runDir, "params.json"), params)
	logf("run %s: policy=%q players=%d sessions=%d deals=%d workers=%d commit=%s", runName, *spec, *players, *sessions, *deals, *workers, params.Commit)

	type sessionResult struct {
		index int
		deals []sessionDeal
	}
	results := make([]sessionResult, *sessions)
	recorders := make([]*sessionRecorder, *sessions)
	for i := range recorders {
		recorders[i] = newSessionRecorder()
	}
	type job struct{ index int }
	jobs := make(chan job)
	var wg sync.WaitGroup
	for w := 0; w < min(*workers, *sessions); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				rec := recorders[j.index]
				rows, err := playSession(*players, *deals, *target, int64(*first+j.index*(*deals)), seatPolicies, rec, j.index)
				if err != nil {
					logf("session %d failed: %v", j.index, err)
				}
				results[j.index] = sessionResult{index: j.index, deals: rows}
			}
		}()
	}
	for i := 0; i < *sessions; i++ {
		jobs <- job{index: i}
	}
	close(jobs)
	wg.Wait()

	var dealsOut []sessionDeal
	var bids []sessionBid
	dealerChoice := map[string]int{}
	for i := range results {
		dealsOut = append(dealsOut, results[i].deals...)
		bids = append(bids, recorders[i].bids...)
		for k, v := range recorders[i].dealerChoice {
			dealerChoice[k] += v
		}
	}
	dealsOut = append([]sessionDeal(nil), dealsOut...)
	writeJSONLines(filepath.Join(runDir, "deals.jsonl"), dealsOut)
	writeJSONLines(filepath.Join(runDir, "bids.jsonl"), bids)
	report := sessionReport(dealsOut, bids, dealerChoice, *players)
	logf("%s", strings.Join(report, "\n"))
	return nil
}

// playSession plays a consecutive sequence of deals on one table.
func playSession(players, deals, target int, first int64, seatPolicies []game.LabPolicy, rec *sessionRecorder, index int) ([]sessionDeal, error) {
	var out []sessionDeal
	seed := first + 1
	s, err := game.LabTable(players, seed)
	if err != nil {
		return nil, err
	}
	s.Target = target
	for d := 0; d < deals; d++ {
		rec.deal = d
		row := sessionDeal{Session: index, Deal: d, Seed: seed, Dealer: s.Dealer,
			PassPrice: s.PassPrice, PassStreak: s.PassStreak,
			Pool: append([]int(nil), s.Pool...), Mountain: append([]int(nil), s.Mountain...)}
		// ResultNumerators is the running balance of the party, so the deal's own result is
		// the difference from the balance before it.
		before := s.ResultNumerators()
		policies := make([]game.LabPolicy, players)
		for i := range policies {
			policies[i] = rec.policy(seatPolicies[i])
		}
		var res game.LabResult
		s, res = game.ResumeLabDealState(s, seed, policies)
		row.Kind, row.Declarer, row.Level, row.Suit = res.Kind, res.Declarer, res.Level, res.Suit
		row.Taken, row.Calls, row.Hand = res.Taken, res.Calls, res.Hand
		row.Whisters, row.Escapes, row.Claims = res.Whisters, res.Escapes, res.Claims
		row.ClaimTricks = res.ClaimTricks
		for seat := 0; seat < players; seat++ {
			row.Points = append(row.Points, game.LabPoints(res.Nums[seat]-before[seat], players))
			row.Total = append(row.Total, res.Points(seat))
		}
		if res.Err != nil {
			row.Err = res.Err.Error()
		}
		if len(res.Hand) > 0 && res.Suit >= 0 && res.Suit < 4 {
			lengths := suitLengths(res.Hand)
			row.TrumpLen = lengths[res.Suit]
			for _, l := range lengths {
				row.Longest = max(row.Longest, l)
			}
		}
		out = append(out, row)
		if s.FinishDue() || d == deals-1 {
			break
		}
		seed++
		s, err = game.LabNextDeal(s, seed)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func sessionReport(deals []sessionDeal, bids []sessionBid, dealerChoice map[string]int, players int) []string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	var lines []string
	flush := func(title string) {
		tw.Flush()
		lines = append(lines, title)
		lines = append(lines, strings.Split(strings.TrimRight(b.String(), "\n"), "\n")...)
		b.Reset()
		tw = tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	}
	flush(fmt.Sprintf("session: %d deals, %d players", len(deals), players))

	kind := map[string]int{}
	streak := map[int]int{}
	for _, d := range deals {
		kind[d.Kind]++
		streak[min(d.PassStreak, 4)]++
	}
	fmt.Fprintf(tw, "deal kind\tcount\tshare\n")
	for _, k := range []string{"contract", "misere", "pass"} {
		fmt.Fprintf(tw, "%s\t%d\t%.3f\n", k, kind[k], float64(kind[k])/float64(len(deals)))
	}
	fmt.Fprintf(tw, "raspasy at start\tcount\n")
	for s := 0; s <= 4; s++ {
		label := fmt.Sprintf("%d", s)
		if s == 4 {
			label = "4+"
		}
		fmt.Fprintf(tw, "%s\t%d\n", label, streak[s])
	}
	flush("deals")

	// Auction: every call, by how many calls came before it.
	type callStat struct {
		bids, passes, fallbacks, strongPasses int
		strengthSum                           float64
	}
	calls := map[int]*callStat{}
	opening := &callStat{}
	for _, e := range bids {
		c := calls[e.After]
		if c == nil {
			c = &callStat{}
			calls[e.After] = c
		}
		switch e.Action {
		case "bid":
			c.bids++
		case "pass":
			c.passes++
			if !e.HaveBid && e.Strength >= 6.5 {
				opening.strongPasses++
			}
		default:
			c.fallbacks++
		}
		if !e.HaveBid {
			opening.passes += boolInt(e.Action == "pass")
			opening.bids += boolInt(e.Action == "bid")
			opening.fallbacks += boolInt(e.Action != "bid" && e.Action != "pass")
			opening.strengthSum += e.Strength
		}
	}
	fmt.Fprintf(tw, "calls before\tbids\tpasses\tfallback\tpass share\n")
	for after := 0; after <= 6; after++ {
		c := calls[after]
		if c == nil {
			continue
		}
		total := c.bids + c.passes + c.fallbacks
		fmt.Fprintf(tw, "%d\t%d\t%d\t%d\t%.3f\n", after, c.bids, c.passes, c.fallbacks, float64(c.passes)/float64(total))
	}
	if total := opening.bids + opening.passes + opening.fallbacks; total > 0 {
		fmt.Fprintf(tw, "opening call\t%d bids\t%d passes\t%d fallback\tpass share %.3f\tmean strength %.2f\n",
			opening.bids, opening.passes, opening.fallbacks, float64(opening.passes)/float64(total), opening.strengthSum/float64(total))
	}
	flush("auction")

	// Passes and bids by the strength of the hand: a strong hand that passes is the complaint.
	type band struct{ passes, bids int }
	bands := map[int]*band{}
	for _, e := range bids {
		if e.Action != "pass" && e.Action != "bid" {
			continue
		}
		b := int(e.Strength)
		if b < 4 {
			b = 4
		}
		if b > 9 {
			b = 9
		}
		entry := bands[b]
		if entry == nil {
			entry = &band{}
			bands[b] = entry
		}
		if e.Action == "pass" {
			entry.passes++
		} else {
			entry.bids++
		}
	}
	fmt.Fprintf(tw, "handTricks\tpasses\tbids\tpass share\n")
	for b := 4; b <= 9; b++ {
		e := bands[b]
		if e == nil {
			continue
		}
		total := e.passes + e.bids
		label := fmt.Sprintf("%d-%d", b, b+1)
		if b == 9 {
			label = "9+"
		}
		fmt.Fprintf(tw, "%s\t%d\t%d\t%.3f\n", label, e.passes, e.bids, float64(e.passes)/float64(total))
	}
	flush("passes by hand strength")

	// Raspasy: tricks taken on all-pass deals.
	hist := make([]int, 11)
	var takenSum, seats, ge7, ge8, maxTaken int
	var mountainSum int
	for _, d := range deals {
		if d.Kind != "pass" {
			continue
		}
		for _, t := range d.Taken {
			hist[min(t, 10)]++
			takenSum += t
			seats++
			if t >= 7 {
				ge7++
			}
			if t >= 8 {
				ge8++
			}
			if t > maxTaken {
				maxTaken = t
			}
		}
		for _, m := range d.Mountain {
			mountainSum += m
		}
	}
	if seats > 0 {
		fmt.Fprintf(tw, "tricks taken\tseats\tshare\n")
		for t := 0; t <= 10; t++ {
			if hist[t] == 0 {
				continue
			}
			fmt.Fprintf(tw, "%d\t%d\t%.3f\n", t, hist[t], float64(hist[t])/float64(seats))
		}
		fmt.Fprintf(tw, "mean %.2f tricks; >=7: %d (%.3f); >=8: %d (%.3f); max %d; mountain total %d\n",
			float64(takenSum)/float64(seats), ge7, float64(ge7)/float64(seats), ge8, float64(ge8)/float64(seats), maxTaken, mountainSum)
	}
	flush("raspasy")

	// Contracts: level mix, success, whistling and the special exits.
	levels := map[int]int{}
	var contractsMade, contractsFailed, misereMade, misereFailed int
	var whistDeals [3]int
	var escapeDeals, escapeCalls, claimCalls int
	escapeLevels := map[int]int{}
	var escapePoints float64
	for _, d := range deals {
		if d.Kind != "pass" {
			whistDeals[min(d.Whisters, 2)]++
		}
		claimCalls += d.Claims
		if d.Escapes > 0 {
			escapeDeals++
			escapeCalls += d.Escapes
			escapeLevels[d.Level]++
			if d.Declarer >= 0 && d.Declarer < len(d.Points) {
				escapePoints += d.Points[d.Declarer]
			}
		}
		switch d.Kind {
		case "contract":
			levels[d.Level]++
			if d.Level > 0 && d.Declarer >= 0 && d.Declarer < len(d.Taken) {
				if d.Taken[d.Declarer] >= d.Level {
					contractsMade++
				} else {
					contractsFailed++
				}
			}
		case "misere":
			if d.Declarer >= 0 && d.Declarer < len(d.Taken) && d.Taken[d.Declarer] == 0 {
				misereMade++
			} else {
				misereFailed++
			}
		}
	}
	fmt.Fprintf(tw, "contract level\tcount\tshare\n")
	levelKeys := sortedKeys(levels)
	levelTotal := 0
	for _, level := range levelKeys {
		levelTotal += levels[level]
	}
	for _, level := range levelKeys {
		fmt.Fprintf(tw, "%d\t%d\t%.3f\n", level, levels[level], float64(levels[level])/float64(max(1, levelTotal)))
	}
	if n := contractsMade + contractsFailed; n > 0 {
		fmt.Fprintf(tw, "contracts made\t%d (%.3f)\tfailed\t%d (%.3f)\n",
			contractsMade, float64(contractsMade)/float64(n), contractsFailed, float64(contractsFailed)/float64(n))
	}
	if n := misereMade + misereFailed; n > 0 {
		fmt.Fprintf(tw, "misere made\t%d\tfailed\t%d\n", misereMade, misereFailed)
	}
	fmt.Fprintf(tw, "whist\tnone\t%d\tone\t%d\ttwo\t%d\n", whistDeals[0], whistDeals[1], whistDeals[2])
	if escapeDeals > 0 {
		fmt.Fprintf(tw, "escape (without three)\tdeals\t%d\tcalls\t%d\tmean declarer points\t%.2f\n",
			escapeDeals, escapeCalls, escapePoints/float64(escapeDeals))
		for _, level := range sortedKeys(escapeLevels) {
			fmt.Fprintf(tw, "  level %d\t%d\n", level, escapeLevels[level])
		}
	}
	fmt.Fprintf(tw, "claims proposed\t%d\n", claimCalls)
	claimLeft := map[int]int{}
	for _, d := range deals {
		if d.Claims > 0 && d.ClaimTricks > 0 {
			claimLeft[d.ClaimTricks]++
		}
	}
	for _, left := range sortedKeys(claimLeft) {
		fmt.Fprintf(tw, "  claimed tricks %d\t%d\n", left, claimLeft[left])
	}
	flush("contracts and events")

	// Trump length against the longest suit of the declarer's hand.
	var trumped, short, shortWithLong int
	var gapSum float64
	lengths := map[int]int{}
	for _, d := range deals {
		if len(d.Hand) == 0 || d.Suit < 0 || d.Suit > 3 {
			continue
		}
		trumped++
		lengths[d.TrumpLen]++
		if d.TrumpLen < d.Longest {
			short++
			gapSum += float64(d.Longest - d.TrumpLen)
		}
		if d.TrumpLen <= 4 && d.Longest >= 5 {
			shortWithLong++
		}
	}
	if trumped > 0 {
		fmt.Fprintf(tw, "contracts\t%d\ttrump shorter than longest\t%d (%.3f)\tshort 4 vs long 5+\t%d (%.3f)\tmean gap %.2f\n",
			trumped, short, float64(short)/float64(trumped), shortWithLong, float64(shortWithLong)/float64(trumped), gapSum/max(1, float64(short)))
		keys := make([]int, 0, len(lengths))
		for k := range lengths {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		for _, k := range keys {
			fmt.Fprintf(tw, "trump length %d\t%d (%.3f)\n", k, lengths[k], float64(lengths[k])/float64(trumped))
		}
	}
	flush("trump")

	if len(dealerChoice) > 0 {
		fmt.Fprintf(tw, "dealer-choice\n")
		keys := make([]string, 0, len(dealerChoice))
		for k := range dealerChoice {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(tw, "%s\t%d\n", k, dealerChoice[k])
		}
	}
	flush("dealer")

	// Pools: how long each one ran and how much the table accumulated.
	final := map[int]sessionDeal{}
	for _, d := range deals {
		final[d.Session] = d
	}
	if len(final) > 0 {
		var poolSum, mountainSum, dealsSum int
		for _, d := range final {
			for _, p := range d.Pool {
				poolSum += p
			}
			for _, m := range d.Mountain {
				mountainSum += m
			}
			dealsSum += d.Deal + 1
		}
		fmt.Fprintf(tw, "pools\t%d\tmean deals\t%.1f\tmean pool total\t%.1f\tmean mountain total\t%.1f\n",
			len(final), float64(dealsSum)/float64(len(final)), float64(poolSum)/float64(len(final)), float64(mountainSum)/float64(len(final)))
	}
	flush("pools")
	return lines
}

func sortedKeys(m map[int]int) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// writeJSONLines writes one JSON value per line.
func writeJSONLines[T any](path string, rows []T) {
	f, err := os.Create(path)
	if err != nil {
		return
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, row := range rows {
		if err := enc.Encode(row); err != nil {
			return
		}
	}
}
