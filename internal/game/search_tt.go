package game

import (
	"math"
	"math/bits"
	"sync"
	"sync/atomic"
)

// Exact endgame search: a transposition table plus, when the scoring allows it,
// alpha-beta pruning.
//
// Table. The value of a position depends only on the hands of the three players,
// the tricks taken so far, the trick in progress and whose turn it is (and, in
// an all-pass deal, the two talon cards still to be led). The same position is
// reached through different orders of play, so every searched position is
// remembered and never solved twice. The key is complete, so the table gives the
// same values as the plain search.
//
// Relative ranks. Only the order of the cards still in play matters, never their
// absolute ranks: once the eight and the nine of a suit are gone, the ten and the
// seven beat and lose exactly as before. So the key of a position is, for each suit,
// the sequence of owners (hand 1, 2, 3, a card on the table, the talon card still to
// come) of the cards still in play, read from the lowest rank up, with the played
// cards erased. Positions that differ only in which ranks were already played share
// one entry, and so do the sampled deals of one decision, which is where most of the
// hits come from. The move kept in an entry is relative too: the suit and the place
// of the card among the cards in play of that suit.
//
// Alpha-beta. It needs the two sides to be strictly opposed: the declarer's
// objective and the defenders' objective must be strictly decreasing functions of
// each other over every possible final distribution of tricks. This is checked
// numerically against the real scorer once per search (prepare), so it holds for
// the rules in force rather than by assumption. When the check fails (all-pass,
// and any scoring that is not strictly opposed) only the table is used.
// Alpha-beta then works on the declarer's objective alone: the declarer
// maximises it, the defenders minimise it. This chooses the same values as the
// defenders maximising their own objective.

const ttBits = 18

type ttEntry struct {
	pat   [2]uint64
	salt  uint32
	meta  uint64
	res   [4]float64
	flag  uint8
	move  int8
	depth uint8
}

const (
	ttExact uint8 = 1 + iota
	ttLower
	ttUpper
)

type transTable struct{ entries []ttEntry }

// Tables are large, so they are reused between searches. Entries carry the salt of
// the search that wrote them and are ignored by any other search.
var (
	ttPool = sync.Pool{New: func() any { return &transTable{entries: make([]ttEntry, 1<<ttBits)} }}
	ttSalt atomic.Uint32
)

func (e *searchEngine) release() {
	if e.tt != nil {
		ttPool.Put(e.tt)
		e.tt = nil
	}
}

// ttKey returns the canonical key of the position (see Relative ranks above), and the
// mask of the cards in play, which turns a card into its relative place and back.
func (e *searchEngine) ttKey(p *searchPosition) (pat [2]uint64, meta uint64, inPlay uint32) {
	var owner [32]uint8
	for i, seat := range p.active {
		for m := p.hands[seat]; m != 0; m &= m - 1 {
			owner[bits.TrailingZeros32(m)] = uint8(i + 1)
		}
	}
	for i := 0; i < p.trickLen; i++ {
		owner[p.trick[i].Card] = uint8(4 + i)
	}
	if p.allPass && p.trickNo == 0 {
		owner[p.talon[1]] = 7
	}
	var code [4]uint64
	for suit := 0; suit < 4; suit++ {
		for rank := 0; rank < 8; rank++ {
			if o := owner[suit*8+rank]; o != 0 {
				code[suit] = code[suit]<<3 | uint64(o)
				inPlay |= uint32(1) << (suit*8 + rank)
			}
		}
	}
	pat[0] = code[0] | code[1]<<24
	pat[1] = code[2] | code[3]<<24
	meta = uint64(p.taken[0]) | uint64(p.taken[1])<<4 | uint64(p.taken[2])<<8 | uint64(p.taken[3])<<12
	meta |= uint64(p.turn)<<16 | uint64(p.trickLen)<<18 | uint64(p.trickNo)<<21
	return pat, meta, inPlay
}

// ttMoveCode is the relative place of a card: its suit and how many cards of that suit
// in play are lower than it.
func ttMoveCode(inPlay uint32, card Card) int {
	below := inPlay >> (8 * card.Suit()) & (uint32(1)<<card.Rank() - 1)
	return card.Suit()*8 + bits.OnesCount32(below)
}

// ttMoveCard is the card at a relative place in the position, or -1.
func ttMoveCard(inPlay uint32, code int) int {
	if code < 0 {
		return -1
	}
	suit, k := code/8, code%8
	b := inPlay >> (8 * suit) & 255
	for ; k > 0 && b != 0; k-- {
		b &= b - 1
	}
	if b == 0 {
		return -1
	}
	return suit*8 + bits.TrailingZeros32(b)
}

