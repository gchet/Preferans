package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"preferans/internal/ai"
)

type voiceListSpeech map[string]string

func (s voiceListSpeech) HasVoice(language string) bool { _, ok := s[language]; return ok }
func (s voiceListSpeech) Voices(language string) string { return s[language] }
func (s voiceListSpeech) Synthesize(string, string, string, int) ([]byte, error) {
	return append([]byte("RIFF"), make([]byte, 60)...), nil
}

type recordingSpeech struct {
	mu       sync.Mutex
	voices   map[string]string
	language string
	voice    string
	variant  int
}

func (s *recordingSpeech) HasVoice(language string) bool { _, ok := s.voices[language]; return ok }
func (s *recordingSpeech) Voices(language string) string { return s.voices[language] }
func (s *recordingSpeech) Synthesize(_ string, language, voice string, variant int) ([]byte, error) {
	s.mu.Lock()
	s.language, s.voice, s.variant = language, voice, variant
	s.mu.Unlock()
	return append([]byte("RIFF"), make([]byte, 60)...), nil
}

func TestAIVoiceOptionsFollowLanguage(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	a.SetSystemSpeech(voiceListSpeech{
		"ru": "ru-1\tИрина\nru-2\tПавел\nru-2\tПовтор\n",
		"en": "en-1\tDavid\n",
	})
	a.mu.Lock()
	a.appearance.Language = "en"
	a.mu.Unlock()
	got := a.AIVoiceOptions()
	if got.Language != "en" || !got.System || len(got.Voices) != 1 || got.Voices[0] != (AIVoiceOption{ID: "en-1", Name: "David"}) {
		t.Fatalf("en voice options: %+v", got)
	}
	// Ukrainian falls back to the Russian speech language and voices.
	a.mu.Lock()
	a.appearance.Language = "uk"
	a.mu.Unlock()
	got = a.AIVoiceOptions()
	if got.Language != "ru" || !got.System || len(got.Voices) != 2 || got.Voices[1].ID != "ru-2" {
		t.Fatalf("uk fallback voice options: %+v", got)
	}
	a.SetSystemSpeech(voiceListSpeech{"en": "en-1\tDavid\n"})
	got = a.AIVoiceOptions()
	if got.Language != "uk" || got.System || len(got.Voices) != 0 {
		t.Fatalf("missing voice options: %+v", got)
	}
	a.SetSystemSpeech(nil)
	got = a.AIVoiceOptions()
	if got.System || len(got.Voices) != 0 || got.Voices == nil {
		t.Fatalf("no synthesizer voice options: %+v", got)
	}
	if rpc, err := a.RPC(Request{Action: "ai-voices"}); err != nil {
		t.Fatalf("ai-voices RPC: %v", err)
	} else if options, ok := rpc.(AIVoiceOptions); !ok || options.Language != "uk" {
		t.Fatalf("ai-voices RPC result: %#v", rpc)
	}
}

