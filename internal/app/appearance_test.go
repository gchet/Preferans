package app

import (
	"reflect"
	"testing"
)

func TestRetiredDeckMigrationPreservesPreferences(t *testing.T) {
	for _, deck := range []string{"modern", "russian", "european", "portraits", "jumbo"} {
		t.Run(deck, func(t *testing.T) {
			dir := t.TempDir()
			a := New(dir)
			p := Appearance{Name: "Гена", Deck: deck, Size: "extra", Back: "waves", LogDisabled: true}
			if err := a.config.Save("appearance", p); err != nil {
				t.Fatal(err)
			}
			a.Close()
			b := New(dir)
			defer b.Close()
			p.Deck = "atlas"
			if deck == "jumbo" {
				p.Deck = "english"
			}
			if !reflect.DeepEqual(b.Status().Appearance, p) {
				t.Fatal("migration lost local preferences")
			}
		})
	}
}

func TestAppearancePersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	a := New(dir)
	p := Appearance{Name: "Тест", Deck: "woodcut", Size: "extra", LargeIndices: true, Back: "ornament", UpdateURL: "http://192.168.1.10:8787"}
	p.CardFrames = map[string]bool{"atlas": false, "english": true, "woodcut": false}
	if _, err := a.RPC(Request{Action: "appearance", Appearance: p}); err != nil {
		t.Fatal(err)
	}
	a.Close()
	b := New(dir)
	defer b.Close()
	if !reflect.DeepEqual(b.Status().Appearance, p) {
		t.Fatal("appearance was not restored")
	}
	if err := b.SetAppearance(Appearance{Deck: "invalid", Size: "normal"}); err == nil {
		t.Fatal("invalid deck accepted")
	}
	if !reflect.DeepEqual(b.Status().Appearance, p) {
		t.Fatal("invalid request changed appearance")
	}
}

func TestToothStyleValidation(t *testing.T) {
	for _, style := range []string{"", "shark", "molar"} {
		if !(Appearance{Deck: "atlas", Size: "normal", ToothStyle: style}).valid() {
			t.Fatalf("tooth style %q rejected", style)
		}
	}
	if (Appearance{Deck: "atlas", Size: "normal", ToothStyle: "triangle"}).valid() {
		t.Fatal("unknown tooth style accepted")
	}
}

type rhVoiceTestSpeech struct {
	voiceListSpeech
	enabled bool
	calls   int
}

func (s *rhVoiceTestSpeech) SetRHVoice(enabled bool) {
	s.enabled = enabled
	s.calls++
}

func TestRHVoicePreferenceDefaultPersistenceAndSpeech(t *testing.T) {
	dir := t.TempDir()
	a := New(dir)
	if !a.appearance.rhVoiceOn() {
		t.Fatal("RHVoice voices must be enabled by default")
	}
	fake := &rhVoiceTestSpeech{voiceListSpeech: voiceListSpeech{"ru": "ru-1\tИрина\n"}}
	a.SetSystemSpeech(fake)
	if !fake.enabled || fake.calls != 1 {
		t.Fatalf("SetSystemSpeech enabled=%v calls=%d", fake.enabled, fake.calls)
	}
	off := false
	if err := a.SetAppearance(Appearance{Deck: "atlas", Size: "normal", RHVoice: &off}); err != nil {
		t.Fatal(err)
	}
	if fake.enabled || fake.calls != 2 {
		t.Fatalf("turning RHVoice off: enabled=%v calls=%d", fake.enabled, fake.calls)
	}
	if err := a.SetAppearance(Appearance{Deck: "atlas", Size: "normal", RHVoice: &off}); err != nil {
		t.Fatal(err)
	}
	if fake.calls != 2 {
		t.Fatalf("same preference changed speech again: calls=%d", fake.calls)
	}
	next := &rhVoiceTestSpeech{voiceListSpeech: voiceListSpeech{"ru": "ru-1\tИрина\n"}}
	a.SetSystemSpeech(next)
	if next.enabled || next.calls != 1 {
		t.Fatalf("new synthesizer got enabled=%v calls=%d", next.enabled, next.calls)
	}
	a.Close()

	b := New(dir)
	if b.appearance.rhVoiceOn() || b.Status().Appearance.RHVoice == nil || *b.Status().Appearance.RHVoice {
		t.Fatalf("RHVoice preference was not restored: %+v", b.Status().Appearance)
	}
	on := true
	if err := b.SetAppearance(Appearance{Deck: "atlas", Size: "normal", RHVoice: &on}); err != nil {
		t.Fatal(err)
	}
	b.Close()

	c := New(dir)
	defer c.Close()
	if !c.appearance.rhVoiceOn() || c.Status().Appearance.RHVoice == nil || !*c.Status().Appearance.RHVoice {
		t.Fatalf("enabled RHVoice preference was not restored: %+v", c.Status().Appearance)
	}
}
