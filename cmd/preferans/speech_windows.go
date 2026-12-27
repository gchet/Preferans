//go:build windows

package main

import (
	"preferans/internal/app"
	"preferans/internal/sysspeech"
)

func setSystemSpeech(a *app.App) { a.SetSystemSpeech(sysspeech.New()) }
