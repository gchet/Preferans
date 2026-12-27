package app

import "preferans/locales"

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"preferans/config"
	"preferans/internal/game"
	"preferans/internal/p2p"
	"preferans/internal/rooms"
	"preferans/internal/secrets"
	"preferans/internal/selfupdate"
	"preferans/internal/storage"
)

type Saved struct {
	Pending   *game.Command    `json:"pending,omitempty"`
	Room      string           `json:"room,omitempty"`
	PlayerIDs []string         `json:"playerIDs,omitempty"`
	State     *game.State      `json:"state,omitempty"`
	Keys      []string         `json:"keys,omitempty"`
	Joined    []bool           `json:"joined,omitempty"`
	Table     string           `json:"table,omitempty"`
	Seat      int              `json:"seat"`
	Key       string           `json:"key,omitempty"`
	View      *game.View       `json:"view,omitempty"`
	Deal      *game.DealRecord `json:"deal,omitempty"`
}
type Packet struct {
	ConnectionReasons map[int]string `json:"connectionReasons,omitempty"`
	Ack               string         `json:"ack,omitempty"`
	Name              string         `json:"name,omitempty"`
	Voice             *VoiceMessage  `json:"voice,omitempty"`
	Audio             *AudioBatch    `json:"audio,omitempty"`
	AIVoice           *AIVoice       `json:"aiVoice,omitempty"`
	AIRemark          *AIRemark      `json:"aiRemark,omitempty"`
	Payload           string         `json:"payload,omitempty"`
	Type              string         `json:"type"`
	Key               string         `json:"key,omitempty"`
	Nonce             string         `json:"nonce,omitempty"`
	Command           *game.Command  `json:"command,omitempty"`
	View              *game.View     `json:"view,omitempty"`
	Connected         []bool         `json:"connected,omitempty"`
	Error             string         `json:"error,omitempty"`
	Paused            bool           `json:"paused"`
}
type Link struct {
	ExitAck      chan struct{}
	LastSeen     time.Time
	AuthDeadline time.Time
	Peer         *p2p.Conn
	pmu          sync.Mutex
	audioQ       chan Packet // очередь кадров голоса к этому месту (под pmu)
	Nonce        string
	Auth         bool
	Accepted     bool
	Status       string
}
type App struct {
	connectionReasons   map[int]string
	debugInspection     *debugInspection
	debugBotPermit      string
	ai                  aiState
	secretCipher        secrets.Cipher
	speech              SystemSpeech // nil: only the cloud voice
	rooms               roomState
	roomControl         sync.Mutex
	voiceQueue          []VoiceEvent
	voiceSeq            uint64
	audioQueue          []AudioEvent
	audioSeq            uint64
	aiVoiceQueue        []AIVoiceEvent
	aiVoiceSeq          uint64
	diagnostic          bool
	mu                  sync.Mutex
	store               storage.Store
	config              storage.Store
	deals               storage.Store
	dealToken           string
	dealSealed          string
	dealCodes           map[string]string
	saved               Saved
	peers               map[int]*Link
	connected           []bool
	clientPaused        bool
	lastError           string
	logs                []string
	logFile             *os.File
	logPath             string
	logOverride         bool
	defaultLogPath      string
	updater             *selfupdate.Client
	update              updateState
	quit                func()
	lastClientError     string
	lastClientErrorAt   time.Time
	logCounted          *os.File
	logBytes            int64
	node                *p2p.Node
	nodeErr             error
	nodeOnce            sync.Once
	nodeMu              sync.Mutex   // охраняет node/nodeErr/nodeOnce; всегда берётся последним (под a.mu можно, наоборот нельзя)
	sleepLvl            atomic.Int32 // сон устройства: 0 бодрствует, 1 мелкий (лобби молчит), 2 глубокий (узел закрыт)
	sleepEnabled        bool         // под a.mu: оболочка сообщает о фоне (Android), сон возможен
	sleepBackground     bool         // под a.mu: приложение не на экране
	sleepIdleSince      time.Time    // под a.mu: с какого момента нет занятий, мешающих сну
	roomSvc             *rooms.Server
	roomSvcErr          error
	roomSvcOnce         sync.Once
	lobbyOnce           sync.Once
	p2pLogOnce          sync.Once
	p2pLogs             chan string
	lobbyHost           string               // peer ID сервиса, за которым следуем (пусто — собственный сервис)
	lobbySince          int64                // только для тестов: подмена времени установки
	lobbyMobile         bool                 // только для тестов: объявляться как мобильное устройство
	lobbyAnnounced      time.Time            // когда последний раз опубликовано объявление (только горутина лобби)
	logOnceAt           map[string]time.Time // не чаще раза в период для сообщений с одним ключом (a.mu)
	lobbySavedTry       time.Time            // последняя попытка связаться с запомненным ведущим (только горутина лобби)
	lobbyKick           chan struct{}        // внеочередной опрос лобби (после возврата сети)
	lobbyNote           string               // последнее записанное в журнал состояние лобби (чтобы не повторять)
	lobbyAddrs          string               // адреса relay из последнего объявления: при их смене объявляемся сразу (только горутина лобби)
	lobbyRetry          int                  // сколько опросов подряд лобби повторяется вне расписания (только горутина лобби)
	lobbyFails          map[string]int       // подряд неудачных обменов каталогами с кандидатом в ведущие (только горутина лобби)
	lobbyDiverged       bool                 // под a.mu: устройство сидит не на сервисе лучшего живого ведущего (тот ему недоступен)
	lobbyUnsettled      bool                 // под a.mu: часть живых кандидатов недоступна этому устройству, создавать комнаты нельзя
	lobbyEnabled        bool                 // под a.mu: публичное лобби включено
	lobbyStart          time.Time            // под a.mu: когда включено лобби (запуск приложения)
	lobbyReady          bool                 // под a.mu: лобби определило ведущего после запуска или смены сети
	lobbyGatherSince    time.Time            // под a.mu: с какого момента идёт сбор игроков (для предела ожидания)
	lobbyPrefID         string               // под a.mu: кандидат в ведущие, которому уступаем место после стабилизации
	lobbyPrefSince      time.Time            // под a.mu: с какого момента этот кандидат впереди по приоритету
	lobbyElected        bool                 // под a.mu: своё устройство выбрано ведущим среди других живых кандидатов
	lobbyUnsettledSince time.Time            // под a.mu: с какого момента часть живых игроков недоступна этому устройству
	lobbyRefused        map[string]time.Time // под a.mu: когда по адресам из объявления кандидата пришёл отказ «connection refused» (порт закрыт)
	lobbySkipWait       bool                 // под a.mu: игрок прервал ожидание сбора и сервиса комнат; сбрасывается при смене комнаты
	netKind             string               // под a.mu: тип сети, о котором сообщила оболочка (Android), для журнала
	lobbyBlockedTill    time.Time            // только горутина лобби: до этого момента объявления не публикуются (ntfy ответил 429)
	lobbySyncing        atomic.Bool          // идёт фоновый обмен каталогами с остальными кандидатами
	appearance          Appearance
	closed              chan struct{}
	once                sync.Once
}
type Status struct {
	ConnectionReasons map[int]string `json:"connectionReasons"`
	AIEnabled         bool           `json:"aiEnabled"`
	AIVoice           bool           `json:"aiVoice,omitempty"`
	AIControl         bool           `json:"aiControl,omitempty"`
	AIReview          *AIReview      `json:"aiReview,omitempty"`
	Update            *UpdateInfo    `json:"update,omitempty"`
	LogPath           string         `json:"logPath"`
	LogSize           int64          `json:"logSize"`
	LogPathOverride   bool           `json:"logPathOverride"`
	Room              *rooms.Room    `json:"room,omitempty"`
	RoomMode          bool           `json:"roomMode"`
	RoomLocal         bool           `json:"roomLocal"`
	RoomSelf          string         `json:"roomSelf"`
	RoomError         string         `json:"roomError"`
	RoomOnline        bool           `json:"roomOnline"`
	RoomGathering     bool           `json:"roomGathering"`
	RoomWait          string         `json:"roomWait"`
	RoomWaitSec       int            `json:"roomWaitSec"`
	RoomHeld          bool           `json:"roomHeld"`
	RoomHeldSec       int            `json:"roomHeldSec"`
	FreeSeats         int            `json:"freeSeats"`
	Current           bool           `json:"current"`
	View              *game.View     `json:"view"`
	Connected         []bool         `json:"connected"`
	Paused            bool           `json:"paused"`
	Error             string         `json:"error"`
	Host              bool           `json:"host"`
	Links             map[int]string `json:"links"`
	Appearance        Appearance     `json:"appearance"`
	DealTokenSet      bool           `json:"dealTokenSet"`
	Logs              []string       `json:"logs"`
}
type SaveInfo struct {
	ID    string   `json:"id"`
	Round int      `json:"round"`
	Stage string   `json:"stage"`
	Host  bool     `json:"host"`
	Names []string `json:"names"`
}

