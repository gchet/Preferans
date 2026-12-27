package app

import (
	"testing"
	"time"

	"preferans/internal/p2p"
)

// Смена сервиса комнат вне комнаты ждёт, пока новый ведущий продержится лучшим lobbyHostSettle: кратковременное
// появление relay-адресов у настольного узла не должно дёргать всех между сервисами.
func TestLobbyDefersHostSwitch(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	const self, other = "self", "other"
	ranked := []p2p.Announcement{{ID: other}}
	a.mu.Lock()
	a.lobbyEnabled = true
	a.mu.Unlock()
	if a.lobbyDeferSwitch(other, self, ranked, false) {
		t.Fatal("до выбора ведущего переключаемся сразу")
	}
	a.mu.Lock()
	a.lobbyReady = true
	a.mu.Unlock()
	if !a.lobbyDeferSwitch(other, self, ranked, false) {
		t.Fatal("первое появление нового ведущего вне комнаты откладывается")
	}
	if !a.lobbyDeferSwitch(other, self, ranked, false) {
		t.Fatal("до выдержки сервис не меняем")
	}
	a.mu.Lock()
	a.lobbyPrefSince = time.Now().Add(-lobbyHostSettle - time.Second)
	a.mu.Unlock()
	if a.lobbyDeferSwitch(other, self, ranked, false) {
		t.Fatal("после выдержки переключаемся на нового ведущего")
	}
	// Если новый ведущий пропал и появился снова, выдержка начинается заново.
	if !a.lobbyDeferSwitch(other, self, ranked, false) {
		t.Fatal("повторное появление ведущего снова откладывается")
	}
}

// Пока игрок в комнате, уже выбранный сервис комнат не меняем; исключение — отказ или исчезновение ведущего и переход
// своей комнаты к впервые избранному ведущему (см. TestLobbyMovesPlayerInRoomToElectedHost).
func TestLobbyDefersSwitchInRoom(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	const self, other = "self", "other"
	a.mu.Lock()
	a.lobbyEnabled = true
	a.lobbyReady = true
	a.rooms.config.Current = "room1"
	a.lobbyElected = true
	a.mu.Unlock()
	if !a.lobbyDeferSwitch(other, self, []p2p.Announcement{{ID: other}}, false) {
		t.Fatal("в комнате выбранный свой сервис не меняем")
	}
	if a.lobbyDeferSwitch(other, self, []p2p.Announcement{{ID: other}}, true) {
		t.Fatal("если ведущий перестал отвечать, переключаемся")
	}
	a.mu.Lock()
	a.lobbyElected = false // своя комната до первого выбора ведущего
	a.mu.Unlock()
	if a.lobbyDeferSwitch(other, self, []p2p.Announcement{{ID: other}}, false) {
		t.Fatal("своя комната до выбора ведущего переходит к избранному ведущему")
	}
	a.mu.Lock()
	a.lobbyHost = "host1"
	a.mu.Unlock()
	alive := []p2p.Announcement{{ID: other}, {ID: "host1"}}
	if !a.lobbyDeferSwitch(other, self, alive, false) {
		t.Fatal("в комнате на чужом сервисе ведущего не меняем")
	}
	if !a.lobbyDeferSwitch(other, self, alive, false) {
		t.Fatal("в комнате выдержка не требуется: просто остаёмся")
	}
	if a.lobbyDeferSwitch(other, self, []p2p.Announcement{{ID: other}}, false) {
		t.Fatal("если прежний ведущий пропал из живых объявлений, переключаемся сразу")
	}
}

// Возврат приложения на экран и смена сети не показывают «сбор игроков» заново, если лобби уже определено.
func TestNetworkChangedKeepsLobbyReady(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	a.mu.Lock()
	a.lobbyEnabled = true
	a.lobbyReady = true
	a.rooms.config.Current = "room1"
	a.lobbyGatherSince = time.Now().Add(-time.Minute)
	a.mu.Unlock()
	a.NetworkChanged()
	a.mu.Lock()
	if !a.lobbyReady || a.gatheringLocked() {
		a.mu.Unlock()
		t.Fatal("NetworkChanged не должен сбрасывать завершённый сбор игроков")
	}
	a.mu.Unlock()

	// Комнату убираем: wake запускает фоновый опрос комнаты, который не должен работать с каталогом после закрытия теста.
	a.mu.Lock()
	old := a.lobbyGatherSince
	a.rooms.config.Current = ""
	a.mu.Unlock()
	a.sleepLvl.Store(sleepDeep)
	a.wake("test")
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.lobbyReady || a.lobbyGatherSince != old {
		t.Fatal("пробуждение не должно сбрасывать завершённый сбор игроков")
	}
}
