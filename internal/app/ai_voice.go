package app

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"regexp"
	"strings"
	"time"

	"preferans/config"
	"preferans/internal/ai"
	"preferans/internal/game"
	"preferans/locales"
)

// AIVoice is a spoken table remark produced by the host from a public game
// event. WAV is optional: when TTS is unavailable the clients show Text only.
type AIVoice struct {
	Table string `json:"table,omitempty"`
	Seat  int    `json:"seat"`
	Name  string `json:"name,omitempty"`
	Text  string `json:"text"`
	WAV   []byte `json:"wav,omitempty"`
}
type AIVoiceEvent struct {
	Seq   uint64  `json:"seq"`
	Voice AIVoice `json:"voice"`
}
type AIVoicePoll struct {
	Events []AIVoiceEvent `json:"events"`
	Last   uint64         `json:"last"`
}

// AIRemark carries a short recorded player voice fragment from a guest device
// to the host. Guests never send it to the model directly; only the host has
// the key and the conversation model. The fragment is not logged or stored.
type AIRemark struct {
	Table string `json:"table,omitempty"`
	WAV   []byte `json:"wav,omitempty"`
}

// ConversationEvent contains only public table information. Hands, discards
// and other hidden cards are never part of it.
type ConversationEvent struct {
	Kind     string   `json:"kind"`
	Stage    string   `json:"stage,omitempty"`
	Round    int      `json:"round,omitempty"`
	Dealer   string   `json:"dealer,omitempty"`
	Declarer string   `json:"declarer,omitempty"`
	Contract string   `json:"contract,omitempty"`
	Misere   bool     `json:"misere,omitempty"`
	AllPass  bool     `json:"allPass,omitempty"`
	Label    string   `json:"label,omitempty"`
	Taken    []int    `json:"taken,omitempty"`
	DealPool []int    `json:"dealPool,omitempty"`
	DealMtn  []int    `json:"dealMountain,omitempty"`
	Results  []int    `json:"results,omitempty"`
	Players  []string `json:"players,omitempty"`
	Speaker  string   `json:"speaker,omitempty"`
	Player   string   `json:"player,omitempty"`
}

type conversationRequest struct {
	table    string
	seat     int
	language string
	timeout  time.Duration
	event    ConversationEvent
	audio    []byte
	started  time.Time
	cancel   context.CancelFunc
}

type voiceCacheEntry struct {
	Key string `json:"key"`
	WAV []byte `json:"wav"`
}

const (
	maxAIVoiceWav        = ai.MaxSpeechBytes + 64
	maxAIVoiceQueue      = 32
	voiceCacheLimit      = 24
	conversationCooldown = 8 * time.Second
	remarkCooldown       = 5 * time.Second
	remarkMinGap         = 1500 * time.Millisecond
)

var voiceCacheKeyRE = regexp.MustCompile(`^[a-f0-9]{16,64}$`)

func (a *App) loadVoiceCacheLocked() {
	var entries []voiceCacheEntry
	if a.config.Load("ai-voice-cache", &entries) != nil {
		return
	}
	clean := make([]voiceCacheEntry, 0, len(entries))
	for _, entry := range entries {
		if !voiceCacheKeyRE.MatchString(entry.Key) || len(entry.WAV) < 44 || len(entry.WAV) > maxAIVoiceWav {
			continue
		}
		entry.WAV = append([]byte{}, entry.WAV...)
		clean = append(clean, entry)
	}
	if len(clean) > voiceCacheLimit {
		clean = clean[len(clean)-voiceCacheLimit:]
	}
	a.ai.voiceCache = clean
}

func (a *App) storeVoiceCacheLocked(key string, wav []byte) {
	if !voiceCacheKeyRE.MatchString(key) || len(wav) < 44 || len(wav) > maxAIVoiceWav {
		return
	}
	clip := append([]byte{}, wav...)
	for i := range a.ai.voiceCache {
		if a.ai.voiceCache[i].Key == key {
			a.ai.voiceCache[i].WAV = clip
			_ = a.config.Save("ai-voice-cache", a.ai.voiceCache)
			return
		}
	}
	a.ai.voiceCache = append(a.ai.voiceCache, voiceCacheEntry{Key: key, WAV: clip})
	if len(a.ai.voiceCache) > voiceCacheLimit {
		a.ai.voiceCache = append([]voiceCacheEntry(nil), a.ai.voiceCache[len(a.ai.voiceCache)-voiceCacheLimit:]...)
	}
	_ = a.config.Save("ai-voice-cache", a.ai.voiceCache)
}

