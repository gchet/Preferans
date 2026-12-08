package app

import (
	"testing"
	"time"

	"preferans/internal/rooms"
)

func fastSleep(t *testing.T) {
	t.Helper()
	soft, deep := sleepSoftDelay, sleepDeepDelay
	sleepSoftDelay, sleepDeepDelay = 40*time.Millisecond, 40*time.Millisecond
	t.Cleanup(func() { sleepSoftDelay, sleepDeepDelay = soft, deep })
}

// Без сообщений оболочки о фоне (ПК) сна нет; в фоне без занятий — мелкий сон через sleepSoftDelay, затем глубокий:
// узел закрывается, а после возвращения на экран создаётся заново с тем же peer ID.
func TestSleepSoftThenDeepThenWake(t *testing.T) {
	fastSleep(t)
	a := New(t.TempDir())
	defer a.Close()
	time.Sleep(50 * time.Millisecond)
	if a.sleepStep() {
		t.Fatal("оболочка не сообщала о фоне: сна быть не должно")
	}
	node, err := a.p2pNode()
	if err != nil {
		t.Fatal(err)
	}
	id := node.ID()
	a.SetForeground(false)
	if a.sleepStep() || a.sleepLvl.Load() != sleepAwake {
		t.Fatal("сразу после ухода в фон устройство ещё бодрствует")
	}
	time.Sleep(50 * time.Millisecond)
	if !a.sleepStep() || a.sleepLvl.Load() != sleepSoft || a.currentNode() == nil {
		t.Fatalf("мелкий сон: узел должен жить, уровень %d", a.sleepLvl.Load())
	}
	time.Sleep(50 * time.Millisecond)
	if !a.sleepStep() || a.sleepLvl.Load() != sleepDeep || a.currentNode() != nil {
		t.Fatalf("глубокий сон: узел должен быть закрыт, уровень %d", a.sleepLvl.Load())
	}
	a.NetworkChanged() // смена сети в фоне спящее устройство не будит и не падает
	if a.sleepLvl.Load() != sleepDeep {
		t.Fatal("NetworkChanged разбудил спящее устройство")
	}
	a.SetForeground(true)
	if a.sleepLvl.Load() != sleepAwake {
		t.Fatal("возвращение на экран должно будить")
	}
	again, err := a.p2pNode()
	if err != nil || again.ID() != id || again == node {
		t.Fatalf("после сна нужен новый узел с тем же ID: %v %v", err, again != nil && again.ID() == id)
	}
}

// Партия, соединённые места и недавно оживлённая комната с двумя игроками не дают заснуть; отключённый глубокий сон
// оставляет узел жить.
func TestSleepBlockedByActivityAndDeepSleepCanBeOff(t *testing.T) {
	fastSleep(t)
	a := New(t.TempDir())
	defer a.Close()
	a.SetForeground(false)
	a.mu.Lock()
	a.peers[1] = &Link{}
	a.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	if a.sleepStep() {
		t.Fatal("есть соединённое место: заснуть нельзя")
	}
	a.mu.Lock()
	delete(a.peers, 1)
	a.rooms.room = &rooms.Room{Members: []rooms.Member{{ID: "a", Online: true}, {ID: "b", Online: true}}}
	a.rooms.activity = time.Now()
	a.mu.Unlock()
	if a.sleepStep() {
		t.Fatal("в комнате двое онлайн и она только что менялась: заснуть нельзя")
	}
	// комната давно затихла: мелкий сон наступает, глубокий выключен настройкой
	off := false
	a.mu.Lock()
	a.rooms.activity = time.Now().Add(-time.Hour)
	a.appearance.DeepSleep = &off
	a.mu.Unlock()
	a.sleepStep()
	time.Sleep(50 * time.Millisecond)
	a.sleepStep()
	time.Sleep(100 * time.Millisecond)
	if !a.sleepStep() || a.sleepLvl.Load() != sleepSoft {
		t.Fatalf("при выключенном глубоком сне остаётся мелкий: %d", a.sleepLvl.Load())
	}
}

func TestDeepSleepSettingDefaultsToOn(t *testing.T) {
	var p Appearance
	if !p.deepSleepOn() {
		t.Fatal("по умолчанию глубокий сон включён")
	}
	off := false
	p.DeepSleep = &off
	if p.deepSleepOn() {
		t.Fatal("настройка должна выключать глубокий сон")
	}
}