func ttHash(pat [2]uint64, meta uint64) uint64 {
	x := pat[0]*0x9E3779B97F4A7C15 ^ pat[1]*0xC2B2AE3D27D4EB4F ^ meta*0x27D4EB2F165667C5
	x ^= x >> 31
	x *= 0xD6E8FEB86659FD93
	x ^= x >> 29
	return x
}

func (e *searchEngine) ttSlot(pat [2]uint64, meta uint64) int {
	return int(ttHash(pat, meta)&(1<<ttBits-1)) &^ 1
}

// ttGet returns a copy of the entry for the position, if any.
func (e *searchEngine) ttGet(pat [2]uint64, meta uint64) (ttEntry, bool) {
	base := e.ttSlot(pat, meta)
	for i := base; i < base+2; i++ {
		t := &e.tt.entries[i]
		if t.flag != 0 && t.salt == e.salt && t.meta == meta && t.pat == pat {
			return *t, true
		}
	}
	return ttEntry{}, false
}

func (e *searchEngine) ttPut(pat [2]uint64, meta uint64, flag uint8, res [4]float64, move int, depth int) {
	base := e.ttSlot(pat, meta)
	victim := base
	for i := base; i < base+2; i++ {
		t := &e.tt.entries[i]
		if t.flag != 0 && t.salt == e.salt && t.meta == meta && t.pat == pat {
			victim = i
			break
		}
		stale := t.flag == 0 || t.salt != e.salt
		v := &e.tt.entries[victim]
		if stale || (v.flag != 0 && v.salt == e.salt && t.depth < v.depth) {
			victim = i
		}
		if stale {
			break
		}
	}
	e.tt.entries[victim] = ttEntry{pat: pat, salt: e.salt, meta: meta, res: res, flag: flag, move: int8(move), depth: uint8(depth)}
}

func (p *searchPosition) cardsLeft() int { return (10-p.trickNo)*3 - p.trickLen }

func tricksIndex(p *searchPosition) int {
	return p.taken[p.active[0]]*121 + p.taken[p.active[1]]*11 + p.taken[p.active[2]]
}

// prepare allocates the table and decides whether alpha-beta is sound, using p
// only as a template (contract, seats).
func (e *searchEngine) prepare(p searchPosition) {
	e.prepared = true
	e.tt = ttPool.Get().(*transTable)
	e.salt = ttSalt.Add(1)
	if e.salt == 0 {
		e.salt = ttSalt.Add(1)
	}
	if p.allPass {
		return
	}
	defender := -1
	for _, seat := range p.active {
		if seat != p.declarer {
			defender = seat
			break
		}
	}
	if defender < 0 {
		return
	}
	type outcome struct {
		ud, uf float64
		vec    [4]float64
		index  int
	}
	var list []outcome
	for a := 0; a <= 10; a++ {
		for b := 0; a+b <= 10; b++ {
			q := p
			q.taken = [4]int{}
			q.taken[p.active[0]], q.taken[p.active[1]], q.taken[p.active[2]] = a, b, 10-a-b
			vec := e.leaf(q)
			list = append(list, outcome{e.objective(vec, p.declarer), e.objective(vec, defender), vec, tricksIndex(&q)})
		}
	}
	for i := range list {
		for j := i + 1; j < len(list); j++ {
			x, y := list[i], list[j]
			if math.Abs(x.ud-y.ud) <= 1e-9 {
				if math.Abs(x.uf-y.uf) > 1e-9 {
					return
				}
			} else if (x.ud < y.ud) != (x.uf > y.uf) || math.Abs(x.uf-y.uf) <= 1e-9 {
				return
			}
		}
	}
	e.vecByU = make(map[float64][4]float64, len(list))
	e.uScalar = make([]float64, 11*11*11)
	for _, o := range list {
		e.uScalar[o.index] = o.ud
		e.vecByU[o.ud] = o.vec
	}
	e.opposed = true
}

// exact solves the position to the end of the deal.
func (e *searchEngine) exact(p searchPosition) ([4]float64, bool) {
	if !e.prepared {
		e.prepare(p)
	}
	if e.opposed {
		value, ok := e.alphaBeta(p, math.Inf(-1), math.Inf(1))
		if !ok {
			return [4]float64{}, false
		}
		if vec, found := e.vecByU[value]; found {
			return vec, true
		}
	}
	return e.plain(p)
}