func TestBotProfilesRenameAndVoice(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	a.SetSecretCipher(testAICipher{})
	key, err := a.SaveAIKey("", "Groq", "secret")
	if err != nil {
		t.Fatal(err)
	}
	model := ai.Model{ID: "m1", Alias: "qwen", Provider: "Groq", URL: "https://api.groq.com/openai/v1/chat/completions", Model: "test", KeyID: key, MaxTokens: 500}
	settings := AISettings{
		Conversation:   true,
		Models:         []ai.Model{model},
		TimeoutSeconds: 10,
		Bots:           []BotProfile{{Name: " Аня ", Voice: " voice-1 "}, {}, {Name: "Вика", Voice: "voice-3"}},
	}
	if err := a.SaveAISettings(settings); err != nil {
		t.Fatal(err)
	}
	got := a.AISettings()
	if len(got.Bots) != 3 || got.Bots[0].Name != "Аня" || got.Bots[0].Voice != "voice-1" || got.Bots[1].Name != "" || got.Bots[2].Voice != "voice-3" {
		t.Fatalf("normalized bot profiles: %+v", got.Bots)
	}
	if err := a.Create(4, 30, "Host", true); err != nil {
		t.Fatal(err)
	}
	view := a.Status().View
	if view.Players[1].Name != "Аня" || view.Players[2].Name != "Бот 2" || view.Players[3].Name != "Вика" {
		t.Fatalf("custom bot names in a new table: %+v", view.Players)
	}
	if err := a.AssignBot(1, "m1"); err != nil {
		t.Fatal(err)
	}
	if err := a.AssignBot(2, "m1"); err != nil {
		t.Fatal(err)
	}
	view = a.Status().View
	if view.Players[1].Name != "Аня qwen" || view.Players[2].Name != "Бот 2 qwen" {
		t.Fatalf("model alias suffix after custom names: %+v", view.Players)
	}
	a.mu.Lock()
	firstVoice, secondVoice, thirdVoice := a.botVoiceLocked(1), a.botVoiceLocked(2), a.botVoiceLocked(3)
	spoken := a.spokenNameLocked("Аня qwen")
	numberSpoken := a.spokenNameLocked("Бот 2 qwen")
	a.mu.Unlock()
	if firstVoice != "voice-1" || secondVoice != "" || thirdVoice != "voice-3" || spoken != "Аня" || numberSpoken != "Бот 2" {
		t.Fatalf("voices=%q/%q/%q spoken=%q number=%q", firstVoice, secondVoice, thirdVoice, spoken, numberSpoken)
	}

	// Renaming bots updates the current table at once.
	if err := a.SaveAISettings(AISettings{
		Conversation:   true,
		Models:         []ai.Model{model},
		TimeoutSeconds: 10,
		Bots:           []BotProfile{{Name: "Оля", Voice: "voice-2"}, {Name: "Петя"}, {Name: "Вика"}},
	}); err != nil {
		t.Fatal(err)
	}
	view = a.Status().View
	if view.Players[1].Name != "Оля qwen" || view.Players[2].Name != "Петя qwen" || view.Players[3].Name != "Вика" {
		t.Fatalf("renamed bots in the current table: %+v", view.Players)
	}
	if err := a.SaveAISettings(AISettings{TimeoutSeconds: 10, Bots: []BotProfile{{Name: strings.Repeat("я", 25)}}}); err == nil || !strings.Contains(err.Error(), "24") {
		t.Fatalf("long bot name accepted: %v", err)
	}
	if err := a.SaveAISettings(AISettings{TimeoutSeconds: 10, Bots: []BotProfile{{Voice: "bad\tvoice"}}}); err == nil {
		t.Fatal("broken voice id accepted")
	}
	if err := a.SaveAISettings(AISettings{TimeoutSeconds: 10}); err != nil {
		t.Fatal(err)
	}
	if got := a.AISettings(); got.Bots[0].Name != "Оля" || got.Bots[1].Name != "Петя" {
		t.Fatalf("settings without bots erased stored profiles: %+v", got.Bots)
	}
}

func TestBotProfilesPersistAndVoiceSpeech(t *testing.T) {
	dir := t.TempDir()
	a := New(dir)
	defer a.Close()
	a.SetSecretCipher(testAICipher{})
	model := ai.Model{ID: "talk", Alias: "Talk", Provider: "Local", URL: "https://example.test/v1beta/openai/chat/completions", Model: "m", MaxTokens: 100, ConversationOnly: true}
	if err := a.SaveAISettings(AISettings{
		Conversation:   true,
		Models:         []ai.Model{model},
		TimeoutSeconds: 5,
		Bots:           []BotProfile{{Name: "Аня", Voice: "v2"}, {Name: "Боря", Voice: "v3"}, {Name: "Вика", Voice: "v1"}},
	}); err != nil {
		t.Fatal(err)
	}
	rec := &recordingSpeech{voices: map[string]string{"ru": "v1\tИрина\nv2\tПавел\nv3\tАлёна\n"}}
	a.SetSystemSpeech(rec)
	a.mu.Lock()
	a.appearance.Language = "ru"
	a.mu.Unlock()
	if err := a.Create(4, 30, "Host", true); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	table := a.saved.State.ID
	a.mu.Unlock()
	req := &conversationRequest{
		table: table, seat: 2, language: "ru", system: true, timeout: 5 * time.Second,
		banked: "Хорошая заявка.", event: ConversationEvent{Kind: "lead_diamonds", Speaker: "Боря"}, started: time.Now(),
	}
	req.cancel = func() {}
	a.mu.Lock()
	a.ai.convPending = req
	a.mu.Unlock()
	a.speakConversation(context.Background(), req, model, "", ai.Client{})
	rec.mu.Lock()
	language, voice, variant := rec.language, rec.voice, rec.variant
	rec.mu.Unlock()
	if language != "ru" || voice != "v3" || variant != 2 {
		t.Fatalf("system speech got language=%q voice=%q variant=%d", language, voice, variant)
	}
	poll, err := a.PollAIVoice("", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(poll.Events) != 1 || poll.Events[0].Voice.Seat != 2 || poll.Events[0].Voice.Name != "Боря" || string(poll.Events[0].Voice.WAV[:4]) != "RIFF" {
		t.Fatalf("voiced remark: %+v", poll.Events)
	}

	b := New(dir)
	defer b.Close()
	if got := b.AISettings().Bots; len(got) != 3 || got[0].Name != "Аня" || got[0].Voice != "v2" || got[2].Voice != "v1" {
		t.Fatalf("reloaded bot profiles: %+v", got)
	}
}
