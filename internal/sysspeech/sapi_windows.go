//go:build windows

// Package sysspeech speaks with the voices installed in Windows (SAPI).
package sysspeech

import (
	"errors"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

const (
	// Voices added through the Windows settings live in the OneCore category only.
	oneCoreVoices = `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Speech_OneCore\Voices`
	sapiVoices    = `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Speech\Voices`

	format22kHz16bitMono = 22
	createForWrite       = 3
	textIsNotXML         = 16
	recheck              = time.Minute
)

// SAPI language attributes (hexadecimal LCID).
var languageIDs = map[string][]string{"ru": {"419"}, "uk": {"422"}, "en": {"409", "809"}}

// Speech is safe for concurrent use.
type Speech struct {
	mu      sync.Mutex // one COM call at a time
	rhVoice bool       // the setting the caches and tokens were built with
	known   map[string]voiceCheck
	lists   map[string]voiceListCheck
	// wanted is the latest setting. It is read under mu, but written without it:
	// switching the option must not wait for a remark that is being synthesized.
	wanted atomic.Bool
}

type voiceCheck struct {
	ok bool
	at time.Time
}

type voiceEntry struct {
	id   string
	name string
}

type voiceListCheck struct {
	list []voiceEntry
	at   time.Time
}

// New returns the synthesizer of this system.
func New() *Speech {
	s := &Speech{rhVoice: true, known: map[string]voiceCheck{}, lists: map[string]voiceListCheck{}}
	s.wanted.Store(true)
	return s
}

// SetRHVoice enables an explicit search for the RHVoice SAPI 5 voices. When
// they are absent the synthesizer falls back to the usual OneCore/SAPI list.
func (s *Speech) SetRHVoice(enabled bool) { s.wanted.Store(enabled) }

// lock takes mu and applies the latest RHVoice setting, dropping stale caches.
func (s *Speech) lock() {
	s.mu.Lock()
	if wanted := s.wanted.Load(); wanted != s.rhVoice {
		s.rhVoice = wanted
		s.known = map[string]voiceCheck{}
		s.lists = map[string]voiceListCheck{}
	}
}

// com runs fn on a thread of its own with COM initialised; the thread ends with the goroutine.
func com(fn func() error) error {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
			var oe *ole.OleError
			if !errors.As(err, &oe) || oe.Code() > 1 {
				done <- err
				return
			}
		}
		defer ole.CoUninitialize()
		done <- fn()
	}()
	return <-done
}

func create(id string) (*ole.IDispatch, error) {
	unknown, err := oleutil.CreateObject(id)
	if err != nil {
		return nil, err
	}
	defer unknown.Release()
	return unknown.QueryInterface(ole.IID_IDispatch)
}

