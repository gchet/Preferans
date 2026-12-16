package app

import (
	"testing"
	"time"

	"preferans/internal/p2p"
)

// Кандидат, чей порт закрыт («connection refused»), у которого нет маячка и нового объявления, считается ушедшим и не
// задерживает создание комнат; вернувшийся с новым объявлением или маячком снова учитывается.
func TestLobbyPeerGone(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	now := time.Now()
	an := p2p.Announcement{V: 1, ID: "peer", At: now.Add(-30 * time.Second).Unix()}
	if a.lobbyPeerGone(an, nil) {
		t.Fatal("отказа не было: кандидат учитывается")
	}
	a.mu.Lock()
	a.lobbyRefused = map[string]time.Time{"peer": now.Add(-5 * time.Second)}
	a.mu.Unlock()
	if !a.lobbyPeerGone(an, nil) {
		t.Fatal("порт закрыт, маячка и нового объявления нет: ушёл")
	}
	if a.lobbyPeerGone(an, []p2p.Announcement{{ID: "peer"}}) {
		t.Fatal("маячок соседа есть: он в сети")
	}
	fresh := an
	fresh.At = now.Unix() // новое объявление после отказа
	if a.lobbyPeerGone(fresh, nil) {
		t.Fatal("после отказа он объявился заново: учитывается")
	}
	a.mu.Lock()
	a.lobbyRefused["peer"] = now.Add(-lobbyBlocking() - time.Minute)
	a.mu.Unlock()
	if a.lobbyPeerGone(an, nil) {
		t.Fatal("отказ давний: проверяем кандидата заново")
	}
}

// Время «недоступен уже N с» отсчитывается от последнего перехода в недоступность, а не от давнего прошлого.
func TestLobbyUnsettledSinceResets(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	a.setLobbyUnsettled(true)
	a.mu.Lock()
	first := a.lobbyUnsettledSince
	a.mu.Unlock()
	if first.IsZero() {
		t.Fatal("время начала не записано")
	}
	a.setLobbyUnsettled(false)
	a.mu.Lock()
	cleared := a.lobbyUnsettledSince.IsZero()
	a.mu.Unlock()
	if !cleared {
		t.Fatal("после выхода из недоступности отсчёт сбрасывается")
	}
	time.Sleep(5 * time.Millisecond)
	a.setLobbyUnsettled(true)
	a.mu.Lock()
	second := a.lobbyUnsettledSince
	a.mu.Unlock()
	if !second.After(first) {
		t.Fatal("новый отсчёт идёт с нового момента")
	}
}