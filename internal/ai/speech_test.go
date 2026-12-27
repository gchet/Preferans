package ai

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSpeechURLDerivesGeminiEndpoint(t *testing.T) {
	cases := []struct{ url, model, want string }{
		{"https://generativelanguage.googleapis.com/v1beta/openai/chat/completions", "gemini-2.5-flash-preview-tts", "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash-preview-tts:generateContent"},
		{"https://example.test/v1beta/openai", "tts-1", "https://example.test/v1beta/models/tts-1:generateContent"},
		{"https://example.test/", "tts-1", "https://example.test/v1beta/models/tts-1:generateContent"},
	}
	for _, c := range cases {
		got, err := SpeechURL(c.url, c.model)
		if err != nil || got != c.want {
			t.Fatalf("%s -> %s (%v), want %s", c.url, got, err, c.want)
		}
	}
	for _, bad := range []string{"http://example.test/v1beta", "https://example.test/v1beta?x=1", "https://user@example.test/v1beta"} {
		if _, err := SpeechURL(bad, "tts-1"); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if _, err := SpeechURL("https://example.test/v1beta", "../bad"); err == nil {
		t.Fatal("accepted invalid tts model")
	}
}

func TestModelVoiceValidation(t *testing.T) {
	base := Model{ID: "m", Alias: "Gemini", URL: "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions", Model: "gemini-2.5-flash", MaxTokens: 500, ConversationOnly: true, TTSModel: "gemini-2.5-flash-preview-tts", VoiceName: "Kore"}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid conversation model rejected: %v", err)
	}
	bad := base
	bad.TTSModel = "bad/model"
	if err := bad.Validate(); err == nil {
		t.Fatal("invalid TTS model accepted")
	}
	bad = base
	bad.VoiceName = "<script>"
	if err := bad.Validate(); err == nil {
		t.Fatal("invalid voice accepted")
	}
}

func TestLineNormalizesSingleRemark(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key" {
			t.Error("missing authorization")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["max_tokens"] != float64(160) || body["model"] != "gemini-2.5-flash" {
			t.Errorf("unexpected payload: %v", body)
		}
		answer(w, "  «Хорошая заявка!\n Так держать»  ", "stop")
	}))
	defer srv.Close()
	m := Model{URL: srv.URL, Model: "gemini-2.5-flash", MaxTokens: 500, Temperature: 0.8, ConversationOnly: true}
	line, err := (Client{HTTP: srv.Client()}).Line(context.Background(), m, "key", "system", map[string]string{"kind": "deal-start"})
	if err != nil {
		t.Fatal(err)
	}
	if line != "Хорошая заявка! Так держать" {
		t.Fatalf("unexpected line %q", line)
	}
}

func TestSpeechBuildsWAVFromGeminiResponse(t *testing.T) {
	pcm := []byte{1, 2, 3, 4, 250, 251, 252, 253}
	var gotAuth, gotPath string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("x-goog-api-key")
		gotPath = r.URL.Path
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		rawContents, _ := json.Marshal(body["contents"])
		if strings.Contains(string(rawContents), "Read aloud") || !strings.Contains(string(rawContents), `"text":"Привет за столом"`) {
			t.Errorf("unexpected TTS prompt: %s", rawContents)
		}
		gen, _ := body["generationConfig"].(map[string]any)
		if modes, _ := gen["responseModalities"].([]any); len(modes) != 1 || modes[0] != "AUDIO" {
			t.Errorf("responseModalities: %v", gen["responseModalities"])
		}
		raw, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"inlineData": map[string]string{"mimeType": "audio/L16;codec=pcm;rate=24000", "data": base64.StdEncoding.EncodeToString(pcm)}}}}}}})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}))
	defer srv.Close()
	m := Model{URL: srv.URL + "/v1beta/openai/chat/completions", Model: "gemini-2.5-flash", TTSModel: "gemini-2.5-flash-preview-tts", VoiceName: "Puck", MaxTokens: 500}
	wav, err := (Client{HTTP: srv.Client()}).Speech(context.Background(), m, "secret-key", "Привет за столом")
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "secret-key" || !strings.HasSuffix(gotPath, "/v1beta/models/gemini-2.5-flash-preview-tts:generateContent") {
		t.Fatalf("unexpected request %q %q", gotAuth, gotPath)
	}
	if string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" || len(wav) != 44+len(pcm) {
		t.Fatalf("bad wav header/len %d", len(wav))
	}
	if binary.LittleEndian.Uint32(wav[24:28]) != 24000 || binary.LittleEndian.Uint16(wav[22:24]) != 1 || binary.LittleEndian.Uint32(wav[40:44]) != uint32(len(pcm)) {
		t.Fatal("unexpected wav parameters")
	}
	if string(wav[44:]) != string(pcm) {
		t.Fatal("PCM payload changed")
	}
}

