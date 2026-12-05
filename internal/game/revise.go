package game

// canRevise reports whether the declarer may still change the declaration:
// the discard and the contract are chosen, but neither defender has answered.
func (s *State) canRevise(seat int) bool {
	if s.Stage != "defend" || seat != s.Declarer || s.Contract == nil || s.Bid == nil || s.Contract.NoTalon || s.Contract.Misere {
		return false
	}
	if len(s.Discard) != 2 || len(s.Defenders) != 2 || len(s.Defence) != len(s.Players) || s.Turn != s.Defenders[0] {
		return false
	}
	for _, p := range s.Defenders {
		if s.Defence[p] != 0 {
			return false
		}
	}
	return true
}

// reviseDeclaration returns the state to the discard stage: the discarded cards
// go back to the declarer's hand, the contract is withdrawn and the move
// returns to the declarer.
func (s *State) reviseDeclaration() {
	s.Hands[s.Declarer] = append(s.Hands[s.Declarer], s.Discard...)
	sortHand(s.Hands[s.Declarer])
	s.Discard = nil
	s.Contract = nil
	s.Defenders = nil
	s.Defence = nil
	s.Stage = "discard"
	s.Turn = s.Declarer
}