func New(dir string) *App {
	a := &App{store: storage.Store{Dir: filepath.Join(dir, "saves")}, config: storage.Store{Dir: dir}, deals: storage.Store{Dir: filepath.Join(dir, "deals")}, peers: map[int]*Link{}, closed: make(chan struct{}), lobbyKick: make(chan struct{}, 1), updater: selfupdate.New()}
	a.appearance = Appearance{Name: locales.Text("go.internal.app.app.text001"), Deck: "atlas", Size: "normal", LargeIndices: true, Back: "plaid"}
	var appearance Appearance
	if a.config.Load("appearance", &appearance) == nil {
		appearance.migrateDeck()
		if appearance.valid() {
			a.appearance = appearance
			if list, err := p2p.ParseNtfyServers(appearance.NtfyServers); err == nil {
				p2p.SetNtfyServers(list)
			}
		}
	}
	if runtime.GOOS == "windows" {
		a.logPath = a.appearance.LogPath
		if a.logPath != "" && !a.appearance.LogDisabled {
			if err := a.enableLogFile(a.logPath); err != nil {
				a.lastError = err.Error()
			}
		}
	}
	a.initRooms()
	a.secretCipher = secrets.Platform()
	a.initAI()
	a.initDeals()
	go a.botLoop()
	return a
}
func (a *App) Close() {
	a.once.Do(func() {
		close(a.closed)
		a.mu.Lock()
		a.cancelAILocked()
		a.rooms.generation++
		acks := a.notifyExitLocked()
		a.mu.Unlock()
		waitExitAcks(acks)
		a.mu.Lock()
		a.disconnectLocked()
		if a.logFile != nil {
			_ = a.logFile.Close()
			a.logFile = nil
		}
		a.mu.Unlock()
		if n := a.currentNode(); n != nil {
			n.Close()
		}
	})
}

