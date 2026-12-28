package app

import "strings"

// SystemSpeech is the speech synthesizer of the operating system: SAPI on Windows,
// TextToSpeech on Android. It costs no quota and needs no key.
type SystemSpeech interface {
	// HasVoice reports an installed voice for "ru", "uk" or "en".
	HasVoice(language string) bool
	// Voices returns the installed voices of a language, one per line as
	// "id<TAB>name". The id is passed back to Synthesize.
	Voices(language string) string
	// Synthesize returns the text as a WAV file; voice is an id from Voices or
	// empty for the bot's default, and variant tells the bots apart.
	Synthesize(text, language, voice string, variant int) ([]byte, error)
}

// rhVoiceSpeech is implemented by system synthesizers that can explicitly pick
// RHVoice voices. Without it the synthesizer keeps using the system default.
type rhVoiceSpeech interface {
	SetRHVoice(enabled bool)
}

// AIVoiceOption is one system voice that can be assigned to a bot.
type AIVoiceOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type AIVoiceOptions struct {
	Language string          `json:"language"`
	System   bool            `json:"system"`
	Voices   []AIVoiceOption `json:"voices"`
}

// SetSystemSpeech is called by the shell that runs the application.
func (a *App) SetSystemSpeech(s SystemSpeech) {
	a.mu.Lock()
	a.speech = s
	enabled := a.appearance.rhVoiceOn()
	a.mu.Unlock()
	if speech, ok := s.(rhVoiceSpeech); ok {
		speech.SetRHVoice(enabled)
	}
}

// AIVoiceOptions lists the system voices available to the bots in the effective
// speech language. Without a suitable system voice the cloud model speaks.
func (a *App) AIVoiceOptions() AIVoiceOptions {
	a.mu.Lock()
	language, system := a.voiceLanguageLocked()
	speech := a.speech
	a.mu.Unlock()
	options := AIVoiceOptions{Language: language, System: system, Voices: []AIVoiceOption{}}
	if system && speech != nil {
		options.Voices = parseSpeechVoices(speech.Voices(language))
	}
	return options
}

func parseSpeechVoices(raw string) []AIVoiceOption {
	out := []AIVoiceOption{}
	seen := map[string]bool{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		id, name, ok := strings.Cut(line, "\t")
		if !ok {
			id, name = line, line
		}
		id, name = strings.TrimSpace(id), strings.TrimSpace(name)
		if id == "" || seen[id] {
			continue
		}
		if name == "" {
			name = id
		}
		seen[id] = true
		out = append(out, AIVoiceOption{ID: id, Name: name})
	}
	return out
}

// voiceLanguageLocked picks the language of the remarks and tells whether the system
// voices it. Without a Ukrainian voice the whole speech, not only the sound, is Russian:
// a Russian voice reads Ukrainian text badly. Without any suitable voice the language
// stays that of the interface and the cloud model voices it.
func (a *App) voiceLanguageLocked() (string, bool) {
	language := a.talkLanguageLocked()
	if a.speech == nil {
		return language, false
	}
	if a.speech.HasVoice(language) {
		return language, true
	}
	if language == "uk" && a.speech.HasVoice("ru") {
		return "ru", true
	}
	return language, false
}
