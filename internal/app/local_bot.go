package app

import (
	"context"
	"encoding/binary"
	"hash/fnv"
	"preferans/config"
	"preferans/internal/game"
	"preferans/locales"
	"slices"
	"time"
)

func (a *App) startLocalSearchLocked(s *game.State, seat int, sources ...string) {
	if a.ai.pending != nil {
		return
	}
	source := game.SourceLocalBot
	if len(sources) > 0 && sources[0] != "" {
		source = sources[0]
	}
	snapshot := s.Clone()
	// Bots always whistle: the forced pass the host used to switch on made the defence worse
	// (measured on 1200 paired deals: sim whist +0.078 ± 0.059 points per deal against always
	// passing), and the lab audit found the model rather over- than under-whistling.
	ownWhist := true
	bidRisk := a.appearance.BotBidRiskValue()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(config.Interface.LocalBotSearchTimeMs)*time.Millisecond)
	request := &aiRequest{table: s.ID, revision: s.Revision, seat: seat, cancel: cancel, started: time.Now()}
	a.ai.pending = request
	a.broadcastLocked()
	go func() {
		defer cancel()
		situation, _ := snapshot.BotChoices(seat, nil)
		hash := fnv.New64a()
		_, _ = hash.Write([]byte(snapshot.ID))
		var revision [8]byte
		binary.LittleEndian.PutUint64(revision[:], snapshot.Revision)
		_, _ = hash.Write(revision[:])
		command, stats := game.SearchBotCommand(ctx, situation, localSearchOptions(int64(hash.Sum64()), ownWhist, bidRisk))
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.ai.pending != request {
			return
		}
		a.ai.pending = nil
		current := a.saved.State
		if current == nil || current.ID != request.table || current.Revision != request.revision || current.Actor() != seat || a.pausedLocked() {
			return
		}
		// Deadline exhaustion still yields the best completed search batch.
		if snapshot.Claim != nil {
			result := locales.Text("go.bot.claim_rejected")
			if command.Action == "accept-claim" {
				result = locales.Text("go.bot.claim_accepted")
			}
			a.logLocked("%s", locales.Format("go.bot.claim_search", current.Players[seat].Name, result, stats.Nodes, stats.Elapsed.Milliseconds()))
		} else {
			a.logLocked("%s", locales.Format("go.bot.local_search", current.Players[seat].Name, stats.Samples, stats.Nodes, stats.Elapsed.Milliseconds()))
		}
		if err := a.commandFromLocked(command, commandOrigin{Source: source, Search: &stats}); err != nil {
			// A conservative, legal fallback prevents a bot from stalling a party.
			if err = a.commandFromLocked(game.BotCommand(current.View(seat)), commandOrigin{Source: game.SourceForcedFallback}); err != nil {
				a.lastError = err.Error()
			}
		}
	}()
}

// localSearchOptions keeps the search presets in one place: live bots and
// replay hints evaluate a position exactly the same way.
func localSearchOptions(seed int64, ownWhist bool, bidRisk float64) game.SearchOptions {
	return game.SearchOptions{
		Samples: config.Interface.LocalBotSearchSamples, ExactCards: config.Interface.LocalBotExactCards, Seed: seed,
		// A decision whose best move leads by a wide margin stops the sample loop instead
		// of waiting out the whole time limit; a close one keeps the full budget. Measured
		// on 1200 paired deals: the chosen cards are identical to the full search on deals
		// with a contract, and the search only ever ends sooner. Raspasy are excluded.
		EarlyExit: true,
		// A six or a seven is worth no less than the "without three" exit, and after the
		// talon the bot takes that exit when the best play is worse. On dear raspasy this
		// is also the way out: bidding seven costs less than playing the raspas on.
		// Measured on 600 paired deals: -0.006 ± 0.019 points per deal, +0.003 ± 0.002 on
		// deals with a contract.
		Escape: true,
		// The declarer proposes a claim instead of playing the deal out: all the tricks when
		// its own cards make them unavoidable, or the exact number when it sees every card and
		// the result is settled (botClaimValue). Once per deal, a refusal is not repeated.
		ClaimAll: true, SimSamples: config.Interface.LocalBotSimSamples, OwnWhist: ownWhist,
		// The second defender may take the half whist, and the return after it is decided by the
		// simulation (lab keys own=1,ownrisk=0,nohalfpass=1,retpass=1). The first defender whists as
		// before. Chosen for the manner of play, closer to the recorded human one: against the
		// released rule it measured -0.048 +- 0.030 points a deal on three players.
		OwnChoice: true,
		Enumerate: config.Interface.LocalBotEnumerateLimit, Belief: config.Interface.LocalBotBelief, DiscardBeta: config.Interface.LocalBotDiscardBeta,
		DefendSim: config.Interface.LocalBotDefendSim, BidSigma: config.Interface.LocalBotBidSigma,
		BidRisk: bidRisk,
		UseEval: config.Interface.LocalBotEval10, EvalCalibrate: config.Interface.LocalBotEval10}
}

// claimOpen: the declarer may still propose a claim, even with a single card to play.
func claimOpen(v game.View) bool {
	return !v.ClaimRejected && v.TrickNo < 9 && slices.Contains(v.Actions, "claim")
}
