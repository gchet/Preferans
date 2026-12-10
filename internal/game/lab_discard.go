package game

import "context"

// LabDiscardOption is a discard with the final contract, valued by the bot's own simulation.
type LabDiscardOption struct {
	Cards    [2]Card
	Contract Contract
	Value    float64
}

// LabDiscardOptions ranks the declarer's discards by simulation with the given options (the
// top best, with their simulated values). seed is the seed the bot's own discard decision
// uses, so that the first option is the bot's choice.
func LabDiscardOptions(v View, seed int64, opt LabSim, top int) []LabDiscardOption {
	ranking, ok := simDiscardRanking(context.Background(), &opt, v, seed)
	if !ok {
		return nil
	}
	var out []LabDiscardOption
	for i, r := range ranking {
		if i >= top {
			break
		}
		out = append(out, LabDiscardOption{Cards: [2]Card{v.Hand[r.I], v.Hand[r.J]}, Contract: r.Contract, Value: r.Value})
	}
	return out
}

// LabForceDiscard is a hook that declares the given discard and contract.
func LabForceDiscard(o LabDiscardOption) LabHook {
	return func(c LabContext) (Command, bool) {
		if c.View.Stage != "discard" {
			return Command{}, false
		}
		contract := o.Contract
		return Command{Action: "declare", Contract: &contract, Cards: []Card{o.Cards[0], o.Cards[1]}}, true
	}
}