// plain is the full minimax of the original search, with the table.
func (e *searchEngine) plain(p searchPosition) ([4]float64, bool) {
	e.nodes++
	if e.nodes%32 == 0 && e.ctx.Err() != nil {
		return [4]float64{}, false
	}
	if p.trickNo == 10 {
		return e.leaf(p), true
	}
	h, meta, _ := e.ttKey(&p)
	if t, ok := e.ttGet(h, meta); ok && t.flag == ttExact {
		return t.res, true
	}
	moves := p.reduceMoves(p.legal(), nil)
	best := math.Inf(-1)
	var chosen [4]float64
	for moves != 0 {
		card := Card(bits.TrailingZeros32(moves))
		moves &^= uint32(1) << card
		next := p
		next.play(card)
		result, ok := e.plain(next)
		if !ok {
			return result, false
		}
		value := e.objective(result, p.turn)
		if value > best {
			best, chosen = value, result
		}
	}
	e.ttPut(h, meta, ttExact, chosen, -1, p.cardsLeft())
	return chosen, true
}

// alphaBeta returns the declarer's objective under optimal play (fail-soft).
func (e *searchEngine) alphaBeta(p searchPosition, alpha, beta float64) (float64, bool) {
	e.nodes++
	if e.nodes%32 == 0 && e.ctx.Err() != nil {
		return 0, false
	}
	if p.trickNo == 10 {
		return e.uScalar[tricksIndex(&p)], true
	}
	h, meta, inPlay := e.ttKey(&p)
	alpha0, beta0 := alpha, beta
	hint := -1
	if t, ok := e.ttGet(h, meta); ok {
		hint = ttMoveCard(inPlay, int(t.move))
		v := t.res[0]
		switch t.flag {
		case ttExact:
			return v, true
		case ttLower:
			alpha = math.Max(alpha, v)
		case ttUpper:
			beta = math.Min(beta, v)
		}
		if alpha >= beta {
			return v, true
		}
	}
	moves := p.reduceMoves(p.legal(), nil)
	var list [16]Card
	n := e.order(&p, moves, hint, &list)
	if n == 0 {
		return 0, false
	}
	maxing := p.turn == p.declarer
	best, bestMove := math.Inf(1), -1
	if maxing {
		best = math.Inf(-1)
	}
	for i := 0; i < n; i++ {
		next := p
		next.play(list[i])
		v, ok := e.alphaBeta(next, alpha, beta)
		if !ok {
			return 0, false
		}
		if maxing {
			if v > best {
				best, bestMove = v, int(list[i])
			}
			alpha = math.Max(alpha, best)
		} else {
			if v < best {
				best, bestMove = v, int(list[i])
			}
			beta = math.Min(beta, best)
		}
		if alpha >= beta {
			break
		}
	}
	flag := ttExact
	if best <= alpha0 {
		flag = ttUpper
	} else if best >= beta0 {
		flag = ttLower
	}
	code := -1
	if bestMove >= 0 {
		code = ttMoveCode(inPlay, Card(bestMove))
	}
	e.ttPut(h, meta, flag, [4]float64{best}, code, p.cardsLeft())
	return best, true
}

// order lists the moves best-first for pruning: the table move, then cards that
// win the trick cheaply for a side that wants tricks, or that shed high cards
// safely for a side that does not. It only affects speed, never values.
func (e *searchEngine) order(p *searchPosition, moves uint32, hint int, out *[16]Card) int {
	var score [16]int
	n := 0
	want := !p.allPass && !(p.contract.Misere && p.turn == p.declarer)
	trump := -1
	if !p.allPass && !p.contract.Misere && p.contract.Suit < 4 {
		trump = p.contract.Suit
	}
	current := -1
	if p.trickLen > 0 {
		current = p.winner()
	}
	for m := moves; m != 0 && n < 16; n++ {
		card := Card(bits.TrailingZeros32(m))
		m &^= uint32(1) << card
		rank := card.Rank()
		s := 0
		switch {
		case int(card) == hint:
			s = 1000
		case p.trickLen == 0:
			if want {
				s = 20 + rank
				if card.Suit() == trump {
					s += 8
				}
			} else {
				s = -rank
			}
		default:
			q := *p
			q.trick[q.trickLen] = Play{Seat: p.turn, Card: card}
			q.trickLen++
			w := q.winner()
			same := (w == p.declarer) == (p.turn == p.declarer)
			switch {
			case want && w == p.turn:
				s = 100 - rank
				if card.Suit() == trump && p.trick[0].Card.Suit() != trump {
					s -= 20
				}
			case want && same && w == current:
				s = 40 - rank
			case want:
				s = -rank
			case w == p.turn:
				s = -100 - rank
			default:
				s = 50 + rank
			}
		}
		out[n], score[n] = card, s
		for j := n; j > 0 && score[j] > score[j-1]; j-- {
			score[j], score[j-1] = score[j-1], score[j]
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return n
}
