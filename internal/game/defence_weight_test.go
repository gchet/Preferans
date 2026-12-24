package game

import "testing"

// A defender who whisted is likelier to hold a strong hand than a weak one, one who passed the
// other way round; without a sigma the defenders' hands are not weighed at all.
func TestDefenceWeightFollowsTheWhist(t *testing.T) {
	strong := simMask([]Card{7, 15, 23, 31, 6, 14, 22, 30, 5, 13})
	weak := simMask([]Card{0, 1, 2, 3, 8, 9, 10, 11, 16, 17})
	d := &searchSampler{me: 0, defence: []int{0, 2, 1}}
	d.base.declarer = 0
	d.base.contract = Contract{Level: 6, Suit: 0}
	d.capacity[1], d.capacity[2] = 10, 10
	weigh := func(one, two uint32, opt SearchOptions) float64 {
		var allocated [6]uint32
		allocated[1], allocated[2] = one, two
		return d.defenceWeight(allocated, opt)
	}
	opt := SearchOptions{DefenceSigma: 1}
	if fits, against := weigh(strong, weak, opt), weigh(weak, strong, opt); !(fits > against) {
		t.Fatalf("strong whister and weak passer weigh %v, the other way round %v", fits, against)
	}
	if got := weigh(strong, weak, SearchOptions{}); got != 1 {
		t.Fatalf("weight without a sigma = %v, want 1", got)
	}
}