func (a *App) firstConversationModelLocked() (ai.Model, bool) {
	for _, m := range a.ai.settings.Models {
		if m.ConversationOnly {
			return m, true
		}
	}
	return ai.Model{}, false
}

func (a *App) conversationModelForLocked(seat int) (ai.Model, bool) {
	if s := a.saved.State; s != nil && seat >= 0 && seat < len(s.Players) {
		if m, ok := a.modelLocked(s.Players[seat].BotModel); ok && m.ConversationOnly {
			return m, true
		}
	}
	return a.firstConversationModelLocked()
}

// aiVoiceAvailableLocked tells the UI whether polling for bot remarks is useful.
func (a *App) aiVoiceAvailableLocked() bool {
	if a.rooms.config.Current == localRoomID {
		return false
	}
	if a.saved.State != nil {
		if !a.ai.settings.Conversation {
			return false
		}
		if _, ok := a.firstConversationModelLocked(); !ok {
			return false
		}
		for _, p := range a.saved.State.Players {
			if p.Bot {
				return true
			}
		}
		return false
	}
	if v := a.saved.View; v != nil && v.HostAIEnabled != nil && *v.HostAIEnabled {
		for _, p := range v.Players {
			if p.Bot {
				return true
			}
		}
	}
	return false
}

func (a *App) validAIVoiceLocked(v AIVoice) bool {
	if a.saved.State != nil || a.saved.View == nil {
		return false
	}
	current := a.saved.Table
	if a.saved.View.ID != "" {
		current = a.saved.View.ID
	}
	if current == "" || (v.Table != "" && v.Table != current) {
		return false
	}
	if v.Seat < 0 || v.Seat >= len(a.saved.View.Players) || !a.saved.View.Players[v.Seat].Bot {
		return false
	}
	if len([]rune(v.Name)) > 64 || len([]rune(v.Text)) == 0 || len([]rune(v.Text)) > 240 || len(v.WAV) > maxAIVoiceWav {
		return false
	}
	return true
}

func (a *App) queueAIVoiceLocalLocked(v AIVoice) {
	a.aiVoiceSeq++
	a.aiVoiceQueue = append(a.aiVoiceQueue, AIVoiceEvent{Seq: a.aiVoiceSeq, Voice: v})
	if len(a.aiVoiceQueue) > maxAIVoiceQueue {
		a.aiVoiceQueue = append([]AIVoiceEvent(nil), a.aiVoiceQueue[len(a.aiVoiceQueue)-maxAIVoiceQueue:]...)
	}
}

// queueAIVoiceLocked publishes a generated remark to the host UI and to every
// connected human guest. Only the host has game state and may call it.
func (a *App) queueAIVoiceLocked(v AIVoice) {
	a.queueAIVoiceLocalLocked(v)
	if a.saved.State == nil {
		return
	}
	for seat, link := range a.peers {
		if !link.Auth || seat >= len(a.connected) || !a.connected[seat] || !a.voiceHumanLocked(seat) {
			continue
		}
		if link.limited() {
			a.noteLimitedAudio(seat)
			continue
		}
		copyVoice := v
		link.sendAudio(Packet{Type: "ai-voice", AIVoice: &copyVoice})
	}
}

