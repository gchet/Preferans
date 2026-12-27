package app

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"preferans/internal/ai"
	"preferans/internal/game"
)

func testRemarkWAV() []byte {
	pcm := make([]byte, 3200)
	for i := range pcm {
		pcm[i] = byte(i)
	}
	wav := make([]byte, 44+len(pcm))
	copy(wav[0:], "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(36+len(pcm)))
	copy(wav[8:], "WAVE")
	copy(wav[12:], "fmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], 16000)
	binary.LittleEndian.PutUint32(wav[28:], 32000)
	binary.LittleEndian.PutUint16(wav[32:], 2)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], uint32(len(pcm)))
	copy(wav[44:], pcm)
	return wav
}

// Реплики людей из голосового чата уходят только ведущему: гость передаёт
// короткий WAV по игровому каналу, ведущий распознаёт его разговорной моделью
// и озвученный ответ получают все. Скрытые карты в запрос не попадают.
func TestAIRemarkHostAndGuest(t *testing.T) {
	wav := testRemarkWAV()
	var mu sync.Mutex
	var remarks, tts, chat int
	var events []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if strings.HasSuffix(r.URL.Path, ":generateContent") {
			if r.Header.Get("x-goog-api-key") != "voice-secret" {
				t.Error("missing key header")
			}
			if strings.Contains(string(body), `"inlineData"`) {
				var payload struct {
					SystemInstruction struct {
						Parts []struct {
							Text string `json:"text"`
						} `json:"parts"`
					} `json:"systemInstruction"`
					Contents []struct {
						Parts []struct {
							Text       string `json:"text"`
							InlineData *struct {
								MimeType string `json:"mimeType"`
								Data     string `json:"data"`
							} `json:"inlineData"`
						} `json:"parts"`
					} `json:"contents"`
				}
				if json.Unmarshal(body, &payload) != nil || len(payload.Contents) != 1 || len(payload.Contents[0].Parts) != 2 {
					t.Errorf("unexpected remark payload: %s", body)
					return
				}
				audioPart := payload.Contents[0].Parts[0].InlineData
				if audioPart == nil || audioPart.MimeType != "audio/wav" || audioPart.Data != base64.StdEncoding.EncodeToString(wav) {
					t.Errorf("bad audio part: %+v", audioPart)
				}
				textPart := payload.Contents[0].Parts[1].Text
				if !strings.Contains(textPart, `"kind":"player-remark"`) || strings.Contains(textPart, "hands") || strings.Contains(textPart, "talon") || strings.Contains(textPart, "discard") {
					t.Errorf("bad remark event: %s", textPart)
				}
				mu.Lock()
				remarks++
				events = append(events, textPart)
				mu.Unlock()
				raw, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{
					map[string]any{"text": "thinking", "thought": true},
					map[string]string{"text": "Ого, "},
					map[string]string{"text": "дело!"},
				}}}}})
				_, _ = w.Write(raw)
				return
			}
			mu.Lock()
			tts++
			mu.Unlock()
			pcm := []byte{0, 1, 2, 3, 4, 5, 6, 7}
			raw, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"inlineData": map[string]string{"mimeType": "audio/L16;codec=pcm;rate=24000", "data": base64.StdEncoding.EncodeToString(pcm)}}}}}}})
			_, _ = w.Write(raw)
			return
		}
		mu.Lock()
		chat++
		mu.Unlock()
		voiceAnswer(w, "не должно вызываться", "stop")
	}))
	defer srv.Close()

	host, guest := New(t.TempDir()), New(t.TempDir())
	defer host.Close()
	defer guest.Close()
	host.SetSecretCipher(testAICipher{})
	key, err := host.SaveAIKey("", "Gemini", "voice-secret")
	if err != nil {
		t.Fatal(err)
	}
	model := ai.Model{
		ID: "gemini-talk", Alias: "Gemini", Provider: "Google AI Studio",
		URL: srv.URL + "/v1beta/openai/chat/completions", Model: "gemini-3.5-flash-lite", KeyID: key,
		MaxTokens: 500, Temperature: 0.8, ConversationOnly: true,
		TTSModel: "gemini-3.8-flash-lite-tts", VoiceName: "Kore",
	}
	if err = host.SaveAISettings(AISettings{Conversation: true, PromptLanguage: "ru", Models: []ai.Model{model}, TimeoutSeconds: 5}); err != nil {
		t.Fatal(err)
	}
	if err = host.Create(3, 30, "Host", false); err != nil {
		t.Fatal(err)
	}
	connect(t, host, guest, 1)
	if _, err = host.FillBots(); err != nil {
		t.Fatal(err)
	}
	if err = host.AssignBot(2, "gemini-talk"); err != nil {
		t.Fatal(err)
	}
	host.ai.client = ai.Client{HTTP: srv.Client()}
	host.mu.Lock()
	host.saved.State.Stage = "auction"
	host.saved.State.Dealer = 0
	host.ai.convLastAt = time.Time{}
	host.ai.remarkLastAt = time.Time{}
	guestName := host.saved.State.Players[1].Name
	botName := host.saved.State.Players[2].Name
	host.mu.Unlock()

	if err = host.SendAIRemark([]byte("not wav"), nil); err == nil {
		t.Fatal("invalid WAV accepted by host")
	}
	if err = guest.SendAIRemark(wav, nil); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return remarks == 1 && tts == 1
	})
	mu.Lock()
	if chat != 0 {
		mu.Unlock()
		t.Fatal("remark used chat endpoint instead of native audio call")
	}
	mu.Unlock()
	mu.Lock()
	guestEvent := events[0]
	mu.Unlock()
	if !strings.Contains(guestEvent, `"player":"`+guestName+`"`) || !strings.Contains(guestEvent, `"speaker":"`+botName+`"`) {
		t.Fatalf("wrong speaker in remark event: %s", guestEvent)
	}
	for name, a := range map[string]*App{"host": host, "guest": guest} {
		var poll AIVoicePoll
		eventually(t, func() bool {
			poll, _ = a.PollAIVoice("", 0)
			return len(poll.Events) > 0
		})
		ev := poll.Events[0]
		if ev.Voice.Seat != 2 || ev.Voice.Name != botName || ev.Voice.Text != "Ого, дело!" || len(ev.Voice.WAV) < 48 || string(ev.Voice.WAV[:4]) != "RIFF" {
			t.Fatalf("%s: unexpected remark voice %+v", name, ev)
		}
	}

	// Повторная реплика сразу после ответа не должна запускать новый запрос.
	if err = guest.SendAIRemark(wav, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	mu.Lock()
	if remarks != 1 || tts != 1 {
		t.Fatalf("rate limit missed: remarks=%d tts=%d", remarks, tts)
	}
	mu.Unlock()

	// Своя реплика ведущего обрабатывается локально, без игрового канала.
	host.mu.Lock()
	host.ai.convLastAt = time.Time{}
	host.ai.remarkLastAt = time.Time{}
	host.mu.Unlock()
	if err = host.SendAIRemark(wav, nil); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return remarks == 2
	})
	mu.Lock()
	hostEvent := events[1]
	mu.Unlock()
	if !strings.Contains(hostEvent, `"player":"Host"`) {
		t.Fatalf("host remark event missing player: %s", hostEvent)
	}
	// A player who switched off the microphones of all bots is not heard by them.
	host.mu.Lock()
	host.ai.convLastAt, host.ai.remarkLastAt = time.Time{}, time.Time{}
	host.mu.Unlock()
	if err = host.SendAIRemark(wav, []int{2}); err != nil { // the table has one bot, at seat 2
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	heard := remarks
	mu.Unlock()
	if heard != 2 {
		t.Fatalf("a remark reached the model with every microphone off: %d", heard)
	}

	// The same for a guest: the choice travels with the fragment to the host.
	host.mu.Lock()
	host.ai.convLastAt, host.ai.remarkLastAt = time.Time{}, time.Time{}
	host.mu.Unlock()
	if err = guest.SendAIRemark(wav, []int{2}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	heard = remarks
	mu.Unlock()
	if heard != 2 {
		t.Fatalf("the guest switched the bot's microphone off, yet it heard: %d", heard)
	}

	// A speech model cannot be the talking model.
	speaker := model
	speaker.Model = "gemini-test-tts"
	if err = host.SaveAISettings(AISettings{Conversation: true, Models: []ai.Model{speaker}, TimeoutSeconds: 5}); err == nil {
		t.Fatal("a TTS model was saved as the talking model")
	}

	// The same model under another name is a duplicate.
	twin := model
	twin.ID, twin.Alias = "gemini-twin", "Gemini 2"
	if err = host.SaveAISettings(AISettings{Conversation: true, Models: []ai.Model{model, twin}, TimeoutSeconds: 5}); err == nil {
		t.Fatal("a duplicate model was saved")
	}
}

func voiceAnswer(w http.ResponseWriter, content, finish string) {
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}, "finish_reason": finish}}})
}

