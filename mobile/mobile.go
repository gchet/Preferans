// Package mobile exposes only gomobile-compatible primitives to the Android shell.
package mobile

import "preferans/locales"

import (
	"path/filepath"
	"preferans/internal/app"
	"preferans/web"
	"sync"

	_ "time/tzdata" // база часовых поясов: на Android её нет в виде, доступном Go
)

var mu sync.Mutex
var stop func()
var address string

// SecretCipher is implemented by the Android shell with Android Keystore.
type SecretCipher interface {
	Seal(string) (string, error)
	Open(string) (string, error)
}

var secretCipher SecretCipher

// SystemSpeech is implemented by the Android shell with TextToSpeech.
type SystemSpeech interface {
	HasVoice(language string) bool
	Voices(language string) string
	Synthesize(text, language, voice string, variant int) ([]byte, error)
	SetRHVoice(enabled bool)
}

var systemSpeech SystemSpeech

func SetSystemSpeech(speech SystemSpeech) {
	mu.Lock()
	systemSpeech = speech
	a := current
	mu.Unlock()
	if a != nil {
		a.SetSystemSpeech(speech)
	}
}

func SetSecretCipher(cipher SecretCipher) { mu.Lock(); defer mu.Unlock(); secretCipher = cipher }

// SetTimeZone передаёт часовой пояс Android (TimeZone.getDefault): без него время в журнале шло бы по UTC.
// Вызывается до Start.
func SetTimeZone(name string, offsetSeconds int) { app.SetLocalZone(name, offsetSeconds) }

// NetworkChanged вызывается Android при возврате приложения из фона и при появлении сети: быстрое восстановление связи.
func NetworkChanged() {
	mu.Lock()
	a := current
	mu.Unlock()
	if a != nil {
		a.NetworkChanged()
	}
}

// SetForeground сообщает, на экране ли приложение (Android: onResume/onPause). Без этого сна нет; в фоне без партии
// устройство засыпает, возвращение на экран его будит. Вызывать до NetworkChanged.
func SetForeground(on bool) {
	mu.Lock()
	a := current
	mu.Unlock()
	if a != nil {
		a.SetForeground(on)
	}
}

var current *app.App
var pendingKind string
var pendingValidated bool
var pendingVPN string
var pendingPhysical string

// SetPhysicalAddresses сообщает частные адреса реальных сетей устройства (Wi-Fi, Ethernet) через запятую: на Android ядро не
// видит интерфейсов, а при VPN как сети по умолчанию или Wi-Fi без интернета адрес локальной сети иначе не узнать.
func SetPhysicalAddresses(csv string) {
	mu.Lock()
	pendingPhysical = csv
	a := current
	mu.Unlock()
	if a != nil {
		a.SetPhysicalAddresses(csv)
	}
}

// SetVPNAddresses сообщает адреса VPN-сетей устройства через запятую (NetGuard и др.): они исключаются из локальных
// адресов для приглашений и объявлений. Пустая строка — VPN нет.
func SetVPNAddresses(csv string) {
	mu.Lock()
	pendingVPN = csv
	a := current
	mu.Unlock()
	if a != nil {
		a.SetVPNAddresses(csv)
	}
}

// SetNetworkKind передаёт тип основной сети Android («wifi», «cellular», «ethernet», «vpn», через «+», либо «none»)
// и признак, что доступ в интернет подтверждён системой. Нужен только для журнала. Может прийти до Start.
func SetNetworkKind(kind string, validated bool) {
	mu.Lock()
	pendingKind, pendingValidated = kind, validated
	a := current
	mu.Unlock()
	if a != nil {
		a.SetNetworkKind(kind, validated)
	}
}

func Start(dataDir string) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	if stop != nil {
		return address, nil
	}
	a := app.New(dataDir)
	a.SetSecretCipher(secretCipher)
	if systemSpeech != nil {
		a.SetSystemSpeech(systemSpeech)
	}
	if err := a.SetLogFile(filepath.Join(dataDir, "preferans.log")); err != nil {
		a.Close()
		return "", locales.Errorf("go.mobile.mobile.text001", err)
	}
	a.EnableLobby() // публичное лобби: игроки ничего не вводят
	url, close, e := app.Serve(a, web.Files())
	if e != nil {
		a.Close()
		return "", e
	}
	stop = close
	address = url
	current = a
	if pendingKind != "" {
		a.SetNetworkKind(pendingKind, pendingValidated)
	}
	if pendingVPN != "" {
		a.SetVPNAddresses(pendingVPN)
	}
	if pendingPhysical != "" {
		a.SetPhysicalAddresses(pendingPhysical)
	}
	return url, nil
}
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if stop != nil {
		stop()
		stop = nil
		current = nil
		address = ""
	}
}
