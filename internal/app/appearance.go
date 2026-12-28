package app

import "preferans/locales"

import (
	"math"
	"net/url"
	"os"
	"path/filepath"
	"preferans/internal/game"
	"preferans/internal/p2p"
	"runtime"
	"strings"
)

// Appearance is local to this device, never part of a table's shared state.
type Appearance struct {
	RoomServiceURL string          `json:"roomServiceURL,omitempty"`
	Language       string          `json:"language"`
	LocalOnly      bool            `json:"localOnly"`
	DebugAuction   *bool           `json:"debugAuction,omitempty"`
	DebugPlay      *bool           `json:"debugPlay,omitempty"`
	Debug          bool            `json:"debug"`
	PassPriceHint  *bool           `json:"passPriceHint,omitempty"`
	PoolDots       *bool           `json:"poolDots,omitempty"`      // пуля и гора нарастающим итогом через точку; пусто — включено
	ShowVoiceText  bool            `json:"showVoiceText,omitempty"` // bot remarks also shown as text
	RHVoice        *bool           `json:"rhVoice,omitempty"`       // prefer RHVoice voices when installed; empty means on
	BotReplies     string          `json:"botReplies,omitempty"`    // which phrases the bots answer: "", "addressed", "rare"
	LogHeard       bool            `json:"logHeard,omitempty"`      // what the bots heard goes to the log
	BotBidRisk     *float64        `json:"botBidRisk,omitempty"`    // насколько агрессивно торгуются боты этого ведущего; пусто — 0.05
	PlayerCount    int             `json:"playerCount,omitempty"`
	PoolTarget     int             `json:"poolTarget,omitempty"`
	DefaultRoom    string          `json:"defaultRoom"`
	TableRules     *game.Rules     `json:"tableRules,omitempty"`
	Name           string          `json:"name"`
	Deck           string          `json:"deck"`
	CardFrames     map[string]bool `json:"cardFrames,omitempty"`
	Size           string          `json:"size"`
	LargeIndices   bool            `json:"largeIndices"`
	Back           string          `json:"back"`
	ToothStyle     string          `json:"toothStyle,omitempty"` // рисунок зуба в пуле: shark (по умолчанию) или molar
	LogDisabled    bool            `json:"logDisabled"`
	LogPath        string          `json:"logPath"`
	UpdateURL      string          `json:"updateURL"`
	NtfyServers    string          `json:"ntfyServers,omitempty"`   // адреса серверов ntfy через «;»; пусто — ntfy.sh
	AutoUpdate     *bool           `json:"autoUpdate,omitempty"`    // проверять новую версию на GitHub при запуске; пусто — включено
	ShortPauseSec  *int            `json:"shortPauseSec,omitempty"` // кнопка краткой паузы: секунд (0 — кнопки нет); пусто — 5
	DeepSleep      *bool           `json:"deepSleep,omitempty"`     // Android: после долгого бездействия закрывать сетевой узел; пусто — включено
	DealSaveMode   string          `json:"dealSaveMode,omitempty"`  // all|manual|off; пусто — all
	DealAutoUpload bool            `json:"dealAutoUpload,omitempty"`
	DealServiceURL string          `json:"dealServiceURL,omitempty"`
	DealLimit      int             `json:"dealLimit,omitempty"` // 0 — по умолчанию 500
}

func (p Appearance) deepSleepOn() bool { return p.DeepSleep == nil || *p.DeepSleep }

func (p Appearance) autoUpdateOn() bool { return p.AutoUpdate == nil || *p.AutoUpdate }

func (p Appearance) rhVoiceOn() bool { return p.RHVoice == nil || *p.RHVoice }

func (a *App) SetName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		name = locales.Text("go.internal.app.appearance.text001")
	}
	if len([]rune(name)) > 24 {
		return locales.Errorf("go.internal.app.appearance.text002")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.appearance
	p.Name = name
	if err := a.config.Save("appearance", p); err != nil {
		return err
	}
	a.appearance = p
	if a.rooms.config.Current == localRoomID {
		a.updateLocalRoomLocked()
	}
	return nil
}

func (p Appearance) valid() bool {
	if p.Language != "" && p.Language != "ru" && p.Language != "uk" && p.Language != "en" {
		return false
	}
	if p.PlayerCount != 0 && p.PlayerCount != 3 && p.PlayerCount != 4 {
		return false
	}
	if p.ShortPauseSec != nil && (*p.ShortPauseSec < 0 || *p.ShortPauseSec > 9) {
		return false
	}
	if p.PoolTarget < 0 || p.PoolTarget > 1000 {
		return false
	}
	if p.TableRules != nil && p.TableRules.Validate() != nil {
		return false
	}
	switch p.Back {
	case "", "plaid", "diamonds", "ornament", "waves", "classic":
	default:
		return false
	}
	switch p.Deck {
	case "english", "atlas", "woodcut":
	default:
		return false
	}
	switch p.ToothStyle {
	case "", "shark", "molar":
	default:
		return false
	}
	switch p.Size {
	case "normal", "large", "extra":
	default:
		return false
	}
	switch p.DealSaveMode {
	case "", "all", "manual", "off":
	default:
		return false
	}
	if p.DealLimit < 0 || p.DealLimit > 5000 {
		return false
	}
	if len([]rune(p.DealServiceURL)) > 512 {
		return false
	}
	if p.DealServiceURL != "" {
		u, err := url.Parse(p.DealServiceURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return false
		}
	}
	return true
}

