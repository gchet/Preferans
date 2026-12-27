//go:build windows

package sysspeech

import "testing"

// Uses the installed voices and writes to a file only: nothing is heard.
func TestSynthesize(t *testing.T) {
	s := New()
	if !s.HasVoice("en") {
		t.Skip("no English system voice")
	}
	for variant := range 3 {
		wav, err := s.Synthesize("Cards are out, let's see <what> we have.", "en", variant)
		if err != nil {
			t.Fatal(err)
		}
		if len(wav) < 10_000 || string(wav[:4]) != "RIFF" {
			t.Fatalf("variant %d: bad WAV of %d bytes", variant, len(wav))
		}
	}
	t.Logf("ru=%v uk=%v", s.HasVoice("ru"), s.HasVoice("uk"))
}
