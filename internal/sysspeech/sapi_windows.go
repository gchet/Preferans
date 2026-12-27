//go:build windows

// Package sysspeech speaks with the voices installed in Windows (SAPI).
package sysspeech

import (
	"errors"
	"os"
	"runtime"
	"sync"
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
	mu    sync.Mutex // one COM call at a time
	known map[string]voiceCheck
}

type voiceCheck struct {
	ok bool
	at time.Time
}

// New returns the synthesizer of this system.
func New() *Speech { return &Speech{known: map[string]voiceCheck{}} }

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

// tokens lists the installed voices of a language; the caller releases them.
func tokens(language string) []*ole.IDispatch {
	var out []*ole.IDispatch
	for _, category := range []string{oneCoreVoices, sapiVoices} {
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
		if len(out) > 0 {
			break // the same voices are often listed in both categories
		}
	}
	return out
}

// HasVoice is cached: a voice added in the settings is noticed within a minute.
func (s *Speech) HasVoice(language string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k, ok := s.known[language]; ok && time.Since(k.at) < recheck {
		return k.ok
	}
	found := false
	_ = com(func() error {
		list := tokens(language)
		found = len(list) > 0
		for _, t := range list {
			t.Release()
		}
		return nil
	})
	s.known[language] = voiceCheck{found, time.Now()}
	return found
}

// Synthesize writes the text into a temporary WAV file and returns it.
func (s *Speech) Synthesize(text, language string, variant int) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.CreateTemp("", "preferans-voice-*.wav")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	_ = f.Close()
	defer os.Remove(path)
	variant = max(variant, 0)
	err = com(func() error {
		list := tokens(language)
		defer func() {
			for _, t := range list {
				t.Release()
			}
		}()
		if len(list) == 0 {
			return errors.New("no system voice for " + language)
		}
		voice, err := create("SAPI.SpVoice")
		if err != nil {
			return err
		}
		defer voice.Release()
		if _, err = oleutil.PutPropertyRef(voice, "Voice", list[variant%len(list)]); err != nil {
			return err
		}
		// Bots that share one voice differ by their pace.
		if _, err = oleutil.PutProperty(voice, "Rate", []int{0, 1, -1}[variant%3]); err != nil {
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
		if _, err = oleutil.PutPropertyRef(voice, "AudioOutputStream", stream); err != nil {
			_, _ = oleutil.CallMethod(stream, "Close")
			return err
		}
		_, err = oleutil.CallMethod(voice, "Speak", text, textIsNotXML)
		_, closeErr := oleutil.CallMethod(stream, "Close")
		return errors.Join(err, closeErr)
	})
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}