func (a *App) SetAppearance(p Appearance) error {
	p.Debug = p.debugEnabled()
	p.LogPath = strings.TrimSpace(p.LogPath)
	p.DealServiceURL = strings.TrimSpace(p.DealServiceURL)
	if p.LogPath != "" && !filepath.IsAbs(p.LogPath) {
		return locales.Errorf("go.internal.app.appearance.text003")
	}
	p.migrateDeck()
	ntfy, err := p2p.ParseNtfyServers(p.NtfyServers)
	if err != nil {
		return locales.Errorf("go.internal.app.appearance.ntfy_invalid", err)
	}
	p.NtfyServers = strings.Join(ntfy, "; ")
	if !p.valid() {
		return locales.Errorf("go.internal.app.appearance.text004")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	previousRHVoice := a.appearance.rhVoiceOn()
	if p.Name == "" {
		p.Name = a.appearance.Name
	}
	// The connection endpoint is saved by SetRoomService independently.
	p.RoomServiceURL = a.appearance.RoomServiceURL
	if len([]rune(p.UpdateURL)) > 512 {
		return locales.Errorf("go.internal.app.appearance.text005")
	}
	path := a.logPath
	if runtime.GOOS == "windows" && !a.logOverride {
		path = p.LogPath
		if path == "" {
			path = a.defaultLogPath
		}
	}
	changeLog := path != a.logPath || p.LogDisabled != a.appearance.LogDisabled || (!p.LogDisabled && path != "" && a.logFile == nil)
	var next *os.File
	if changeLog && !p.LogDisabled && path != "" {
		var err error
		next, err = openLogFile(path)
		if err != nil {
			return err
		}
	}
	if err := a.config.Save("appearance", p); err != nil {
		if next != nil {
			_ = next.Close()
		}
		return err
	}
	if changeLog {
		old := a.logFile
		a.logFile, a.logPath = next, path
		if old != nil {
			_ = old.Close()
		}
		if next != nil {
			a.logLocked(locales.Text("go.internal.app.appearance.text006"), "libp2p")
			a.logZoneLocked()
		}
	}
	if s := a.saved.State; s != nil && p.debugPhase(s.Stage) != a.appearance.debugPhase(s.Stage) {
		a.debugBotPermit = ""
		if p.debugPhase(s.Stage) {
			a.cancelAILocked()
		}
	}
	if p.LocalOnly != a.appearance.LocalOnly {
		if err := a.localPreferenceLocked(p.LocalOnly); err != nil {
			return err
		}
	}
	a.appearance = p
	if p.rhVoiceOn() != previousRHVoice {
		if speech, ok := a.speech.(rhVoiceSpeech); ok {
			speech.SetRHVoice(p.rhVoiceOn())
		}
	}
	if p.DealSaveMode == "off" && a.saved.Deal != nil && a.saved.State != nil {
		sv := a.saved
		sv.Deal = nil
		if err := a.store.Save(sv.State.ID, sv); err == nil {
			a.saved = sv
		}
	}
	p2p.SetNtfyServers(ntfy)
	select {
	case a.lobbyKick <- struct{}{}: // новые серверы — сразу заново опросить лобби
	default:
	}
	if !p.Debug || (a.saved.State != nil && !p.debugPhase(a.saved.State.Stage)) {
		if a.ai.review != nil {
			a.cancelAILocked()
			a.broadcastLocked()
		}
		if err := a.closeDebugInspectionLocked(); err != nil {
			return err
		}
	}
	return nil
}

func (p Appearance) debugEnabled() bool {
	return p.debugPhase("auction") || p.debugPhase("play")
}

func (p Appearance) debugPhase(stage string) bool {
	var enabled *bool
	switch stage {
	case "auction", "discard", "contract", "defend", "option", "return", "mode", "catch", "dealer-choice", "dealer-whist":
		enabled = p.DebugAuction
	case "play", "trick":
		enabled = p.DebugPlay
	default:
		return false
	}
	if enabled == nil {
		return p.Debug
	}
	return *enabled
}

// Preserve all other preferences when an old deck is retired.
func (p *Appearance) migrateDeck() {
	switch p.Deck {
	case "jumbo":
		p.Deck = "english"
	case "modern", "russian", "european", "portraits":
		p.Deck = "atlas"
	}
}

// BotBidRiskValue is how aggressively the bots of this host trade: the pass is priced this
// share of the way from the mean to the tail of the simulated all-pass deals (see
// game.SimOptions.BidRisk). The settings offer 0 to 1; anything outside is clamped, so a
// hand-edited file cannot make the bot bid at random.
func (a Appearance) BotBidRiskValue() float64 {
	if a.BotBidRisk == nil {
		return 0.05
	}
	return math.Min(math.Max(*a.BotBidRisk, 0), 1)
}
