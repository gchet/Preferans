//go:build windows

package sysspeech

import (
	"strings"
	"testing"
	"time"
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

func TestIsRHVoiceToken(t *testing.T) {
	if !isRHVoiceToken(`HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Speech\Voices\TokenEnums\RHVoice\Irina`) {
		t.Fatal("RHVoice token id not recognized")
	}
	if !isRHVoiceToken(`HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Speech\Voices\tokenenums\rhvoice\aleksandr`) {
		t.Fatal("RHVoice token id recognition is case-sensitive")
	}
	if isRHVoiceToken(`HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Speech_OneCore\Voices\Tokens\MSTTS_V110_ruRU_IrinaM`) {
		t.Fatal("system token mistaken for RHVoice")
	}
}

func TestRHVoiceVoicesWhenInstalled(t *testing.T) {
	s := New()
	withRH := s.Voices("ru")
	if withRH == "" {
		t.Skip("no Russian system voices")
	}
	hasRHVoice := false
	for _, line := range strings.Split(withRH, "\n") {
		id, _, _ := strings.Cut(line, "\t")
		if isRHVoiceToken(id) {
			hasRHVoice = true
		}
	}
	if !hasRHVoice {
		t.Skip("RHVoice has no Russian voices")
	}
	for _, line := range strings.Split(withRH, "\n") {
		id, _, _ := strings.Cut(line, "\t")
		if id != "" && !isRHVoiceToken(id) {
			t.Fatalf("enabled RHVoice returned a non-RHVoice token: %q", id)
		}
	}
	// Enabled mode must synthesize with the selected RHVoice voice.
	first, _, _ := strings.Cut(strings.SplitN(withRH, "\n", 2)[0], "\t")
	wav, err := s.Synthesize("Привет за столом.", "ru", first, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(wav) < 10_000 || string(wav[:4]) != "RIFF" {
		t.Fatalf("bad RHVoice WAV of %d bytes", len(wav))
	}
	s.SetRHVoice(false)
	if s.Voices("ru") == "" {
		t.Fatal("disabled RHVoice left no Russian voice")
	}
}

// The setting is switched while the application holds its own lock, so it must
// not wait for a synthesis in progress.
func TestSetRHVoiceDoesNotWaitForSynthesis(t *testing.T) {
	s := New()
	s.mu.Lock() // as during Synthesize
	done := make(chan struct{})
	go func() {
		s.SetRHVoice(false)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("SetRHVoice waited for the synthesizer lock")
	}
	s.mu.Unlock()
	s.lock()
	defer s.mu.Unlock()
	if s.rhVoice {
		t.Fatal("the new setting was not applied")
	}
}
