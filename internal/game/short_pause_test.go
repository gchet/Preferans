package game

import "testing"

func TestShortPause(t *testing.T) {
	s := testState(t, 3)
	s.Stage = "auction"
	for _, sec := range []int{0, 10} {
		if _, e := Apply(s, Command{ID: ID(), Seat: 1, Revision: s.Revision, Action: "short-pause", PauseSec: sec}, nil); e == nil {
			t.Fatalf("pause of %d s accepted", sec)
		}
	}
	p, e := Apply(s, Command{ID: ID(), Seat: 1, Revision: s.Revision, Action: "short-pause", PauseSec: 4}, nil)
	if e != nil || !p.ManualPaused || p.PausedBy != 1 || p.PauseUntil == 0 || p.PausedAt == 0 {
		t.Fatalf("short pause: %v %+v", e, p)
	}
	if _, e = Apply(p, Command{ID: ID(), Seat: 2, Revision: p.Revision, Action: "short-pause", PauseSec: 4}, nil); e == nil {
		t.Fatal("second pause accepted")
	}
	r, e := Apply(p, Command{ID: ID(), Seat: 1, Revision: p.Revision, Action: "resume-play"}, nil)
	if e != nil || r.ManualPaused || r.PauseUntil != 0 || r.PausedAt != 0 {
		t.Fatalf("resume: %v %+v", e, r)
	}
}