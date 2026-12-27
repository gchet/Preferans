package app

// SystemSpeech is the speech synthesizer of the operating system: SAPI on Windows,
// TextToSpeech on Android. It costs no quota and needs no key.
type SystemSpeech interface {
	// HasVoice reports an installed voice for "ru", "uk" or "en".
	HasVoice(language string) bool
	// Synthesize returns the text as a WAV file; variant tells the bots apart.
	Synthesize(text, language string, variant int) ([]byte, error)
}

// SetSystemSpeech is called by the shell that runs the application.
func (a *App) SetSystemSpeech(s SystemSpeech) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.speech = s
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
