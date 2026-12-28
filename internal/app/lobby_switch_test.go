package app

import (
	"testing"
	"time"

	"preferans/internal/p2p"
)

// Смена сервиса комнат ждёт, пока новый ведущий продержится лучшим lobbyHostSettle: кратковременное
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

// Игрок в комнате тоже переходит к лучшему ведущему, хотя и с выдержкой. Партия 27.12: двое вошли в «Север» на одном
// сервисе, двое на другом, и запрет смены сервиса в комнате не давал им собраться вместе.
func TestLobbySwitchesInRoomAfterSettle(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	const self, best, worse = "self", "best", "worse"
	a.mu.Lock()
	a.lobbyEnabled = true
	a.lobbyReady = true
	a.rooms.config.Current = "room1"
	a.mu.Unlock()
	for _, cur := range []string{"", worse} { // свой сервис и чужой
		a.mu.Lock()
		a.lobbyHost = cur
		a.mu.Unlock()
		alive := []p2p.Announcement{{ID: best}, {ID: worse}}
		if !a.lobbyDeferSwitch(best, self, alive, false) {
			t.Fatalf("сервис %q: первое появление лучшего ведущего откладывается", cur)
		}
		a.mu.Lock()
		a.lobbyPrefSince = time.Now().Add(-lobbyHostSettle - time.Second)
		a.mu.Unlock()
		if a.lobbyDeferSwitch(best, self, alive, false) {
			t.Fatalf("сервис %q: после выдержки игрок в комнате переходит к лучшему ведущему", cur)
		}
	}
	if a.lobbyDeferSwitch(best, self, []p2p.Announcement{{ID: best}, {ID: worse}}, true) {
		t.Fatal("если нынешний ведущий перестал отвечать, переключаемся сразу")
	}
	if a.lobbyDeferSwitch(best, self, []p2p.Announcement{{ID: best}}, false) {
		t.Fatal("если нынешний ведущий пропал из живых объявлений, переключаемся сразу")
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
