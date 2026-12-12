package p2p

import (
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Обнаружение устройств в одной локальной сети без интернета (без ntfy). Каждый узел раз в lanBeaconPeriod рассылает по
// сети UDP-маячок со своим объявлением (peer ID, адреса, возраст установки, телефон ли), а принятые маячки соседей
// попадают в список кандидатов лобби наравне с объявлениями из ntfy. Дальше всё как обычно: выбор ведущего, синхронизация
// комнат и приглашения идут по адресам локальной сети, а peer ID проверяет libp2p при соединении, поэтому поддельный маячок
// ничего не даёт. Работает в одной подсети и не работает там, где Wi-Fi изолирует клиентов (гостевая сеть).
// LANPort — UDP-порт маячков.
const (
	LANPort     = 47531
	lanMagic    = "preferans-lan-v1"
	lanMaxPeers = 64
)

// Период маячков и срок жизни соседа без маячков (переменные ради тестов).
var (
	lanBeaconPeriod = 8 * time.Second
	lanPeerTTL      = 40 * time.Second
)

type lanPeer struct {
	ann  Announcement
	seen time.Time
}

type lanBeacon struct {
	mu      sync.Mutex
	started bool
	peers   map[string]lanPeer
	paused  atomic.Bool
}

type lanDatagram struct {
	Magic string       `json:"m"`
	Ann   Announcement `json:"a"`
}

// StartLAN включает рассылку и приём маячков. Остановка: Close узла. Повторный вызов ничего не делает.
func (n *Node) StartLAN() {
	if n.cfg.LoopbackOnly && n.cfg.LANPort == 0 {
		return // тесты без сети
	}
	n.beacon.mu.Lock()
	if n.beacon.started {
		n.beacon.mu.Unlock()
		return
	}
	n.beacon.started = true
	n.beacon.peers = map[string]lanPeer{}
	n.beacon.mu.Unlock()
	port := n.cfg.LANPort
	if port == 0 {
		port = LANPort
	}
	conn, err := net.ListenPacket("udp4", fmt.Sprintf(":%d", port))
	if err != nil {
		n.logf("локальная сеть: поиск соседей без интернета отключён: %v", err)
		return
	}
	n.logf("локальная сеть: поиск соседей без интернета включён (UDP-порт %d)", port)
	go func() {
		<-n.ctx.Done()
		conn.Close()
	}()
	go n.lanReceive(conn)
	go n.lanSend(conn, port)
}

// PauseLAN приостанавливает рассылку маячков (сон устройства); приём остаётся, он ничего не стоит.
func (n *Node) PauseLAN(on bool) { n.beacon.paused.Store(on) }

// lanAddrs — адреса для маячка: те же, что в объявлении лобби (в тестах без сети — адреса самого узла).
func (n *Node) lanAddrs() []string {
	addrs := n.announceAddrs()
	if len(addrs) == 0 && n.cfg.LoopbackOnly {
		addrs = n.pick()
		if len(addrs) > 2 {
			addrs = addrs[:2]
		}
	}
	return addrs
}

func (n *Node) lanSend(conn net.PacketConn, port int) {
	for n.ctx.Err() == nil {
		if !n.beacon.paused.Load() {
			if addrs := n.lanAddrs(); len(addrs) > 0 {
				b, _ := json.Marshal(lanDatagram{Magic: lanMagic, Ann: Announcement{V: 1, ID: n.h.ID().String(), Addrs: addrs, Since: n.Since(), At: time.Now().Unix(), Mobile: n.cfg.Mobile}})
				for _, target := range n.lanTargets(addrs, port) {
					if ua, err := net.ResolveUDPAddr("udp4", target); err == nil {
						conn.WriteTo(b, ua)
					}
				}
			}
		}
		select {
		case <-n.ctx.Done():
			return
		case <-time.After(lanBeaconPeriod):
		}
	}
}

// lanTargets — куда слать маячок: общий широковещательный адрес и широковещательный адрес /24 каждой частной подсети узла
// (маски интерфейсов тут неизвестны; /24 — типичная домашняя сеть).
func (n *Node) lanTargets(addrs []string, port int) []string {
	if len(n.cfg.LANTargets) > 0 {
		return n.cfg.LANTargets
	}
	seen := map[string]bool{}
	out := []string{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(fmt.Sprintf("255.255.255.255:%d", port))
	for _, s := range addrs {
		parts := strings.Split(s, "/")
		if len(parts) > 2 && parts[1] == "ip4" {
			if ip := net.ParseIP(parts[2]).To4(); ip != nil && ip.IsPrivate() {
				add(fmt.Sprintf("%d.%d.%d.255:%d", ip[0], ip[1], ip[2], port))
			}
		}
	}
	return out
}

func (n *Node) lanReceive(conn net.PacketConn) {
	buf := make([]byte, 4096)
	self := n.h.ID().String()
	for n.ctx.Err() == nil {
		size, from, err := conn.ReadFrom(buf)
		if err != nil {
			if n.ctx.Err() != nil {
				return
			}
			time.Sleep(time.Second)
			continue
		}
		var d lanDatagram
		if json.Unmarshal(buf[:size], &d) != nil || d.Magic != lanMagic || d.Ann.ID == self || !validAnnouncement(d.Ann) {
			continue
		}
		if ua, ok := from.(*net.UDPAddr); ok && !TestLoopbackEnabled() && !(ua.IP.IsPrivate() || ua.IP.IsLinkLocalUnicast()) {
			continue // маячок из «внешней» сети: соседи по локальной сети всегда с частными адресами
		}
		now := time.Now()
		n.beacon.mu.Lock()
		_, known := n.beacon.peers[d.Ann.ID]
		if known || len(n.beacon.peers) < lanMaxPeers {
			d.Ann.At = now.Unix() // возраст считаем по своим часам: у соседа они могут идти иначе
			n.beacon.peers[d.Ann.ID] = lanPeer{ann: d.Ann, seen: now}
		}
		n.beacon.mu.Unlock()
		if !known {
			n.logf("локальная сеть: найден сосед %s (адресов: %d)", shortPeer(d.Ann.ID), len(d.Ann.Addrs))
		}
	}
}

func shortPeer(id string) string {
	if len(id) > 8 {
		return id[len(id)-8:]
	}
	return id
}

// LANPeers возвращает соседей, чьи маячки приходили не позже lanPeerTTL назад.
func (n *Node) LANPeers() []Announcement {
	n.beacon.mu.Lock()
	defer n.beacon.mu.Unlock()
	var out []Announcement
	for id, p := range n.beacon.peers {
		if time.Since(p.seen) > lanPeerTTL {
			delete(n.beacon.peers, id)
			continue
		}
		out = append(out, p.ann)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// MergeAnnouncements объединяет списки объявлений: у одного peer ID адреса складываются, берётся самое свежее время.
func MergeAnnouncements(lists ...[]Announcement) []Announcement {
	byID := map[string]Announcement{}
	for _, list := range lists {
		for _, an := range list {
			old, ok := byID[an.ID]
			if !ok {
				byID[an.ID] = an
				continue
			}
			seen := map[string]bool{}
			var addrs []string
			for _, s := range append(append([]string{}, old.Addrs...), an.Addrs...) {
				if !seen[s] {
					seen[s] = true
					addrs = append(addrs, s)
				}
			}
			if an.At > old.At {
				old.At, old.Mobile = an.At, an.Mobile
			}
			if an.Since > 0 && (old.Since == 0 || an.Since < old.Since) {
				old.Since = an.Since
			}
			if len(addrs) > 6 {
				addrs = addrs[:6]
			}
			old.Addrs = addrs
			byID[an.ID] = old
		}
	}
	out := make([]Announcement, 0, len(byID))
	for _, an := range byID {
		out = append(out, an)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}