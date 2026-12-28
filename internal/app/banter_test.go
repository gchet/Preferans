package app

import (
	"strings"
	"testing"

	"preferans/config"
	"preferans/internal/ai"
	"preferans/internal/game"
)

func banterState(stage string) *game.State {
	return &game.State{Stage: stage, Declarer: -1, Players: []game.Player{{Name: "Host"}, {Name: "A", Bot: true}, {Name: "B", Bot: true}}, Taken: []int{0, 0, 0}}
}

func TestDetectBanter(t *testing.T) {
	check := func(name string, prev, next *game.State, kind string, intensity int) {
		t.Helper()
		b, ok := detectBanter(prev, next, "")
		if ok != (kind != "") || b.Kind != kind || b.Intensity != intensity {
			t.Errorf("%s: got %q/%d (%v), want %q/%d", name, b.Kind, b.Intensity, ok, kind, intensity)
		}
	}
	raspasy := func(taken int) *game.State {
		s := banterState("trick")
		s.AllPass, s.Taken[0] = true, taken
		return s
	}
	check("four tricks are normal", raspasy(3), raspasy(4), "", 0)
	check("fifth", raspasy(4), raspasy(5), "take1", 1)
	check("sixth", raspasy(5), raspasy(6), "take2", 2)
	check("eighth", raspasy(7), raspasy(8), "take3", 3)

	lead := banterState("play")
	lead.Trick = []game.Play{{Seat: 0, Card: game.Card(16)}}
	check("diamond lead", banterState("play"), lead, "lead_diamonds", 0)

	end := func(level, taken int, misere bool) *game.State {
		s := banterState("round")
		s.Declarer, s.TrickNo = 0, 10
		s.Contract = &game.Contract{Level: level, Misere: misere}
		s.Taken[0] = taken
		return s
	}
	check("made", banterState("trick"), end(6, 6, false), "made", 0)
	check("down two", banterState("trick"), end(7, 5, false), "set", 2)
	check("misere made", banterState("trick"), end(0, 0, true), "misere_made", 2)
	check("misere caught", banterState("trick"), end(0, 2, true), "misere_caught", 3)
}

// Every situation has lines in every language, and no line keeps a placeholder.
func TestBanterBank(t *testing.T) {
	keys := config.BanterKeys("ru")
	for _, language := range []string{"ru", "uk", "en"} {
		if got := len(config.BanterKeys(language)); got != len(keys) {
			t.Errorf("%s: %d keys, ru has %d", language, got, len(keys))
		}
		for _, key := range keys {
			lines := config.Banter(language, key)
			if len(lines) == 0 {
				t.Errorf("%s/%s is empty", language, key)
			}
			for _, line := range lines {
				if out := fillBanter(line, language, "Вася", 2); strings.ContainsAny(out, "{}") || len([]rune(out)) > 140 {
					t.Errorf("%s/%s: %q", language, key, out)
				}
			}
		}
	}
}

func TestBanterDoesNotRepeat(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	a.mu.Lock()
	defer a.mu.Unlock()
	total := len(config.Banter("ru", "lead_diamonds"))
	seen := map[string]bool{}
	for range total {
		seen[a.banterLineLocked("ru", "lead_diamonds", "", 0)] = true
	}
	if len(seen) != total {
		t.Fatalf("%d different lines of %d", len(seen), total)
	}
}

type fakeSpeech map[string]bool

func (f fakeSpeech) HasVoice(language string) bool { return f[language] }
func (f fakeSpeech) Voices(language string) string {
	if !f[language] {
		return ""
	}
	return language + "-voice\tVoice"
}
func (f fakeSpeech) Synthesize(string, string, string, int) ([]byte, error) {
	return append([]byte("RIFF"), make([]byte, 60)...), nil
}

func TestVoiceLanguage(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range []struct {
		ui     string
		voices fakeSpeech
		want   string
		system bool
	}{
		{"uk", fakeSpeech{"uk": true, "ru": true}, "uk", true},
		{"uk", fakeSpeech{"ru": true}, "ru", true},
		{"uk", fakeSpeech{"en": true}, "uk", false},
		{"ru", fakeSpeech{"ru": true}, "ru", true},
		{"en", fakeSpeech{"ru": true}, "en", false},
	} {
		a.appearance.Language, a.speech = c.ui, c.voices
		if got, system := a.voiceLanguageLocked(); got != c.want || system != c.system {
			t.Errorf("%s %v: %s %v", c.ui, c.voices, got, system)
		}
	}
}

func TestWhoSaidThat(t *testing.T) {
	for line, want := range map[string]bool{"WHO": true, "who.": true, "«WHO»": true, "Who knows?": false, "": false} {
		if asksWho(line) != want {
			t.Errorf("asksWho(%q) = %v", line, !want)
		}
	}
	if got := spokenName("Бот 2 Gemini"); got != "Бот 2" {
		t.Errorf("spoken name %q", got)
	}
	a := New(t.TempDir())
	defer a.Close()
	a.mu.Lock()
	defer a.mu.Unlock()
	last := 2
	a.saved.State, a.ai.lastSpeaker = banterState("play"), &last
	a.saved.State.Players[2].Name = "Бот 2 Gemini"
	req := &conversationRequest{seat: 1, language: "ru"}
	if text := a.introduceLocked(req); req.seat != 2 || !strings.Contains(text, "Бот 2") || strings.Contains(text, "Gemini") {
		t.Errorf("seat %d: %q", req.seat, text)
	}
}

func TestAnswerHeard(t *testing.T) {
	for _, c := range []struct {
		kind, mode string
		roll       float64
		want       bool
	}{
		{"A", "rare", 0.9, true}, {"A", "addressed", 0.9, true},
		{"T", "", 0.9, true}, {"T", "addressed", 0, false}, {"T", "rare", 0.2, true}, {"T", "rare", 0.5, false},
		{"N", "", 0.2, true}, {"N", "", 0.5, false}, {"N", "rare", 0, false},
	} {
		if got := answerHeard(c.kind, c.mode, c.roll); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestModelRepeatIsDropped(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	a.mu.Lock()
	defer a.mu.Unlock()
	req := &conversationRequest{}
	reply := ai.RemarkReply{Kind: ai.HeardAddressed, Line: "Прикуп в горле застрял."}
	if a.judgeRemarkLocked(req, reply) == "" {
		t.Fatal("first time")
	}
	a.rememberBanterLocked(reply.Line)
	reply.Line = "прикуп в горле застрял!"
	if got := a.judgeRemarkLocked(req, reply); got != "" {
		t.Fatalf("repeated: %q", got)
	}
}
