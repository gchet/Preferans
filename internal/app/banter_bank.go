package app

import (
	"encoding/binary"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"preferans/config"
	"preferans/internal/ai"
	"preferans/locales"
)

const (
	banterRecentLimit = 6
	saidLimit         = 60
)

// banterLineLocked picks a bank line that has not been said yet; the history
// survives restarts, so a phrase returns only after all the others.
func (a *App) banterLineLocked(language, key, name string, amount int) string {
	lines := config.Banter(language, key)
	if len(lines) == 0 {
		return ""
	}
	if a.ai.banterUsed == nil {
		a.ai.banterUsed = map[string][]string{}
		var saved map[string][]string
		if a.config.Load("ai-banter-used", &saved) == nil && saved != nil {
			a.ai.banterUsed = saved
		}
	}
	id := language + "/" + key
	used := a.ai.banterUsed[id]
	var fresh []string
	for _, line := range lines {
		if !slices.Contains(used, line) {
			fresh = append(fresh, line)
		}
	}
	if len(fresh) == 0 {
		// A new circle; the line said last does not open it.
		for _, line := range lines {
			if len(lines) == 1 || len(used) == 0 || line != used[len(used)-1] {
				fresh = append(fresh, line)
			}
		}
		used = nil
	}
	line := fresh[rand.IntN(len(fresh))]
	a.ai.banterUsed[id] = append(used, line)
	_ = a.config.Save("ai-banter-used", a.ai.banterUsed)
	return fillBanter(line, language, a.spokenNameLocked(name), amount)
}

func (a *App) rememberBanterLocked(text string) {
	a.ai.said = append(a.ai.said, plainLine(text))
	if n := len(a.ai.said); n > saidLimit {
		a.ai.said = append([]string(nil), a.ai.said[n-saidLimit:]...)
	}
	a.ai.banterRecent = append(a.ai.banterRecent, text)
	if n := len(a.ai.banterRecent); n > banterRecentLimit {
		a.ai.banterRecent = append([]string(nil), a.ai.banterRecent[n-banterRecentLimit:]...)
	}
}

// A bot with a model is called "Бот 2 Gemini" at the table; aloud it is just "Бот 2".
var numberedBot = regexp.MustCompile(`^(?:Бот|Bot) \d+`)

func spokenName(name string) string {
	name = strings.TrimSpace(name)
	if short := numberedBot.FindString(name); short != "" {
		return short
	}
	return name
}

// spokenNameLocked also drops the model alias from a custom bot name.
func (a *App) spokenNameLocked(name string) string {
	if s := a.saved.State; s != nil {
		for _, p := range s.Players {
			if !p.Bot || p.Name != name {
				continue
			}
			if p.BotModel != "" {
				if m, ok := a.modelLocked(p.BotModel); ok {
					name = strings.TrimSuffix(name, " "+m.Alias)
				}
			}
			break
		}
	}
	return spokenName(name)
}

// asksWho tells the model's mark for "who said that?" or "what is your name?".
func asksWho(line string) bool {
	return strings.EqualFold(strings.Trim(line, " .!\"«»"), "WHO")
}

// introduceLocked makes the bot heard last answer with its name, in its own voice.
func (a *App) introduceLocked(req *conversationRequest) string {
	s := a.saved.State
	if s == nil {
		return ""
	}
	if last := a.ai.lastSpeaker; last != nil && *last >= 0 && *last < len(s.Players) && s.Players[*last].Bot && !slices.Contains(req.deaf, *last) {
		req.seat, req.event.Speaker = *last, s.Players[*last].Name
	}
	return a.banterLineLocked(req.language, "who", req.event.Speaker, 0)
}

// wavSeconds is the length of a mono 16-bit WAV fragment.
func wavSeconds(wav []byte) float64 {
	if len(wav) < 44 {
		return 0
	}
	rate := binary.LittleEndian.Uint32(wav[24:28])
	if rate == 0 {
		return 0
	}
	return float64(len(wav)-44) / float64(2*rate)
}

// plainLine leaves the words only, so that punctuation does not hide a repeat.
func plainLine(line string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(line), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

func (a *App) repeatedLocked(line string) bool {
	return slices.Contains(a.ai.said, plainLine(line))
}

// answerHeard decides whether a phrase of this kind gets an answer; roll is in [0, 1).
func answerHeard(kind, mode string, roll float64) bool {
	switch {
	case kind == ai.HeardAddressed:
		return true
	case mode == "addressed":
		return false
	case kind == ai.HeardNoise:
		return mode != "rare" && roll < 1.0/3 // a cough deserves a joke now and then
	case mode == "rare":
		return roll < 1.0/3
	}
	return true
}

// judgeRemarkLocked turns what the model heard into the line to voice, "" for none.
func (a *App) judgeRemarkLocked(req *conversationRequest, r ai.RemarkReply) string {
	if a.appearance.LogHeard && r.Heard != "" {
		a.logLocked("%s", locales.Format("go.ai.voice-heard-words", req.event.Player, r.Kind, r.Heard))
	}
	switch {
	case r.Line == "":
		return ""
	case asksWho(r.Line):
		return r.Line
	case !answerHeard(r.Kind, a.appearance.BotReplies, rand.Float64()):
		return ""
	case a.repeatedLocked(r.Line):
		a.logLocked("%s", locales.Format("go.ai.voice-repeat", r.Line))
		return ""
	}
	return r.Line
}