// SetLogFile enables an append-only diagnostic log. It is intentionally
// configured by the native shell; it takes priority over the saved path.
func (a *App) SetLogFile(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	a.mu.Lock()
	a.logPath = path
	a.logOverride = true
	disabled := a.appearance.LogDisabled
	a.mu.Unlock()
	if disabled {
		return nil
	}
	return a.enableLogFile(path)
}

func openLogFile(path string) (*os.File, error) {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, locales.Errorf("go.internal.app.app.text002", err)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, locales.Errorf("go.internal.app.app.text003", path, err)
	}
	return f, nil
}

func (a *App) enableLogFile(path string) error {
	f, err := openLogFile(path)
	if err != nil {
		return err
	}
	a.mu.Lock()
	if a.appearance.LogDisabled {
		a.mu.Unlock()
		_ = f.Close()
		return nil
	}
	old := a.logFile
	a.logFile = f
	a.logLocked(locales.Text("go.internal.app.app.text004"), Version, runtime.GOOS, runtime.GOARCH, "libp2p")
	a.logZoneLocked()
	a.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	return nil
}

// SetLogEnabled toggles writing the diagnostic trace to the configured file.
// The in-memory trace shown by the UI remains available in either mode.
func (a *App) SetLogEnabled(enabled bool) error {
	a.mu.Lock()
	oldDisabled := a.appearance.LogDisabled
	a.appearance.LogDisabled = !enabled
	if err := a.config.Save("appearance", a.appearance); err != nil {
		a.appearance.LogDisabled = oldDisabled
		a.mu.Unlock()
		return err
	}
	path := a.logPath
	if !enabled {
		old := a.logFile
		a.logFile = nil
		a.mu.Unlock()
		if old != nil {
			_ = old.Close()
		}
		return nil
	}
	a.mu.Unlock()
	if path == "" {
		return nil
	}
	return a.enableLogFile(path)
}
func (a *App) disconnectLocked() {
	a.cancelAILocked()
	a.voiceQueue = nil
	a.audioQueue = nil
	a.aiVoiceQueue = nil
	a.aiVoiceSeq = 0
	for _, l := range a.peers {
		go l.close()
	}
	a.peers = map[int]*Link{}
	a.connected = nil
	a.connectionReasons = nil
}
func (a *App) pausedLocked() bool {
	if a.saved.State == nil {
		if savedFinished(a.saved) {
			return false
		}
		return a.clientPaused
	}
	if a.saved.State.Stage == "lobby" || a.saved.State.Stage == "finished" {
		return false
	}
	if a.saved.State.ManualPaused {
		return true
	}
	if a.ai.review != nil && a.ai.review.table == a.saved.State.ID {
		return true
	}
	for _, c := range a.connected {
		if !c {
			return true
		}
	}
	return false
}
func (a *App) statusLocked() Status {
	if a.syncPauseLocked() {
		a.broadcastLocked()
	}
	s := Status{Current: a.saved.Table != "", Connected: append([]bool{}, a.connected...), Paused: a.pausedLocked(), Error: a.lastError, Host: a.saved.State != nil, Links: map[int]string{}}
	s.AIEnabled = a.aiEnabledLocked()
	s.AIVoice = a.aiVoiceAvailableLocked()
	s.AIControl = a.aiControlLocked()
	s.Update = a.updateStatusLocked()
	s.LogPath, s.LogPathOverride = a.logPath, a.logOverride
	s.LogSize = a.logSizeLocked()
	s.AIReview = a.aiReviewSnapshotLocked()
	s.Appearance = a.appearance
	s.DealTokenSet = a.dealToken != "" || a.dealSealed != ""
	s.RoomMode = true
	s.RoomLocal = a.rooms.config.Current == localRoomID
	if s.RoomLocal {
		a.updateLocalRoomLocked()
	}
	s.RoomSelf = a.rooms.identity()
	s.Room = cloneRoom(a.rooms.room)
	s.RoomError = a.rooms.err
	s.RoomGathering = a.gatheringLocked()
	s.RoomOnline = time.Since(a.rooms.seen) < time.Duration(config.Interface.RoomOnlineTimeoutMs)*time.Millisecond
	if s.RoomLocal {
		s.RoomOnline = true
	}
	s.RoomWait, s.RoomWaitSec = a.roomWaitLocked(s.RoomGathering, s.RoomOnline)
	s.RoomHeld, s.RoomHeldSec = a.roomHeldLocked()
	s.Logs = append([]string(nil), a.logs...)
	s.FreeSeats = len(a.freeSeatsLocked())
	if a.saved.State != nil {
		v := a.viewWithAILocked(0)
		s.View = &v
	} else {
		s.View = a.saved.View
	}
	for p, l := range a.peers {
		s.Links[p] = l.Status
	}
	s.ConnectionReasons = a.connectionReasonsLocked()
	return s
}
func (a *App) Status() Status { a.mu.Lock(); defer a.mu.Unlock(); return a.statusLocked() }