func TestSpeechAcceptsWAVResponse(t *testing.T) {
	clip := append(wavHeader(4, 24000), 1, 2, 3, 4)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"inlineData": map[string]string{"mimeType": "audio/wav", "data": base64.StdEncoding.EncodeToString(clip)}}}}}}})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}))
	defer srv.Close()
	m := Model{URL: srv.URL + "/v1beta/openai/chat/completions", TTSModel: "gemini-3.8-flash-lite-tts", VoiceName: "Kore"}
	wav, err := (Client{HTTP: srv.Client()}).Speech(context.Background(), m, "key", "Привет")
	if err != nil {
		t.Fatal(err)
	}
	if string(wav) != string(clip) {
		t.Fatalf("WAV response changed: %d bytes", len(wav))
	}
}

func TestRemarkSendsAudioToGeminiAndSkipsThought(t *testing.T) {
	wav := append(wavHeader(8, 16000), 1, 2, 3, 4, 5, 6, 7, 8)
	var gotKey, gotPath string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-goog-api-key")
		gotPath = r.URL.Path
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		raw, _ := json.Marshal(body)
		if !strings.Contains(string(raw), `"mimeType":"audio/wav"`) || !strings.Contains(string(raw), base64.StdEncoding.EncodeToString(wav)) {
			t.Errorf("audio not sent: %s", raw)
		}
		if !strings.Contains(string(raw), `"systemInstruction"`) || !strings.Contains(string(raw), `player-remark`) {
			t.Errorf("system/event missing: %s", raw)
		}
		resp, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{
			map[string]any{"text": "thinking", "thought": true},
			map[string]any{"text": "Ого, "},
			map[string]any{"text": "дело!"},
		}}}}})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
	defer srv.Close()
	m := Model{URL: srv.URL + "/v1beta/openai/chat/completions", Model: "gemini-3.5-flash-lite", MaxTokens: 500, Temperature: 0.8, ConversationOnly: true}
	line, err := (Client{HTTP: srv.Client()}).Remark(context.Background(), m, "key", "system", map[string]string{"kind": "player-remark"}, wav)
	if err != nil {
		t.Fatal(err)
	}
	if line.Line != "Ого, дело!" {
		t.Fatalf("unexpected remark %q", line)
	}
	if gotKey != "key" || !strings.HasSuffix(gotPath, "/v1beta/models/gemini-3.5-flash-lite:generateContent") {
		t.Fatalf("unexpected request %q %q", gotKey, gotPath)
	}
}

func TestRemarkSkipAndValidation(t *testing.T) {
	wav := append(wavHeader(4, 16000), 1, 2, 3, 4)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]string{"text": "SKIP"}}}}}})
		_, _ = w.Write(resp)
	}))
	defer srv.Close()
	m := Model{URL: srv.URL + "/v1beta/openai/chat/completions", Model: "gemini-3.5-flash-lite", MaxTokens: 100}
	line, err := (Client{HTTP: srv.Client()}).Remark(context.Background(), m, "key", "system", map[string]string{"kind": "player-remark"}, wav)
	if err != nil || line.Line != "" {
		t.Fatalf("SKIP -> %q, %v", line, err)
	}
	if _, err := (Client{HTTP: srv.Client()}).Remark(context.Background(), m, "key", "system", nil, []byte("not wav")); err == nil {
		t.Fatal("invalid audio accepted")
	}
}

func TestSpeechRejectsBadResponse(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("x") {
		default:
			http.Error(w, "denied", http.StatusForbidden)
		}
	}))
	defer srv.Close()
	m := Model{URL: srv.URL, TTSModel: "tts"}
	if _, err := (Client{HTTP: srv.Client()}).Speech(context.Background(), m, "k", "text"); err == nil {
		t.Fatal("HTTP error accepted")
	}
	if _, err := (Client{HTTP: srv.Client()}).Speech(context.Background(), m, "k", ""); err == nil {
		t.Fatal("empty text accepted")
	}
	if _, err := (Client{HTTP: srv.Client()}).Speech(context.Background(), m, "k", strings.Repeat("а", 301)); err == nil {
		t.Fatal("long text accepted")
	}
}

func TestParseRemark(t *testing.T) {
	for text, want := range map[string]RemarkReply{
		"A|Кто это сказал?|WHO":   {Kind: "A", Heard: "Кто это сказал?", Line: "WHO"},
		"N|кашель|Будь здоров!":   {Kind: "N", Heard: "кашель", Line: "Будь здоров!"},
		"T|телевизор|SKIP":        {Kind: "T", Heard: "телевизор"},
		"SKIP.":                   {Kind: "T"},
		"Просто реплика без типа": {Kind: "T", Line: "Просто реплика без типа"},
	} {
		if got := ParseRemark(text); got != want {
			t.Errorf("%q: %+v", text, got)
		}
	}
}
