package game

// The hand evaluator: a small neural network that replaces handTricks where the bot needs an
// estimate of how many tricks a ten-card hand takes as declarer in a trump.
//
// It is trained in research/hand-eval/train.py on deals solved exactly (botlab gen): the label
// is the double-dummy result of the hand under each trump, so the network learns the
// expectation over the hands it cannot see, which is what bidding needs. The network is two
// hidden layers of ELU units over an explicit feature set; the weights are exported to
// eval10.bin and embedded, so the bot stays pure Go with no dependencies.
//
// eval10 is a laboratory tool until a measurement says it beats the heuristic: nothing calls it
// yet.

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
	"sync"
)

//go:embed eval10.bin
var eval10Blob []byte

// eval10Features is the input vector. The layout must match research/hand-eval/train.py:
// card bits, a trump one-hot, eight numbers per suit, and handTricks as the estimate to correct.
const eval10FeatureCount = 70

type eval10Layer struct {
	in, out int
	w       []float32 // out rows of in weights, row-major
	b       []float32
}

type eval10Net struct {
	width, depth int
	trained      bool // false for the placeholder weights, which order nothing
	layers       []eval10Layer
}

var (
	eval10Once sync.Once
	eval10NetV *eval10Net
	eval10Err  error
)

// eval10 returns the embedded network, loading it on first use.
func eval10() (*eval10Net, error) {
	eval10Once.Do(func() { eval10NetV, eval10Err = loadEval10(eval10Blob) })
	return eval10NetV, eval10Err
}

// loadEval10 parses the exported weights. The blob is produced by the training script and
// never written at run time, so a malformed one is a build mistake.
func loadEval10(blob []byte) (*eval10Net, error) {
	if len(blob) < 8 || string(blob[:3]) != "E10" {
		return nil, fmt.Errorf("eval10: bad magic")
	}
	width, depth, features := int(blob[4]), int(blob[5]), int(blob[6])
	if features != eval10FeatureCount {
		return nil, fmt.Errorf("eval10: %d features, want %d", features, eval10FeatureCount)
	}
	net := &eval10Net{width: width, depth: depth, trained: blob[7] == 1}
	at, in := 8, eval10FeatureCount
	for i := 0; i < depth+1; i++ {
		if at+4 > len(blob) {
			return nil, fmt.Errorf("eval10: truncated at layer %d", i)
		}
		out, gotIn := int(binary.LittleEndian.Uint16(blob[at:])), int(binary.LittleEndian.Uint16(blob[at+2:]))
		at += 4
		if gotIn != in {
			return nil, fmt.Errorf("eval10: layer %d takes %d inputs, want %d", i, gotIn, in)
		}
		size := out * in * 4
		if at+size+out*4 > len(blob) {
			return nil, fmt.Errorf("eval10: truncated weights of layer %d", i)
		}
		layer := eval10Layer{in: in, out: out, w: make([]float32, out*in), b: make([]float32, out)}
		for j := range layer.w {
			layer.w[j] = math.Float32frombits(binary.LittleEndian.Uint32(blob[at+4*j:]))
		}
		at += size
		for j := range layer.b {
			layer.b[j] = math.Float32frombits(binary.LittleEndian.Uint32(blob[at+4*j:]))
		}
		at += out * 4
		net.layers = append(net.layers, layer)
		in = out
	}
	return net, nil
}

// predict is one forward pass: ELU after every hidden layer, none after the last.
func (n *eval10Net) predict(f *[eval10FeatureCount]float32) float32 {
	act := f[:]
	for i, layer := range n.layers {
		out := make([]float32, layer.out)
		for j := 0; j < layer.out; j++ {
			sum := layer.b[j]
			row := layer.w[j*layer.in : (j+1)*layer.in]
			for k, x := range act {
				sum += row[k] * x
			}
			if i < len(n.layers)-1 && sum < 0 {
				sum = float32(math.Exp(float64(sum)) - 1)
			}
			out[j] = sum
		}
		act = out
	}
	return act[0]
}

// eval10Features fills the input vector of a hand in a trump (index 4 is no-trump).
func eval10Features(hand []Card, trump int) [eval10FeatureCount]float32 {
	var f [eval10FeatureCount]float32
	for _, card := range hand {
		if card < 32 {
			f[card] = 1
		}
	}
	f[32+trump] = 1
	var masks, lengths [4]int
	for _, card := range hand {
		masks[card.Suit()] |= 1 << card.Rank()
		lengths[card.Suit()]++
	}
	at := 37
	for suit := 0; suit < 4; suit++ {
		top := 0
		for rank := 7; rank >= 0; rank-- {
			if masks[suit]&(1<<rank) == 0 {
				break
			}
			top++
		}
		f[at+0] = float32(lengths[suit]) / 8
		f[at+1] = float32(top) / 8
		f[at+2] = boolFeature(masks[suit]&0x80 != 0)
		f[at+3] = boolFeature(masks[suit]&0x40 != 0)
		f[at+4] = boolFeature(masks[suit]&0x20 != 0)
		f[at+5] = boolFeature(lengths[suit] == 0)
		f[at+6] = boolFeature(lengths[suit] == 1)
		f[at+7] = boolFeature(lengths[suit] == 2)
		at += 8
	}
	f[69] = float32(handTricks(hand, trump)) / 10
	return f
}

func boolFeature(ok bool) float32 {
	if ok {
		return 1
	}
	return 0
}

// eval10Tricks is the network's estimate of the tricks the hand takes as declarer in the trump,
// in the units of handTricks. The bool is false if the weights are unusable.
func eval10Tricks(hand []Card, trump int) (float64, bool) {
	net, err := eval10()
	if err != nil {
		return 0, false
	}
	f := eval10Features(hand, trump)
	return float64(net.predict(&f)), true
}