// Разговорный слой получает только публичное событие, не участвует в решениях
// и доставляет готовый WAV с текстом ведущему и гостям.
func TestAIVoiceConversationAndGuestDelivery(t *testing.T) {
	var chatCalls, ttsCalls, actionCalls atomic.Int32
	var eventBody atomic.Value
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if strings.HasSuffix(r.URL.Path, ":generateContent") {
			ttsCalls.Add(1)
			if r.Header.Get("x-goog-api-key") != "voice-secret" {
				t.Error("missing TTS key header")
			}
			pcm := []byte{0, 1, 2, 3, 4, 5, 6, 7}
			raw, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"inlineData": map[string]string{"mimeType": "audio/L16;codec=pcm;rate=24000", "data": base64.StdEncoding.EncodeToString(pcm)}}}}}}})
			_, _ = w.Write(raw)
			return
		}
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		if _, isAction := payload["response_format"]; isAction {
			actionCalls.Add(1)
			voiceAnswer(w, `{"move":0}`, "stop")
			return
		}
		chatCalls.Add(1)
		eventBody.Store(string(body))
		voiceAnswer(w, "Смелая заявка, посмотрим!", "stop")
	}))
	defer srv.Close()

	host, guest := New(t.TempDir()), New(t.TempDir())
	defer host.Close()
	defer guest.Close()
	host.SetSecretCipher(testAICipher{})
	key, err := host.SaveAIKey("", "Gemini", "voice-secret")
	if err != nil {
		t.Fatal(err)
	}
	model := ai.Model{
		ID: "gemini-talk", Alias: "Gemini", Provider: "Google AI Studio",
		URL: srv.URL + "/v1beta/openai/chat/completions", Model: "gemini-2.5-flash", KeyID: key,
		MaxTokens: 500, Temperature: 0.8, ConversationOnly: true,
		TTSModel: "gemini-2.5-flash-preview-tts", VoiceName: "Kore",
	}
	if err = host.SaveAISettings(AISettings{Conversation: true, PromptLanguage: "ru", Models: []ai.Model{model}, TimeoutSeconds: 5}); err != nil {
		t.Fatal(err)
	}
	if err = host.Create(3, 30, "Host", false); err != nil {
		t.Fatal(err)
	}
	connect(t, host, guest, 1)
	if _, err = host.FillBots(); err != nil {
		t.Fatal(err)
	}
	if err = host.AssignBot(2, "gemini-talk"); err != nil {
		t.Fatal(err)
	}
	if status := host.Status(); !status.AIVoice || !status.AIEnabled {
		t.Fatalf("host status does not advertise AI voice: %+v", status)
	}
	eventually(t, func() bool { return guest.Status().AIVoice })
	if host.Status().View.Players[2].BotModel != "gemini-talk" {
		t.Fatal("model not assigned to bot")
	}

	host.mu.Lock()
	s := host.saved.State
	s.Dealer = 0
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	host.ai.client = ai.Client{HTTP: srv.Client()}
	host.ai.banterAlways = true
	revision := s.Revision
	err = host.commandLocked(game.Command{ID: game.ID(), Seat: 0, Revision: revision, Action: "start"})
	host.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	// A routine event is spoken from the phrase bank, without asking the model.
	var banked AIVoicePoll
	eventually(t, func() bool {
		banked, _ = host.PollAIVoice("", 0)
		return len(banked.Events) > 0
	})
	if chatCalls.Load() != 0 || banked.Events[0].Voice.Text == "" {
		t.Fatalf("routine remark: chat=%d voice=%+v", chatCalls.Load(), banked.Events[0].Voice)
	}
	// A striking one (misere declared) goes to the model.
	host.mu.Lock()
	before := *host.saved.State
	after := before
	before.Contract = nil
	after.Declarer, after.Contract = 2, &game.Contract{Misere: true, Suit: 4}
	host.observeConversationLocked(&before, &after, "declare")
	host.mu.Unlock()
	eventually(t, func() bool {
		p, _ := guest.PollAIVoice("", 0)
		return len(p.Events) > 1
	})
	for name, a := range map[string]*App{"host": host, "guest": guest} {
		var poll AIVoicePoll
		eventually(t, func() bool {
			poll, _ = a.PollAIVoice("", 0)
			return len(poll.Events) > 0
		})
		ev := poll.Events[len(poll.Events)-1]
		if ev.Voice.Seat != 2 || ev.Voice.Name == "" || ev.Voice.Text != "Смелая заявка, посмотрим!" {
			t.Fatalf("%s: unexpected voice event %+v", name, ev)
		}
		if len(ev.Voice.WAV) < 48 || string(ev.Voice.WAV[0:4]) != "RIFF" {
			t.Fatalf("%s: WAV missing", name)
		}
	}
	if chatCalls.Load() < 1 || ttsCalls.Load() < 1 {
		t.Fatalf("chat=%d tts=%d", chatCalls.Load(), ttsCalls.Load())
	}
	// Модель с галкой «Только для разговора» не должна получать запросы на выбор действия.
	host.mu.Lock()
	// Дождёмся возможных ходов ботов в торговле.
	host.mu.Unlock()
	time.Sleep(300 * time.Millisecond)
	if actionCalls.Load() != 0 {
		t.Fatal("conversation-only model was asked for a game action")
	}
	body, _ := eventBody.Load().(string)
	if !strings.Contains(body, "misere_self") || strings.Contains(strings.ToLower(body), "hand") || strings.Contains(strings.ToLower(body), "cards") {
		t.Fatalf("conversation event leaked hidden data: %s", body)
	}
}

func TestAIVoiceFallbackWithoutKey(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	model := ai.Model{ID: "talk", Alias: "Talk", Provider: "Local", URL: "https://example.test/v1beta/openai/chat/completions", Model: "m", MaxTokens: 100, ConversationOnly: true}
	if err := a.SaveAISettings(AISettings{Conversation: true, Models: []ai.Model{model}, TimeoutSeconds: 2}); err != nil {
		t.Fatal(err)
	}
	if err := a.Create(3, 30, "Host", true); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.ai.banterAlways = true
	s := a.saved.State
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	revision := s.Revision
	err := a.commandLocked(game.Command{ID: game.ID(), Seat: 0, Revision: revision, Action: "start"})
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	var poll AIVoicePoll
	eventually(t, func() bool {
		poll, _ = a.PollAIVoice("", 0)
		return len(poll.Events) > 0
	})
	if poll.Events[0].Voice.Text == "" || len(poll.Events[0].Voice.WAV) != 0 {
		t.Fatalf("unexpected fallback remark %+v", poll.Events[0].Voice)
	}
}