// RHVoice registers its SAPI 5 token enumerator under
// Voices\TokenEnums\RHVoice; the generated token ids contain that path.
const rhVoiceTokenPath = `\tokenenums\rhvoice\`

func isRHVoiceToken(id string) bool {
	return strings.Contains(strings.ToLower(id), rhVoiceTokenPath)
}

// enumerateTokens lists the voices of a category for a language; the caller releases them.
func enumerateTokens(category, language string) []*ole.IDispatch {
	var out []*ole.IDispatch
	for _, lcid := range languageIDs[language] {
		func() {
			c, err := create("SAPI.SpObjectTokenCategory")
			if err != nil {
				return
			}
			defer c.Release()
			if _, err = oleutil.CallMethod(c, "SetId", category, false); err != nil {
				return
			}
			v, err := oleutil.CallMethod(c, "EnumerateTokens", "Language="+lcid, "")
			if err != nil {
				return
			}
			list := v.ToIDispatch()
			defer list.Release()
			n, err := oleutil.GetProperty(list, "Count")
			if err != nil {
				return
			}
			for i := range int(n.Val) {
				if item, err := oleutil.CallMethod(list, "Item", i); err == nil {
					out = append(out, item.ToIDispatch())
				}
			}
		}()
	}
	return out
}

func sortTokens(list []*ole.IDispatch) {
	// Voices, default seat picks and the UI list share one stable order.
	sort.SliceStable(list, func(i, j int) bool {
		a, b := voiceEntryOf(list[i]), voiceEntryOf(list[j])
		if !strings.EqualFold(a.name, b.name) {
			return strings.ToLower(a.name) < strings.ToLower(b.name)
		}
		return a.id < b.id
	})
}

// tokens lists the installed voices of a language; the caller releases them.
// With RHVoice enabled, its own SAPI voices are tried before the system ones.
func (s *Speech) tokens(language string) []*ole.IDispatch {
	var prepared []*ole.IDispatch
	if s.rhVoice {
		prepared = enumerateTokens(sapiVoices, language)
		chosen := map[*ole.IDispatch]bool{}
		var filtered []*ole.IDispatch
		for _, token := range prepared {
			if isRHVoiceToken(voiceEntryOf(token).id) {
				filtered = append(filtered, token)
				chosen[token] = true
			}
		}
		if len(filtered) > 0 {
			for _, token := range prepared {
				if !chosen[token] {
					token.Release()
				}
			}
			sortTokens(filtered)
			return filtered
		}
	}
	oneCore := enumerateTokens(oneCoreVoices, language)
	if len(oneCore) > 0 {
		releaseTokens(prepared)
		sortTokens(oneCore)
		return oneCore
	}
	if len(prepared) > 0 {
		sortTokens(prepared)
		return prepared
	}
	sapi := enumerateTokens(sapiVoices, language)
	if len(sapi) > 0 {
		sortTokens(sapi)
		return sapi
	}
	return nil
}

func releaseTokens(list []*ole.IDispatch) {
	for _, t := range list {
		t.Release()
	}
}

func variantString(token *ole.IDispatch, method, property string) string {
	if method != "" {
		if v, err := oleutil.CallMethod(token, method); err == nil && v != nil {
			text := strings.TrimSpace(v.ToString())
			_ = v.Clear()
			if text != "" {
				return text
			}
		}
	}
	if property != "" {
		if v, err := oleutil.GetProperty(token, property); err == nil && v != nil {
			text := strings.TrimSpace(v.ToString())
			_ = v.Clear()
			return text
		}
	}
	return ""
}

var voiceTextReplacer = strings.NewReplacer("\t", " ", "\r", " ", "\n", " ")

func voiceEntryOf(token *ole.IDispatch) voiceEntry {
	id := variantString(token, "Id", "Id")
	if id == "" {
		id = variantString(token, "", "Id")
	}
	name := variantString(token, "GetDescription", "Description")
	if id == "" {
		id = name
	}
	if name == "" || strings.EqualFold(name, id) {
		name = id
		if i := strings.LastIndexAny(name, `\/`); i >= 0 && i+1 < len(name) {
			name = name[i+1:]
		}
	}
	return voiceEntry{id: voiceTextReplacer.Replace(id), name: voiceTextReplacer.Replace(name)}
}

// voiceListLocked returns the voices of a language; the caller holds s.mu.
func (s *Speech) voiceListLocked(language string) []voiceEntry {
	if c, ok := s.lists[language]; ok && time.Since(c.at) < recheck {
		return append([]voiceEntry(nil), c.list...)
	}
	var found []voiceEntry
	_ = com(func() error {
		list := s.tokens(language)
		defer releaseTokens(list)
		seen := map[string]bool{}
		for _, token := range list {
			entry := voiceEntryOf(token)
			if entry.id == "" || seen[entry.id] {
				continue
			}
			seen[entry.id] = true
			found = append(found, entry)
		}
		sort.SliceStable(found, func(i, j int) bool {
			return strings.ToLower(found[i].name) < strings.ToLower(found[j].name)
		})
		return nil
	})
	if s.lists == nil {
		s.lists = map[string]voiceListCheck{}
	}
	s.lists[language] = voiceListCheck{list: append([]voiceEntry(nil), found...), at: time.Now()}
	return found
}

// HasVoice is cached: a voice added in the settings is noticed within a minute.
func (s *Speech) HasVoice(language string) bool {
	s.lock()
	defer s.mu.Unlock()
	if k, ok := s.known[language]; ok && time.Since(k.at) < recheck {
		return k.ok
	}
	found := len(s.voiceListLocked(language)) > 0
	if s.known == nil {
		s.known = map[string]voiceCheck{}
	}
	s.known[language] = voiceCheck{ok: found, at: time.Now()}
	return found
}

// Voices returns the installed voices of a language as "id<TAB>name" lines.
func (s *Speech) Voices(language string) string {
	s.lock()
	defer s.mu.Unlock()
	list := s.voiceListLocked(language)
	var out strings.Builder
	for _, entry := range list {
		out.WriteString(entry.id)
		out.WriteByte('\t')
		out.WriteString(entry.name)
		out.WriteByte('\n')
	}
	return out.String()
}

// Synthesize writes the text into a temporary WAV file and returns it.
func (s *Speech) Synthesize(text, language, voice string, variant int) ([]byte, error) {
	s.lock()
	defer s.mu.Unlock()
	f, err := os.CreateTemp("", "preferans-voice-*.wav")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	_ = f.Close()
	defer os.Remove(path)
	variant = max(variant, 0)
	voice = strings.TrimSpace(voice)
	err = com(func() error {
		list := s.tokens(language)
		defer releaseTokens(list)
		if len(list) == 0 {
			return errors.New("no system voice for " + language)
		}
		selected := -1
		if voice != "" {
			for i, token := range list {
				entry := voiceEntryOf(token)
				if entry.id == voice || entry.name == voice {
					selected = i
					break
				}
			}
		}
		if selected < 0 {
			index := variant
			if variant > 0 {
				index = variant - 1
			}
			selected = index % len(list)
		}
		speaker, err := create("SAPI.SpVoice")
		if err != nil {
			return err
		}
		defer speaker.Release()
		if _, err = oleutil.PutPropertyRef(speaker, "Voice", list[selected]); err != nil {
			return err
		}
		// Bots that share one voice differ by their pace.
		if _, err = oleutil.PutProperty(speaker, "Rate", []int{0, 1, -1}[variant%3]); err != nil {
			return err
		}
		stream, err := create("SAPI.SpFileStream")
		if err != nil {
			return err
		}
		defer stream.Release()
		format, err := oleutil.GetProperty(stream, "Format")
		if err != nil {
			return err
		}
		fd := format.ToIDispatch()
		defer fd.Release()
		if _, err = oleutil.PutProperty(fd, "Type", format22kHz16bitMono); err != nil {
			return err
		}
		if _, err = oleutil.CallMethod(stream, "Open", path, createForWrite, false); err != nil {
			return err
		}
		if _, err = oleutil.PutPropertyRef(speaker, "AudioOutputStream", stream); err != nil {
			_, _ = oleutil.CallMethod(stream, "Close")
			return err
		}
		_, err = oleutil.CallMethod(speaker, "Speak", text, textIsNotXML)
		_, closeErr := oleutil.CallMethod(stream, "Close")
		return errors.Join(err, closeErr)
	})
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}
