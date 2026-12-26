package app

import (
	"net/url"
	"strings"
	"time"

	"preferans/internal/game"
	"preferans/locales"
)

// The host's side of the bots' voice controls: the language they speak, their microphones and
// what the views tell every player about them.

const defaultTTSModel = "gemini-3.8-flash-lite-tts"

func googleModel(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Hostname() == "generativelanguage.googleapis.com"
}

// talkLanguageLocked is the language the bots speak: the language of the interface.
func (a *App) talkLanguageLocked() string {
	if l := a.appearance.Language; l == "ru" || l == "en" {
		return l
	}
	return "uk"
}

// promptLanguageLocked is the language of the game prompts, which exist in Russian and English.
func (a *App) promptLanguageLocked() string {
	if a.talkLanguageLocked() == "en" {
		return "en"
	}
	return "ru"
}

// aiControlLocked: this node hosts the table and its bots can talk and listen.
func (a *App) aiControlLocked() bool {
	return a.saved.State != nil && a.aiVoiceAvailableLocked()
}

// hearingBotsLocked lists the bots whose microphone is on.
func (a *App) hearingBotsLocked(s *game.State) []int {
	var seats []int
	for i, p := range s.Players {
		if p.Bot && !a.ai.deaf[i] {
			seats = append(seats, i)
		}
	}
	return seats
}

// SetBotMic switches the microphone of one bot, or of all of them when seat is -1.
func (a *App) SetBotMic(seat int, on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.aiControlLocked() {
		return aiError("listening-off")
	}
	s := a.saved.State
	if seat < -1 || seat >= len(s.Players) || (seat >= 0 && !s.Players[seat].Bot) {
		return aiError("invalid-seat")
	}
	if a.ai.deaf == nil {
		a.ai.deaf = map[int]bool{}
	}
	for i, p := range s.Players {
		if p.Bot && (seat < 0 || seat == i) {
			a.ai.deaf[i] = !on
		}
	}
	a.broadcastLocked()
	return nil
}

// quotaPause is how long a model is left alone after it answered 429: asking again at once
// only spends the quota of the free tier.
const quotaPause = time.Minute

func (a *App) modelPaused(model string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Now().Before(a.ai.quotaUntil[model])
}

func (a *App) noteQuota(model string, err error) {
	if err == nil || !strings.HasPrefix(err.Error(), "HTTP 429") {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ai.quotaUntil == nil {
		a.ai.quotaUntil = map[string]time.Time{}
	}
	a.ai.quotaUntil[model] = time.Now().Add(quotaPause)
	a.logLocked("%s", locales.Format("go.ai.quota-pause", model, int(quotaPause/time.Second)))
}