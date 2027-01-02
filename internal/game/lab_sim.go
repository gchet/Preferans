package game

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Lab adapters: the simulation-based decisions live in bot_sim.go (they are part of
// the application's bot); here they are exposed as per-phase hooks for botlab.

// LabSim holds the parameters of the simulation-based policies.
type LabSim = SimOptions

// DefaultLabSim returns the starting parameters.
func DefaultLabSim() LabSim { return DefaultSimOptions() }

func labBidSim(opt *LabSim) LabHook {
	return func(c LabContext) (Command, bool) {
		situation := c.Situation()
		return simBid(context.Background(), opt, situation.View, situation.Auction, c.Seed)
	}
}

func labDiscardSim(opt *LabSim) LabHook {
	return func(c LabContext) (Command, bool) { return simDiscard(context.Background(), opt, c.View, c.Seed) }
}

func labWhistSim(opt *LabSim) LabHook {
	return func(c LabContext) (Command, bool) { return simWhist(context.Background(), opt, c.View, c.Seed) }
}

// ParseLabPolicy reads "key=value,key=value". Keys:
//
//	samples, exact, ms   card-play search settings
//	oldtie=1             choose between equally valued moves the old way (low, top of a sequence)
//	early=1              stop the card search while one move leads by a clear margin
//	escape=1             value a six or a seven no worse than the "without three" exit
//	claim=1              the declarer claims all remaining tricks when its cards make them sure
//	enum=N               list and search every deal when there are at most N (late game)
//	pdef=S               weigh deals by the hidden defenders' whist or pass (width S in tricks)
//	pdeft=T              the defensive strength (handTricks) at which a defender whists as often as not (3)
//	pbid=S               weigh deals by the hidden defenders' calls in the auction (width S in tricks)
//	pbelief=S            weigh deals by how well the declarer's whole hand fits the contract (width S in tricks)
//	pdiscard=B           weigh deals by how likely the declarer kept the stronger hand when discarding (sharpness B)
//	whist=base|first|always|sim
//	bid=sim|pass         bidding by simulation, or always pass (every deal becomes an all-pass deal)
//	trump=sim            discard and final contract by simulation
//	smart                shorthand for bid=sim,trump=sim,whist=sim
//	sims, topk           simulation samples per decision, discard candidates
//	margin, passvalue    bid when the best contract beats passvalue+margin points
//	whistmin             whist when it beats passing by this many points
//	belief, beliefshift  weight sampled declarer hands by how well they fit the bid (sigma, centre shift)
//	endgame=N            play sampled deals out exactly once N cards or fewer remain
//	passaces=S           lower the value of passing with several aces by S times a table of losses
//	eval10=1             estimate tricks with the trained hand evaluator instead of handTricks
//	eval10bid=1          the same, in the bid-side model only (pass value, belief)
//	eval10discard=1      the same, in the discard pruning only
//	evalcal=1            put the estimator's numbers back on the handTricks scale (monotone, keeps order)
//	passfallback=1       when the best contract does not beat the price of passing, leave the
//	                     decision to the heuristic bidder, as the bot did before the simulation
//	                     decided the pass itself (the baseline that change is measured against)
//	streakexit=1         the pass-value model respects the pass-exit level: after a raspasy a
//	                     later seat enters at the pass-exit level, not at six, as the rules say
//	ownwhist=1           the bid-side model assumes the bot whists when defending (default: it passes, so the defence is worth nothing and defendsim is inert)
//	own=1                a defender takes "own" (half) when it is offered, and the first defender
//	                     on return compares a whist with leaving the own to the partner
//	wend=N               the whist decision plays the sampled deals out exactly from N cards left (30: whole deal)
//	wpartner=T           a partner who has not answered whists in a sample only if his handTricks reach T
//	firstmin=D           the first defender whists only when he clears D more points than usual
//	nohalfpass=1         with own=1, a plain whist must beat the pass, not zero (lab only)
//	retpass=1            with own=1, the return after a half must beat the pass, not zero (lab only)
//	whistzero=1          decide a plain whist by its own result against zero, not against the pass (lab only)
//	ownrisk=K            how many standard deviations of the sampled whist the own must beat
//	                     (default 1: an uncertain whist gives way to the guaranteed own)
//	defendsim=W          value passing by simulating the defence of the contract already bid (1 = fully)
//	bidsigma=S           weigh sampled deals by how likely the other seats' calls were for their hands (tricks)
//	passrisk=Q           value a pass into a dearer raspasy at the Q-th quantile of the sampled results
//	passriskat=K         lowest pass streak at which passrisk applies (default 1: the doubled price)
//	bidrisk=Q            value the pass at the Q-th quantile at every price: the bidding-aggression knob
//	passsim=W            value passing by simulating the all-pass deal of the hand (1 = fully, replaces passaces)
//	passshift=S          tricks threshold shift at which a later bidder is assumed to bid (passsim)
//	bias6..bias10=B      add B points to the simulated value of contracts of that level (calibration)
//	partner=pass|whist   what the first defender assumes about the other defender (default whist)
//	secondpass=1         the second defender balances a dark second whist against leaving a
//	                     whisting partner alone; 0 restores the plain simulation comparison
//	secondset=K          with secondpass=1, how many points the open single-whister defence is
//	                     worth when the sampled declarer is certainly set
//
// Unknown keys are an error, so a typo cannot silently turn into a comparison of
// identical bots.
func ParseLabPolicy(spec string) (LabPolicy, error) {
	p := LabPolicy{Name: spec, Search: DefaultLabSearch(), Sim: DefaultLabSim()}
	if strings.TrimSpace(spec) == "" || spec == "base" {
		p.Name = "base"
		return p, nil
	}
	var bidSim, trumpSim, whistSim bool
	for _, kv := range strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == ':' }) {
		key, value, _ := strings.Cut(strings.TrimSpace(kv), "=")
		switch key {
		case "smart":
			bidSim, trumpSim, whistSim = true, true, true
			continue
		case "bid", "trump":
			if value != "sim" && value != "base" && !(key == "bid" && value == "pass") {
				return p, fmt.Errorf("%s=%q: expected sim or base (bid also accepts pass)", key, value)
			}
			if key == "bid" {
				bidSim = value == "sim"
				if value == "pass" {
					p.Bid = labBidPass
				}
			} else {
				trumpSim = value == "sim"
			}
			continue
		case "partner":
			if value != "pass" && value != "whist" {
				return p, fmt.Errorf("partner=%q: expected pass or whist", value)
			}
			p.Sim.PartnerPass = value == "pass"
			continue
		case "whist":
			switch value {
			case "base":
			case "first":
				p.Whist = labWhistFirst
			case "always":
				p.Whist = labWhistAlways
			case "sim":
				whistSim = true
			default:
				return p, fmt.Errorf("whist=%q: expected base, first, always or sim", value)
			}
			continue
		}
		number, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return p, fmt.Errorf("unknown policy key %q in %q (or %s=%q is not a number)", key, spec, key, value)
		}
		switch key {
		case "samples":
			p.Search.Samples = int(number)
		case "exact":
			p.Search.ExactCards = int(number)
		case "ms":
			p.Search.Msec = int(number)
		case "eval10":
			p.Sim.UseEval = number != 0
		case "eval10bid":
			p.Sim.EvalBid = number != 0
		case "eval10discard":
			p.Sim.EvalDiscard = number != 0
		case "evalcal":
			p.Sim.EvalCalibrate = number != 0
		case "passfallback":
			p.Sim.PassFallback = number != 0
		case "streakexit":
			p.Sim.PassExitStreak = number != 0
		case "passrisk":
			p.Sim.PassRisk = number
		case "passriskat":
			p.Sim.PassRiskMinStreak = int(number)
		case "bidrisk":
			p.Sim.BidRisk = number
		case "ownwhist":
			p.Sim.OwnWhist = number != 0
		case "own":
			p.Sim.OwnChoice = number != 0
		case "secondpass":
			p.Sim.SecondPass = number != 0
		case "secondset":
			p.Sim.SecondSet = number
		case "wend":
			p.Sim.WhistEndgame = int(number)
		case "wpartner":
			p.Sim.PartnerTricks = number
		case "firstmin":
			p.Sim.FirstMin = number
		case "nohalfpass":
			p.Sim.NoHalfPass = number != 0
		case "retpass":
			p.Sim.RetPass = number != 0
		case "whistzero":
			p.Sim.WhistVsZero = number != 0
		case "ownrisk":
			p.Sim.OwnRisk = number
		case "oldtie":
			p.Search.LegacyTie = number != 0
		case "early":
			p.Search.EarlyExit = number != 0
		case "escape":
			p.Sim.Escape = number != 0
		case "claim":
			p.Search.ClaimAll = number != 0
		case "enum":
			p.Search.Enumerate = int(number)
		case "pdef":
			p.Search.DefenceSigma = number
		case "pdeft":
			p.Search.DefenceTricks = number
		case "pbid":
			p.Search.DefenceBidSigma = number
		case "pbelief":
			p.Search.Belief = number
		case "pdiscard":
			p.Search.DiscardBeta = number
		case "sims":
			p.Sim.Samples = int(number)
		case "topk":
			p.Sim.TopK = int(number)
		case "margin":
			p.Sim.Margin = number
		case "passaces":
			p.Sim.PassAces = number
		case "passsim":
			p.Sim.PassSim = number
		case "bidsigma":
			p.Sim.BidSigma = number
		case "defendsim":
			p.Sim.DefendSim = number
		case "passshift":
			p.Sim.PassSimShift = number
		case "bias6", "bias7", "bias8", "bias9", "bias10":
			level, _ := strconv.Atoi(strings.TrimPrefix(key, "bias"))
			p.Sim.LevelBias[level-6] = number
		case "passvalue":
			p.Sim.PassValue = number
		case "whistmin":
			p.Sim.WhistMin = number
		case "endgame":
			p.Sim.Endgame = int(number)
		case "belief":
			p.Sim.Belief = number
		case "beliefshift":
			p.Sim.BeliefShift = number
		default:
			return p, fmt.Errorf("unknown policy key %q in %q", key, spec)
		}
	}
	sim := &p.Sim
	if bidSim {
		p.Bid = labBidSim(sim)
	}
	if trumpSim {
		p.Discard = labDiscardSim(sim)
	}
	if whistSim {
		p.Whist = labWhistSim(sim)
	}
	return p, nil
}

// LabHandStrength is the bidding model's estimate of a ten-card hand: the tricks it takes
// in its best trump, and that trump.
func LabHandStrength(hand []Card) (float64, int) {
	opt := SimOptions{}
	return simHandStrength(&opt, hand)
}

// labBidPass passes in the auction, so that every deal is an all-pass deal and only
// the card play of the all-pass game differs between policies.
func labBidPass(c LabContext) (Command, bool) {
	for _, a := range c.View.Actions {
		if a == "pass" {
			return Command{Action: "pass"}, true
		}
	}
	return Command{}, false
}
