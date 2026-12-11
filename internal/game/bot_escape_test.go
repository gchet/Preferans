package game

import "testing"

func TestSimEscapePoints(t *testing.T) {
	cases := []struct {
		level, players int
		want           float64
	}{
		{6, 4, -9},
		{7, 4, -18},
		{6, 3, -8},
		{7, 3, -16},
		{8, 4, 0},
		{10, 4, 0},
	}
	for _, c := range cases {
		if got := simEscapePoints(c.level, c.players); got != c.want {
			t.Errorf("simEscapePoints(%d, %d) = %v, want %v", c.level, c.players, got, c.want)
		}
	}
}