// logLocked keeps a short, password-free connection trace for the UI.
func (a *App) logLocked(format string, args ...any) {
	line := fmt.Sprintf("%s  %s", time.Now().Format("2006-01-02 15:04:05.000"), fmt.Sprintf(format, args...))
	a.logs = append(a.logs, line)
	if len(a.logs) > 240 {
		a.logs = a.logs[len(a.logs)-240:]
	}
	a.writeLogLineLocked(line)
}

func (a *App) DeleteSave(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if id == a.saved.Table {
		return locales.Errorf("go.internal.app.app.text005")
	}
	return a.store.Delete(id)
}

// Previously joined humans keep their seats even while disconnected.
func (a *App) freeSeatsLocked() []int {
	var seats []int
	if a.saved.State == nil || a.saved.State.Stage != "lobby" {
		return seats
	}
	for i, p := range a.saved.State.Players {
		if i < len(a.saved.PlayerIDs) && a.saved.PlayerIDs[i] != "" {
			continue // Room participants keep their seat while establishing a connection.
		}
		if i > 0 && !p.Bot && !a.connected[i] && !a.saved.Joined[i] {
			seats = append(seats, i)
		}
	}
	return seats
}

func (a *App) FillBots() (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.saved.State == nil || a.saved.State.Stage != "lobby" {
		return 0, locales.Errorf("go.internal.app.app.text006")
	}
	seats := a.freeSeatsLocked()
	if len(seats) == 0 {
		return 0, nil
	}
	sv := a.saved
	sv.State = sv.State.Clone()
	sv.Keys = append([]string{}, sv.Keys...)
	for _, i := range seats {
		sv.State.Players[i] = game.Player{Name: locales.Format("go.internal.app.app.text007", i), Bot: true, Ready: true}
		sv.Keys[i] = game.ID()
	}
	sv.State.Revision++
	if err := a.store.Save(sv.State.ID, sv); err != nil {
		return 0, err
	}
	a.saved = sv
	for _, i := range seats {
		if l := a.peers[i]; l != nil {
			delete(a.peers, i)
			go l.close()
		}
		a.connected[i] = true
	}
	a.broadcastLocked()
	return len(seats), nil
}
func (a *App) List() ([]SaveInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ids, e := a.store.IDs()
	if e != nil {
		return nil, e
	}
	out := []SaveInfo{}
	for _, id := range ids {
		var s Saved
		if a.store.Load(id, &s) != nil {
			continue
		}
		// Guest saves retain their rejoin keys on disk, but are not resumable
		// games in the host's list. Finished games are also hidden.
		if s.State == nil || s.State.Stage == "finished" {
			continue
		}
		if (s.Room == localRoomID) != (a.rooms.config.Current == localRoomID) {
			continue
		}
		i := SaveInfo{ID: id, Host: true, Round: s.State.Round, Stage: s.State.Stage}
		for _, p := range s.State.Players {
			i.Names = append(i.Names, p.Name)
		}
		out = append(out, i)
	}
	return out, nil
}
func (a *App) Create(n, target int, name string, bots bool) error {
	s, e := game.New(n, target)
	if e != nil {
		return e
	}
	a.mu.Lock()
	if a.appearance.TableRules != nil {
		r := *a.appearance.TableRules
		r.PassPrices = append([]int{}, r.PassPrices...)
		s.Rules = &r
	}
	a.mu.Unlock()
	if name != "" {
		s.Players[0].Name = name
	}
	for i := 1; i < n; i++ {
		if bots {
			s.Players[i] = game.Player{Name: locales.Format("go.internal.app.app.text008", i), Bot: true, Ready: true}
		}
	}
	sv := Saved{State: s, Keys: make([]string, n), Joined: make([]bool, n), Table: s.ID}
	for i := range sv.Keys {
		sv.Keys[i] = game.ID()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if e = a.store.Save(s.ID, sv); e != nil {
		return e
	}
	a.disconnectLocked()
	a.saved = sv
	a.connected = make([]bool, n)
	for i, p := range s.Players {
		a.connected[i] = i == 0 || p.Bot
	}
	a.lastError = ""
	return nil
}
func (a *App) Resume(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	var s Saved
	if e := a.store.Load(id, &s); e != nil {
		return e
	}
	if s.State != nil {
		if s.State.Version != game.RulesVersion || len(s.Keys) != len(s.State.Players) || len(s.Joined) != len(s.Keys) {
			return locales.Errorf("go.internal.app.app.text009")
		}
	}
	a.disconnectLocked()
	a.saved = s
	a.lastError = ""
	if s.State != nil {
		if a.updateBotNamesLocked(s.State) {
			s.State.Revision++
			_ = a.store.Save(s.State.ID, s)
		}
		a.connected = make([]bool, len(s.State.Players))
		for i, p := range s.State.Players {
			a.connected[i] = i == 0 || p.Bot
		}
	} else {
		a.clientPaused = true
	}
	return nil
}
func (a *App) Leave() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.disconnectLocked()
	a.saved = Saved{}
	a.lastError = ""
}
func (a *App) commandLocked(c game.Command) error {
	return a.commandFromLocked(c, commandOrigin{Source: game.SourceHuman})
}
func (a *App) commandFromLocked(c game.Command, origin commandOrigin) error {
	a.syncPauseLocked()
	pauseCommand := c.Action == "pause" || c.Action == "resume-play" || c.Action == "short-pause"
	if a.saved.State == nil {
		l := a.peers[0]
		if l == nil {
			return locales.Errorf("go.internal.app.app.text013")
		}
		if a.pausedLocked() && !pauseCommand {
			return locales.Errorf("go.internal.app.app.text014")
		}
		c.Seat = a.saved.Seat
		if a.saved.Pending != nil && a.saved.Pending.ID != c.ID {
			return locales.Errorf("go.internal.app.app.text015")
		}
		a.saved.Pending = &c
		if e := a.store.Save(a.saved.Table, a.saved); e != nil {
			return e
		}
		return l.send(Packet{Type: "command", Command: &c})
	}
	s := a.saved.State
	if a.pausedLocked() && !pauseCommand {
		return locales.Errorf("go.internal.app.app.text016")
	}
	if c.Action == "start" {
		for _, v := range a.connected {
			if !v {
				return locales.Errorf("go.internal.app.app.text017")
			}
		}
	}
	next, e := game.Apply(s, c, nil)
	if e != nil {
		return e
	}
	if next == s {
		a.broadcastLocked()
		return nil
	}
	sv := a.saved
	var finalized *game.DealRecord
	mode := a.dealSaveMode()
	if mode == "off" {
		sv.Deal = nil
	} else if next.Stage == "auction" && (c.Action == "start" || c.Action == "next") {
		sv.Deal = game.NewDealRecord(next)
	} else if sv.Deal != nil {
		service := game.DealServiceAction(c.Action)
		reachedRound := next.Stage == "round" || next.Stage == "finished"
		if !service || (!sv.Deal.Complete && reachedRound) {
			rec := sv.Deal.Clone()
			if !service {
				source := origin.Source
				if source == "" {
					source = game.SourceHuman
				}
				rec.AddEvent(s, c, game.DealEventInfo{Source: source, Model: origin.Model, Why: origin.Why, Search: origin.Search})
			}
			if !rec.Complete && reachedRound {
				rec.Finalize(next)
				finalized = rec
			}
			sv.Deal = rec
		}
	}
	sv.State = next
	if e = a.store.Save(next.ID, sv); e != nil {
		return locales.Errorf("go.internal.app.app.text018", e)
	}
	a.saved = sv
	if c.Action == "resume-play" {
		a.debugInspection = nil
	}
	a.syncPauseLocked()
	a.lastError = ""
	a.observeConversationLocked(s, next, c.Action)
	if finalized != nil && mode == "all" {
		if err := a.saveDealLocked(finalized); err != nil {
			a.lastError = locales.Text("go.internal.app.deals.text003") + err.Error()
			a.logLocked("%s", a.lastError)
		} else {
			a.maybeAutoUploadLocked(finalized)
		}
	}
	a.broadcastLocked()
	return nil
}
func (a *App) Command(c game.Command) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.saved.State != nil {
		c.Seat = 0
	}
	return a.commandLocked(c)
}
func (a *App) broadcastLocked() {
	if a.saved.State == nil {
		return
	}
	a.syncPauseLocked()
	for seat, l := range a.peers {
		if !l.Auth {
			continue
		}
		v := a.viewWithAILocked(seat)
		e := l.send(Packet{Type: "view", View: &v, Connected: a.connected, Paused: a.pausedLocked(), ConnectionReasons: a.connectionReasonsLocked()})
		if e != nil {
			l.Status = "disconnected"
			a.rememberConnectionLossLocked(seat, l)
			a.connected[seat] = false
		}
	}
}
func (a *App) botLoop() {
	tick := time.NewTicker(time.Duration(config.Interface.BotTickIntervalMs) * time.Millisecond)
	defer tick.Stop()
	var trickKey string
	var trickSince time.Time
	var talonKey string
	var talonSince time.Time
	for {
		select {
		case <-a.closed:
			return
		case <-tick.C:
			a.mu.Lock()
			if a.syncPauseLocked() {
				a.broadcastLocked()
			}
			s := a.saved.State
			// A short pause ends by itself: the player who started it resumes the game.
			if s != nil && s.ManualPaused && s.PauseUntil > 0 && time.Now().UnixMilli() >= s.PauseUntil {
				if e := a.commandLocked(game.Command{ID: game.ID(), Seat: s.PausedBy, Revision: s.Revision, Action: "resume-play"}); e != nil {
					a.lastError = e.Error()
				}
				s = a.saved.State
			}
			if s != nil && s.Stage == "round" && s.FinishDue() && !a.pausedLocked() {
				if e := a.commandLocked(game.Command{ID: game.ID(), Seat: 0, Revision: s.Revision, Action: "expire"}); e != nil {
					a.lastError = e.Error()
				}
				s = a.saved.State
			}
			if s != nil && (s.Stage == "trick" || s.Stage == "round") && !a.pausedLocked() {
				key := fmt.Sprintf("%s/%d", s.ID, s.Revision)
				if key != trickKey {
					trickKey = key
					trickSince = time.Now()
				}
				if time.Since(trickSince) >= time.Duration(config.Interface.NextTrickDelayMs)*time.Millisecond {
					action := "collect"
					if s.Stage == "round" {
						action = "next"
					}
					if e := a.commandLocked(game.Command{ID: game.ID(), Seat: 0, Revision: s.Revision, Action: action}); e != nil {
						a.lastError = e.Error()
					}
				}
			} else {
				trickKey = ""
			}
			a.checkAIRequestLocked()
			if s != nil && !a.pausedLocked() && s.Stage != "lobby" && s.Stage != "round" && s.Stage != "finished" && s.Stage != "trick" {
				p := s.Actor()
				if p >= 0 && s.Players[p].Bot {
					// The winner of the auction picks up the talon in plain sight: the others get time to see it
					// before the bot discards and declares (a six of spades may start the play at once).
					wait := false
					if s.Stage == "discard" {
						if key := fmt.Sprintf("%s/%d", s.ID, s.Revision); key != talonKey {
							talonKey = key
							talonSince = time.Now()
						}
						wait = time.Since(talonSince) < time.Duration(config.Interface.BotTalonDelayMs)*time.Millisecond
					}
					if !wait {
						a.botActionLocked(s, p)
					}
				}
			}
			a.mu.Unlock()
		}
	}
}
func (a *App) receiveHost(seat int, l *Link, b []byte) {
	var p Packet
	if e := json.Unmarshal(b, &p); e != nil {
		a.mu.Lock()
		a.logLocked(locales.Text("go.internal.app.app.text019"), seat+1, e)
		a.mu.Unlock()
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.peers[seat] != l || a.saved.State == nil {
		return
	}
	if a.receiveExitLocked(seat, l, p) {
		return
	}
	if p.Type == "hello" {
		if p.Key != a.saved.Keys[seat] || p.Nonce != l.Nonce {
			a.logLocked(locales.Text("go.internal.app.app.text020"), seat+1)
			_ = l.send(Packet{Type: "error", Error: locales.Text("go.internal.app.app.text021")})
			return
		}
		sv := a.saved
		sv.Joined = append([]bool{}, sv.Joined...)
		sv.Joined[seat] = true
		if name := strings.TrimSpace(p.Name); name != "" {
			if len([]rune(name)) > 24 {
				_ = l.send(Packet{Type: "error", Error: locales.Text("go.internal.app.app.text022")})
				return
			}
			sv.State = sv.State.Clone()
			if sv.State.Players[seat].Name != name {
				sv.State.Players[seat].Name = name
				sv.State.Revision++
			}
		}
		if e := a.store.Save(sv.State.ID, sv); e != nil {
			_ = l.send(Packet{Type: "error", Error: locales.Text("go.internal.app.app.text023")})
			return
		}
		a.saved = sv
		l.Auth = true
		l.LastSeen = time.Now()
		l.Status = "connected"
		delete(a.connectionReasons, seat)
		a.logLocked(locales.Text("go.internal.app.app.text024"), seat+1)
		a.connected[seat] = true
		a.broadcastLocked()
		return
	}
	if p.Type == "command" && l.Auth && a.connected[seat] && p.Command != nil {
		p.Command.Seat = seat
		if e := a.commandLocked(*p.Command); e != nil {
			a.logLocked(locales.Text("go.internal.app.app.text025"), seat+1, e)
			v := a.viewWithAILocked(seat)
			_ = l.send(Packet{Type: "error", Ack: p.Command.ID, Error: e.Error(), View: &v, Connected: a.connected, Paused: a.pausedLocked(), ConnectionReasons: a.connectionReasonsLocked()})
		} else {
			_ = l.send(Packet{Type: "ack", Ack: p.Command.ID})
		}
	}
	if p.Type == "voice" && p.Voice != nil && l.Auth && a.connected[seat] {
		p.Voice.From = seat
		_ = a.routeVoiceLocked(*p.Voice)
	}
	if p.Type == "audio" && p.Audio != nil && l.Auth && seat < len(a.connected) && a.connected[seat] {
		p.Audio.From = seat
		if a.validAudioLocked(*p.Audio) {
			a.routeAudioLocked(*p.Audio)
		}
	}
	if p.Type == "ai-remark" && p.AIRemark != nil && l.Auth && seat < len(a.connected) && a.connected[seat] {
		table := a.saved.State.ID
		if p.AIRemark.Table == "" || p.AIRemark.Table == table {
			a.observeRemarkAudioLocked(table, seat, p.AIRemark.WAV, p.AIRemark.Deaf)
		}
	}
	if l.Auth {
		a.receiveHeartbeatLocked(l, p)
	}
}
func (a *App) receiveClient(l *Link, b []byte) {
	var p Packet
	if e := json.Unmarshal(b, &p); e != nil {
		a.mu.Lock()
		a.logLocked(locales.Text("go.internal.app.app.text026"), e)
		a.mu.Unlock()
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.peers[0] != l {
		return
	}
	if a.receiveExitLocked(0, l, p) {
		return
	}
	a.receiveHeartbeatLocked(l, p)
	if p.Ack != "" && a.saved.Pending != nil && a.saved.Pending.ID == p.Ack {
		a.saved.Pending = nil
		_ = a.store.Save(a.saved.Table, a.saved)
	}
	if p.Type == "voice" && p.Voice != nil && a.validVoiceLocked(*p.Voice) && (p.Voice.To == -1 || p.Voice.To == a.saved.Seat) && p.Voice.From != a.saved.Seat {
		a.queueVoiceLocked(*p.Voice)
	}
	if p.Type == "audio" && p.Audio != nil && p.Audio.From != a.saved.Seat && a.validAudioLocked(*p.Audio) {
		a.queueAudioLocked(*p.Audio)
	}
	if p.Type == "ai-voice" && p.AIVoice != nil && a.validAIVoiceLocked(*p.AIVoice) {
		a.queueAIVoiceLocalLocked(*p.AIVoice)
	}
	if p.Error != "" {
		a.lastError = p.Error
		a.logLocked(locales.Text("go.internal.app.app.text027"), p.Error)
	}
	if p.View != nil {
		if p.View.ID != a.saved.Table || p.View.Seat != a.saved.Seat {
			return
		}
		sv := a.saved
		sv.View = p.View
		if e := a.store.Save(sv.Table, sv); e != nil {
			a.lastError = locales.Text("go.internal.app.app.text028") + e.Error()
			return
		}
		a.saved = sv
		a.connected = p.Connected
		a.connectionReasons = p.ConnectionReasons
		a.clientPaused = p.Paused
		l.Auth = true
		l.LastSeen = time.Now()
		l.Status = "connected"
		a.logLocked("%s", locales.Text("go.internal.app.app.text029"))
	}
}
