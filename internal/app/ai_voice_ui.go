package app

import (
	"net/url"
	"strings"
	"time"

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