// PollAIVoice long-polls the queue of bot remarks newer than after.
func (a *App) PollAIVoice(table string, after uint64) (AIVoicePoll, error) {
	deadline := time.Now().Add(audioPollWait)
	for {
		a.mu.Lock()
		current := ""
		if a.saved.State != nil {
			current = a.saved.State.ID
		} else if a.saved.View != nil {
			current = a.saved.View.ID
		}
		if current == "" || (table != "" && table != current) {
			a.mu.Unlock()
			return AIVoicePoll{}, locales.Errorf("go.internal.app.voice.text006")
		}
		if after > a.aiVoiceSeq {
			after = 0
		}
		out := AIVoicePoll{Events: []AIVoiceEvent{}, Last: a.aiVoiceSeq}
		for _, event := range a.aiVoiceQueue {
			if event.Seq > after && (event.Voice.Table == "" || event.Voice.Table == current) {
				out.Events = append(out.Events, event)
			}
		}
		a.mu.Unlock()
		if len(out.Events) > 0 || !time.Now().Before(deadline) {
			return out, nil
		}
		select {
		case <-a.closed:
			return out, nil
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// validRemarkWAV accepts only a short mono 16-bit PCM WAV recorded by a player
// device. It rejects arbitrary payloads before anything is sent to the model.
func validRemarkWAV(wav []byte) bool {
	if len(wav) < 44 || len(wav) > ai.MaxRemarkAudioBytes || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return false
	}
	pos := 12
	fmtOK, dataOK := false, false
	for pos+8 <= len(wav) {
		id := string(wav[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(wav[pos+4 : pos+8]))
		pos += 8
		if size < 0 || pos+size > len(wav) {
			return false
		}
		if id == "fmt " && size >= 16 {
			if binary.LittleEndian.Uint16(wav[pos:pos+2]) != 1 || binary.LittleEndian.Uint16(wav[pos+2:pos+4]) != 1 {
				return false
			}
			rate := binary.LittleEndian.Uint32(wav[pos+4 : pos+8])
			if rate < 8000 || rate > 48000 || binary.LittleEndian.Uint16(wav[pos+14:pos+16]) != 16 {
				return false
			}
			fmtOK = true
		}
		if id == "data" {
			dataOK = size > 0
		}
		pos += size
		if size%2 == 1 && pos < len(wav) {
			pos++
		}
	}
	return fmtOK && dataOK
}

func (a *App) conversationKeyLocked(m ai.Model) string {
	if m.KeyID == "" || a.secretCipher == nil {
		return ""
	}
	sealed := a.ai.encrypted[m.KeyID]
	if sealed == "" {
		return ""
	}
	opened, err := a.secretCipher.Open(sealed)
	if err != nil {
		return ""
	}
	return opened
}

// SendAIRemark accepts a player voice fragment from the UI. On the host it
// starts a reaction locally; a guest forwards the fragment to the host.
func (a *App) SendAIRemark(wav []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.rooms.config.Current == localRoomID {
		return nil
	}
	if !validRemarkWAV(wav) {
		return locales.Errorf("go.internal.app.voice.text004")
	}
	if a.saved.State != nil {
		a.observeRemarkAudioLocked(a.saved.State.ID, 0, wav)
		return nil
	}
	l := a.peers[0]
	if l == nil || l.Status != "connected" {
		return locales.Errorf("go.internal.app.voice.text005")
	}
	table := a.saved.Table
	if a.saved.View != nil && a.saved.View.ID != "" {
		table = a.saved.View.ID
	}
	if table == "" {
		return locales.Errorf("go.internal.app.voice.text005")
	}
	if l.limited() {
		return nil
	}
	return l.send(Packet{Type: "ai-remark", AIRemark: &AIRemark{Table: table, WAV: append([]byte(nil), wav...)}})
}

// observeRemarkAudioLocked reacts to a human voice remark from the table and
// passes only the audio fragment and public state to the conversation model.
func (a *App) observeRemarkAudioLocked(table string, seat int, wav []byte) {
	if a.rooms.config.Current == localRoomID {
		return
	}
	if !a.ai.settings.Conversation || a.pausedLocked() {
		return
	}
	s := a.saved.State
	if s == nil || s.ID != table || s.Stage == "lobby" || !validRemarkWAV(wav) {
		return
	}
	if seat < 0 || seat >= len(s.Players) || s.Players[seat].Bot {
		return
	}
	if a.ai.convPending != nil {
		return
	}
	now := time.Now()
	if !a.ai.remarkLastAt.IsZero() && now.Sub(a.ai.remarkLastAt) < remarkCooldown {
		return
	}
	if !a.ai.convLastAt.IsZero() && now.Sub(a.ai.convLastAt) < remarkMinGap {
		return
	}
	speakerSeat := a.remarkSpeakerLocked(s)
	if speakerSeat < 0 {
		return
	}
	model, ok := a.conversationModelForLocked(speakerSeat)
	if !ok {
		return
	}
	key := a.conversationKeyLocked(model)
	if key == "" {
		return
	}
	names := make([]string, len(s.Players))
	for i, p := range s.Players {
		names[i] = p.Name
	}
	ev := ConversationEvent{
		Kind:    "player-remark",
		Stage:   s.Stage,
		Round:   s.Round,
		Players: names,
		Speaker: names[speakerSeat],
		Player:  names[seat],
		AllPass: s.AllPass,
	}
	if s.Dealer >= 0 && s.Dealer < len(names) {
		ev.Dealer = names[s.Dealer]
	}
	if s.Declarer >= 0 && s.Declarer < len(names) {
		ev.Declarer = names[s.Declarer]
	}
	if s.Contract != nil {
		ev.Contract = s.Contract.String()
		ev.Misere = s.Contract.Misere
	}
	a.ai.remarkLastAt = now
	a.ai.convLastAt = now
	a.ai.convCounter++
	fallbackIndex := a.ai.convCounter
	timeout := time.Duration(a.ai.settings.TimeoutSeconds) * time.Second
	req := &conversationRequest{
		table: s.ID, seat: speakerSeat, language: a.talkLanguageLocked(),
		timeout: timeout, event: ev, audio: append([]byte(nil), wav...), started: now,
	}
	ctx, cancel := context.WithCancel(context.Background())
	req.cancel = cancel
	a.ai.convPending = req
	client := a.ai.client
	go a.speakConversation(ctx, req, model, key, client, fallbackIndex)
}

func (a *App) remarkSpeakerLocked(s *game.State) int {
	var preferred, bots []int
	for _, i := range a.hearingBotsLocked(s) {
		p := s.Players[i]
		if !p.Bot {
			continue
		}
		bots = append(bots, i)
		if m, ok := a.modelLocked(p.BotModel); ok && m.ConversationOnly {
			preferred = append(preferred, i)
		}
	}
	candidates := preferred
	if len(candidates) == 0 {
		candidates = bots
	}
	if len(candidates) == 0 {
		return -1
	}
	return candidates[a.ai.convCounter%len(candidates)]
}

// observeConversationLocked inspects a completed command for public deal events.
// It receives the state before and after the command; neither hand is copied.
func (a *App) observeConversationLocked(prev, next *game.State, action string) {
	if a.rooms.config.Current == localRoomID || next == nil || prev == nil {
		return
	}
	if !a.ai.settings.Conversation || a.pausedLocked() || next.Stage == "lobby" {
		return
	}
	if action == "teeth" || action == "pause" || action == "resume-play" || action == "short-pause" {
		return
	}
	if a.ai.convPending != nil || (!a.ai.convLastAt.IsZero() && time.Since(a.ai.convLastAt) < conversationCooldown) {
		return
	}
	names := make([]string, len(next.Players))
	for i, p := range next.Players {
		names[i] = p.Name
	}
	ev := ConversationEvent{Stage: next.Stage, Round: next.Round, Players: names}
	if next.Dealer >= 0 && next.Dealer < len(names) {
		ev.Dealer = names[next.Dealer]
	}
	preferredSeat := -1
	switch {
	case (next.Stage == "round" || next.Stage == "finished") && prev.Stage != "round" && prev.Stage != "finished":
		ev.Kind = "deal-end"
		if next.Stage == "finished" {
			ev.Kind = "party-end"
			ev.Results = next.ResultNumerators()
		}
		if next.Declarer >= 0 && next.Declarer < len(names) {
			ev.Declarer = names[next.Declarer]
			preferredSeat = next.Declarer
		}
		if n := len(next.History); n > 0 {
			ledger := next.History[n-1]
			ev.Label = ledger.Label
			ev.DealPool = append([]int{}, ledger.Pool...)
			ev.DealMtn = append([]int{}, ledger.Mountain...)
		}
		ev.Taken = append([]int{}, next.Taken...)
		ev.AllPass = next.AllPass
		if next.Contract != nil {
			ev.Contract = next.Contract.String()
			ev.Misere = next.Contract.Misere
		}
	case next.Stage == "auction" && prev.Stage != "auction":
		ev.Kind = "deal-start"
	case next.AllPass && !prev.AllPass:
		ev.Kind = "all-pass"
	case prev.Contract == nil && next.Contract != nil:
		ev.Kind = "contract"
		ev.Contract = next.Contract.String()
		ev.Misere = next.Contract.Misere
		ev.AllPass = next.AllPass
		if next.Declarer >= 0 && next.Declarer < len(names) {
			ev.Declarer = names[next.Declarer]
			preferredSeat = next.Declarer
		}
	default:
		return
	}
	seat := a.conversationSpeakerLocked(next, preferredSeat)
	if seat < 0 {
		return
	}
	ev.Speaker = names[seat]
	model, ok := a.conversationModelForLocked(seat)
	if !ok {
		return
	}
	// Read the key before leaving the lock; it never goes into events or logs.
	key := a.conversationKeyLocked(model)
	a.ai.convLastAt = time.Now()
	timeout := time.Duration(a.ai.settings.TimeoutSeconds) * time.Second
	req := &conversationRequest{table: next.ID, seat: seat, language: a.talkLanguageLocked(), timeout: timeout, event: ev, started: time.Now()}
	ctx, cancel := context.WithCancel(context.Background())
	req.cancel = cancel
	a.ai.convPending = req
	fallbackIndex := a.ai.convCounter
	a.ai.convCounter++
	client := a.ai.client
	go a.speakConversation(ctx, req, model, key, client, fallbackIndex)
}

func (a *App) conversationSpeakerLocked(s *game.State, preferred int) int {
	if preferred >= 0 && preferred < len(s.Players) && s.Players[preferred].Bot {
		return preferred
	}
	for i, p := range s.Players {
		if !p.Bot {
			continue
		}
		if m, ok := a.modelLocked(p.BotModel); ok && m.ConversationOnly {
			return i
		}
	}
	for i, p := range s.Players {
		if p.Bot {
			return i
		}
	}
	return -1
}

func speechCacheKey(m ai.Model, language, text string) string {
	voice := strings.TrimSpace(m.VoiceName)
	if voice == "" {
		voice = "Kore"
	}
	h := sha256.Sum256([]byte("Preferans-AI-voice-v1:" + m.TTSModel + "\n" + voice + "\n" + language + "\n" + text))
	return hex.EncodeToString(h[:16])
}

func (a *App) conversationCanceled(req *conversationRequest) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ai.convPending != req
}

func (a *App) speakConversation(parent context.Context, req *conversationRequest, m ai.Model, key string, client ai.Client, fallbackIndex int) {
	defer req.cancel()
	timeout := req.timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	isRemark := len(req.audio) > 0
	text := ""
	var lineErr error
	skipped := false // the model heard the phrase and chose not to answer
	if key != "" && !a.modelPaused(m.Model) {
		lineCtx, cancel := context.WithTimeout(parent, timeout)
		var line string
		var err error
		if isRemark {
			line, err = client.Remark(lineCtx, m, key, config.AIRemarkPrompt(req.language), req.event, req.audio)
		} else {
			line, err = client.Line(lineCtx, m, key, config.AIConversationPrompt(req.language), req.event)
		}
		cancel()
		a.noteQuota(m.Model, err)
		if err == nil {
			text = line
			skipped = isRemark && line == ""
		} else {
			lineErr = err
		}
	}
	if text == "" && !isRemark {
		text = fallbackConversationLine(req.event, req.language, fallbackIndex)
	}
	cacheKey := speechCacheKey(m, req.language, text)
	var wav []byte
	var speechErr error
	if text != "" && key != "" && m.TTSModel != "" && !a.conversationCanceled(req) {
		a.mu.Lock()
		if a.ai.convPending != req {
			a.mu.Unlock()
			return
		}
		for _, entry := range a.ai.voiceCache {
			if entry.Key == cacheKey {
				wav = append([]byte{}, entry.WAV...)
				break
			}
		}
		a.mu.Unlock()
		if wav == nil && parent.Err() == nil && !a.modelPaused(m.TTSModel) {
			speechTimeout := 2 * timeout
			if speechTimeout < 20*time.Second {
				speechTimeout = 20 * time.Second
			}
			if speechTimeout > 60*time.Second {
				speechTimeout = 60 * time.Second
			}
			speechCtx, cancel := context.WithTimeout(parent, speechTimeout)
			clip, err := client.Speech(speechCtx, m, key, text)
			cancel()
			a.noteQuota(m.TTSModel, err)
			if err == nil && len(clip) >= 44 {
				wav = clip
				a.mu.Lock()
				if a.ai.convPending == req {
					a.storeVoiceCacheLocked(cacheKey, clip)
				}
				a.mu.Unlock()
			} else if err != nil {
				speechErr = err
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ai.convPending != req {
		return
	}
	a.ai.convPending = nil
	if lineErr != nil && isRemark {
		a.logLocked("%s", locales.Format("go.ai.voice-remark-failed", req.event.Player, lineErr))
	}
	if a.saved.State == nil || a.saved.State.ID != req.table {
		return
	}
	if len([]rune(text)) == 0 {
		if skipped {
			a.logLocked("%s", locales.Format("go.ai.voice-remark-skipped", req.event.Player))
		}
		return
	}
	a.queueAIVoiceLocked(AIVoice{Table: req.table, Seat: req.seat, Name: req.event.Speaker, Text: text, WAV: wav})
	a.logLocked("%s", locales.Format("go.ai.voice", req.event.Speaker, req.event.Kind))
	if lineErr != nil && !isRemark {
		a.logLocked("%s", locales.Format("go.ai.voice-line-failed", req.event.Kind, lineErr))
	}
	if speechErr != nil {
		a.logLocked("%s", locales.Format("go.ai.voice-speech-failed", req.event.Kind, speechErr))
	}
}

var fallbackProverbsRU = []string{
	"Не везёт в картах — повезёт в пуле.",
	"Семь раз отмерь, один раз отрежь.",
	"Тише едешь — дальше будешь.",
	"Карты легли — пуля покажет.",
	"Не спеши с заявкой — спеши с расчётом.",
	"Утро вечера мудренее, а пуля — горы мудрёнее.",
	"Хвалился контрактом — держи ответ.",
	"В преферансе главное не карты, а нервы.",
}

var fallbackByKindRU = map[string][]string{
	"deal-start": {"Новая раздача — новая надежда.", "Карты сданы, базар открыт — не зевай."},
	"contract":   {"Заявка сказана — держи слово.", "Смелость города берёт, но контракт любит расчёт."},
	"all-pass":   {"Распасы — школа терпения.", "Пас — тоже ход, если вовремя."},
	"deal-end":   {"Карты легли — пуля покажет.", "Сыграно — не переиграно, а гора всё помнит."},
	"party-end":  {"Партия сыграна — честь по чести.", "Вот и пуля полна — пора считать висты."},
}

var fallbackProverbsEN = []string{
	"Unlucky in cards, lucky in love.",
	"Measure twice, cut once.",
	"Slow and steady wins the race.",
	"The cards are down, the score will tell.",
	"Never rush a bid, always count first.",
	"Pride goes before a fall, especially at ten no trumps.",
	"Bold to bid, wise to make.",
	"Preferans is less about cards and more about nerves.",
}

var fallbackByKindEN = map[string][]string{
	"deal-start": {"A new deal, a new hope.", "Cards are dealt, the auction is open."},
	"contract":   {"A bid is a promise — keep it.", "Courage wins towns, but contracts need counting."},
	"all-pass":   {"All-pass teaches patience.", "A pass is a move too, when timed well."},
	"deal-end":   {"Cards are down, the score will tell.", "What is played is played, and the mountain remembers."},
	"party-end":  {"The game is over — well played.", "The pool is full; time to count the whists."},
}

var fallbackProverbsUK = []string{
	"Не щастить у картах — пощастить у пулі.",
	"Сім разів відміряй, один раз відріж.",
	"Тихіше їдеш — далі будеш.",
	"Карти лягли — пуля покаже.",
	"Не поспішай із заявкою — поспішай із рахунком.",
	"Ранок мудріший за вечір.",
	"Назвав контракт — тримай відповідь.",
	"У преферансі головне не карти, а нерви.",
}

var fallbackByKindUK = map[string][]string{
	"deal-start": {"Нова роздача — нова надія.", "Карти здано, торгівлю відкрито — не лови ґав."},
	"contract":   {"Заявку сказано — тримай слово.", "Сміливість міста бере, але контракт любить розрахунок."},
	"all-pass":   {"Розпаси — школа терпіння.", "Пас — теж хід, якщо вчасно."},
	"deal-end":   {"Карти лягли — пуля покаже.", "Зіграного не переграєш, а гора все пам’ятає."},
	"party-end":  {"Партію зіграно — все по честі.", "От і пуля повна — час рахувати вісти."},
}

func fallbackConversationLine(ev ConversationEvent, language string, index int) string {
	proverbs := fallbackProverbsRU
	byKind := fallbackByKindRU
	if language == "en" {
		proverbs = fallbackProverbsEN
		byKind = fallbackByKindEN
	}
	if language == "uk" {
		proverbs = fallbackProverbsUK
		byKind = fallbackByKindUK
	}
	if list := byKind[ev.Kind]; len(list) > 0 && index%2 == 0 {
		return list[(index/2)%len(list)]
	}
	if index < 0 {
		index = -index
	}
	return proverbs[index%len(proverbs)]
}
