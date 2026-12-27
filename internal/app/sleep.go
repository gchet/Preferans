package app

import (
	"fmt"
	"time"
)

// Сон Android-версии. Приложение в фоне без партии и без собравшихся игроков ничего полезного не делает, но лобби,
// опрос комнаты и резервация у relay продолжают ходить в сеть (в партии 06.12 всю ночь после игры, а ntfy весь вечер
// отвечал 429). Поэтому после sleepSoftDelay без занятий лобби и опрос комнаты замолкают (мелкий сон), а ещё через
// sleepDeepDelay сетевой узел закрывается совсем (глубокий сон; отключается в настройках подключения). Просыпается
// устройство при возвращении приложения на экран. На ПК оболочка о фоне не сообщает (SetForeground не вызывается),
// поэтому там сна нет.
var (
	sleepSoftDelay = 10 * time.Minute
	sleepDeepDelay = 30 * time.Minute // отсчитывается от начала мелкого сна
	sleepPoll      = 30 * time.Second // как часто спящее лобби проверяет, не пора ли глубже или проснуться
)

const (
	sleepAwake = 0
	sleepSoft  = 1
	sleepDeep  = 2
)

// SetForeground сообщает, на экране ли приложение (вызывает оболочка Android в onResume/onPause). Первое обращение
// включает сон. Возвращение на экран будит устройство.
func (a *App) SetForeground(on bool) {
	a.mu.Lock()
	a.sleepEnabled = true
	a.sleepBackground = !on
	a.sleepIdleSince = time.Time{}
	a.mu.Unlock()
	if on {
		a.wake("приложение на экране")
	}
}

// sleepBusyLocked: есть ли занятие, ради которого связь нужна в фоне, — партия, собравшиеся в комнате игроки или недавние события комнаты.
func (a *App) sleepBusyLocked(now time.Time) bool {
	if len(a.peers) > 0 || (a.saved.Table != "" && !savedFinished(a.saved)) {
		return true
	}
	if r := a.rooms.room; r != nil && now.Sub(a.rooms.activity) < sleepSoftDelay {
		online := 0
		for _, m := range r.Members {
			if m.Online {
				online++
			}
		}
		return online > 1
	}
	return false
}

// sleepStep вызывается лобби перед каждым опросом: переводит устройство в мелкий и глубокий сон и сообщает, спит ли оно.
func (a *App) sleepStep() bool {
	now := time.Now()
	a.mu.Lock()
	if !(a.sleepEnabled && a.sleepBackground && !a.sleepBusyLocked(now)) {
		a.sleepIdleSince = time.Time{}
		a.mu.Unlock()
		a.wake("появилось занятие или приложение на экране")
		return false
	}
	if a.sleepIdleSince.IsZero() {
		a.sleepIdleSince = now
	}
	idle := now.Sub(a.sleepIdleSince)
	deepOn := a.appearance.deepSleepOn()
	lvl := a.sleepLvl.Load()
	next := lvl
	if lvl < sleepSoft && idle >= sleepSoftDelay {
		next = sleepSoft
	}
	if lvl < sleepDeep && next >= sleepSoft && deepOn && idle >= sleepSoftDelay+sleepDeepDelay {
		next = sleepDeep
	}
	if next != lvl {
		a.sleepLvl.Store(next)
	}
	a.mu.Unlock()
	if next != lvl {
		if next == sleepSoft {
			a.p2pLog(fmt.Sprintf("сон: приложение в фоне и занятий нет уже %d мин — лобби, маячки локальной сети и опрос комнаты остановлены", int(idle/time.Minute)))
			if node := a.currentNode(); node != nil {
				node.PauseLAN(true)
			}
		} else {
			a.p2pLog("сон: глубокий — сетевой узел закрыт (отключается в настройках подключения); проснётся при возвращении на экран")
			a.closeNodeForSleep()
		}
	}
	return next > sleepAwake
}

// wake прекращает сон; сеть и лобби оживают сразу, а не по расписанию.
func (a *App) wake(why string) {
	if a.sleepLvl.Swap(sleepAwake) == sleepAwake {
		return
	}
	a.mu.Lock()
	a.sleepIdleSince = time.Time{}
	a.rooms.failures, a.rooms.retryAt = 0, time.Time{}
	if a.lobbyEnabled && !a.lobbyReady {
		a.lobbyGatherSince = time.Now() // сбор уже завершён — не показываем его заново после сна
	}
	a.mu.Unlock()
	a.p2pLog("сон: устройство проснулось: " + why)
	select {
	case a.lobbyKick <- struct{}{}:
	default:
	}
	go a.roomTick()
}