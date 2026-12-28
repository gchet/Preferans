//go:build windows

package sysspeech

import (
	"strings"
	"testing"
)

// Uses the installed voices and writes to a file only: nothing is heard.
func TestSynthesize(t *testing.T) {
	s := New()
	if !s.HasVoice("en") {
		t.Skip("no English system voice")
	}
	voices := s.Voices("en")
	if voices == "" {
		t.Fatal("HasVoice true but Voices is empty")
	}
	first, _, _ := strings.Cut(strings.SplitN(voices, "\n", 2)[0], "\t")
	for variant := range 3 {
		chosen := ""
		if variant == 0 {
			chosen = first
		}
		wav, err := s.Synthesize("Cards are out, let's see <what> we have.", "en", chosen, variant)
		if err != nil {
			t.Fatal(err)
		}
		if len(wav) < 10_000 || string(wav[:4]) != "RIFF" {
			t.Fatalf("variant %d: bad WAV of %d bytes", variant, len(wav))
		}
	}
	t.Logf("en voices:\n%sru=%v uk=%v", voices, s.HasVoice("ru"), s.HasVoice("uk"))
}
