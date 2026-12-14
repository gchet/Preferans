package p2p

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	manet "github.com/multiformats/go-multiaddr/net"
)

// LobbyTopic — общая тема публичного лобби на ntfy.sh. Все копии приложения читают её,
// а ведущий (самая старая установка среди доступных) периодически публикует там свой сервис комнат.
const LobbyTopic = "preferans-lobby-v1"

// Announcement — объявление сервиса комнат. Прямые адреса (с вашим публичным IP) не публикуются:
// только peer ID и адреса публичных relay.
type Announcement struct {
	V     int      `json:"v"`
	ID    string   `json:"id"`
	Addrs []string `json:"a"`
	Since int64    `json:"s"` // когда установлено приложение (чем раньше, тем выше приоритет)
	At    int64    `json:"t"` // когда опубликовано
	// Mobile — телефон или планшет. Такое устройство засыпает при блокировке экрана и уходит из сети вместе с сервисом
	// комнат, поэтому настольный компьютер всегда приоритетнее, как бы давно ни был установлен телефон.
	Mobile bool `json:"m,omitempty"`
}

// Since возвращает время первой установки узла (время создания файла ключа), unix-секунды.
func (n *Node) Since() int64 { return n.since }

// relayAddrs — до трёх адресов разных relay (в тестах без сети — любые адреса узла).
func (n *Node) relayAddrs() []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range n.sortedAddrs() {
		s := a.String()
		k := strings.Index(s, "/p2p-circuit")
		if k < 0 {
			if n.cfg.LoopbackOnly && len(out) < 3 {
				out = append(out, s)
			}
			continue
		}
		id := s[strings.LastIndex(s[:k], "/")+1 : k]
		if seen[id] || len(out) >= 3 {
			continue
		}
		seen[id] = true
		out = append(out, s)
	}
	return out
}

// lanAnnounceAddrs — до двух адресов локальной сети узла (частные IPv4/IPv6, не loopback). Игрок в той же Wi-Fi достаёт
// ведущего напрямую, даже если у ведущего (телефон) relay не зарезервирован. Публичные адреса по-прежнему не публикуются.
func (n *Node) lanAnnounceAddrs() []string {
	if n.cfg.LoopbackOnly {
		return nil
	}
	var out []string
	for _, s := range n.pick() {
		if strings.Contains(s, "/p2p-circuit") {
			continue
		}
		if m, err := ma.NewMultiaddr(s); err == nil && manet.IsPrivateAddr(m) && !manet.IsIPLoopback(m) {
			if out = append(out, s); len(out) >= 2 {
				break
			}
		}
	}
	return out
}

// announceAddrs — адреса для объявления: relay и (до двух) адреса локальной сети.
func (n *Node) announceAddrs() []string {
	return append(n.relayAddrs(), n.lanAnnounceAddrs()...)
}

// Announce публикует объявление в лобби. Если адресов ещё нет (relay не зарезервирован и локальной сети нет), ничего не делает.
func (n *Node) Announce(ctx context.Context, since int64) error {
	addrs := n.announceAddrs()
	if len(addrs) == 0 {
		return fmt.Errorf("нет адресов relay для объявления")
	}
	b, _ := json.Marshal(Announcement{V: 1, ID: n.h.ID().String(), Addrs: addrs, Since: since, At: time.Now().Unix(), Mobile: n.cfg.Mobile})
	return ntfyPost(ctx, LobbyTopic, b)
}

// AnnounceAddrs — адреса, которые Announce опубликовал бы сейчас (пусто, пока relay не зарезервирован).
// По их изменению приложение объявляется сразу, не дожидаясь периода лобби.
func (n *Node) AnnounceAddrs() []string { return n.announceAddrs() }

// AnnounceNets — подсети /24 адресов локальной сети, которые узел объявил бы сейчас (для журнала): «192.168.88.x».
func (n *Node) AnnounceNets() []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range n.announceAddrs() {
		parts := strings.Split(s, "/")
		if len(parts) > 2 && parts[1] == "ip4" && !strings.Contains(s, "/p2p-circuit") {
			if o := strings.Split(parts[2], "."); len(o) == 4 {
				if net := o[0] + "." + o[1] + "." + o[2] + ".x"; !seen[net] {
					seen[net] = true
					out = append(out, net)
				}
			}
		}
	}
	return out
}

// AnnounceCounts — сколько адресов relay и локальной сети узел объявил бы сейчас (для журнала).
func (n *Node) AnnounceCounts() (relay, lan int) {
	for _, s := range n.announceAddrs() {
		if strings.Contains(s, "/p2p-circuit") {
			relay++
		} else {
			lan++
		}
	}
	return
}

// IsMobile сообщает, что узел работает на телефоне или планшете.
func (n *Node) IsMobile() bool { return n.cfg.Mobile }

// SetMobile переопределяет признак мобильного устройства (для тестов; вызывать до первого объявления).
func (n *Node) SetMobile(v bool) { n.cfg.Mobile = v }

// Invite превращает объявление в приглашение для запросов к сервису.
func (a Announcement) Invite() Invite { return Invite{ID: a.ID, Addrs: a.Addrs} }

// ReadLobby читает объявления за последние window, оставляет по самому свежему на каждый peer ID.
func ReadLobby(ctx context.Context, window time.Duration) ([]Announcement, error) {
	bodies, err := ntfyGet(ctx, fmt.Sprintf("%s/json?poll=1&since=%ds", LobbyTopic, int(window.Seconds())), 4<<20)
	if err != nil {
		return nil, err
	}
	latest := map[string]Announcement{}
	for _, body := range bodies {
		sc := bufio.NewScanner(bytes.NewReader(body))
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			var e struct{ Event, Message string }
			if json.Unmarshal(bytes.TrimSpace(sc.Bytes()), &e) != nil || e.Event != "message" {
				continue
			}
			var an Announcement
			if json.Unmarshal([]byte(e.Message), &an) != nil || !validAnnouncement(an) {
				continue
			}
			if old, ok := latest[an.ID]; !ok || an.At > old.At {
				latest[an.ID] = an
			}
		}
	}
	out := make([]Announcement, 0, len(latest))
	for _, an := range latest {
		out = append(out, an)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func validAnnouncement(a Announcement) bool {
	if a.V != 1 || a.Since <= 0 || a.At <= 0 || len(a.Addrs) == 0 || len(a.Addrs) > 6 {
		return false
	}
	if _, err := peer.Decode(a.ID); err != nil {
		return false
	}
	for _, s := range a.Addrs {
		if len(s) > 220 || !strings.HasPrefix(s, "/") {
			return false
		}
		// публикуем и принимаем только relay-адреса и адреса локальной сети (в тестах без сети разрешены любые)
		if !TestLoopbackEnabled() && !strings.Contains(s, "/p2p-circuit") && !privateAnnounceAddr(s) {
			return false
		}
	}
	return true
}

func privateAnnounceAddr(s string) bool {
	m, err := ma.NewMultiaddr(s)
	return err == nil && manet.IsPrivateAddr(m) && !manet.IsIPLoopback(m)
}

// TestLoopbackEnabled — режим без публичной сети (тесты и PREFERANS_P2P_LOOPBACK=1).
func TestLoopbackEnabled() bool { return TestLoopback || loopbackEnv() }

// HasRelay сообщает, что в объявлении есть адрес relay. Публичные адреса не публикуются, а адреса локальной сети годятся
// лишь соседям по сети, поэтому ведущего без relay-адреса не достать из другой сети: все устройства, кроме его соседей,
// остались бы без сервиса комнат (партия 06.12: у ведущего были только адреса 192.168.x.x, и игрок из другого города
// не смог ни войти в комнату, ни создать новую).
func (a Announcement) HasRelay() bool {
	for _, s := range a.Addrs {
		if strings.Contains(s, "/p2p-circuit") {
			return true
		}
	}
	return false
}

// hostBefore — порядок приоритета ведущих: сначала те, кого можно достать из другой сети (есть адрес relay), затем
// настольные устройства, затем самая старая установка, при равенстве — меньший peer ID. Порядок не зависит от того,
// кто смотрит: все устройства выбирают одного и того же ведущего.
func hostBefore(a, b Announcement) bool {
	if ra, rb := a.HasRelay(), b.HasRelay(); ra != rb {
		return ra
	}
	if a.Mobile != b.Mobile {
		return !a.Mobile
	}
	if a.Since != b.Since {
		return a.Since < b.Since
	}
	return a.ID < b.ID
}

// ChooseHost выбирает ведущего лобби среди живых объявлений (см. hostBefore).
// Объявления старше maxAge считаются устаревшими.
func ChooseHost(anns []Announcement, now time.Time, maxAge time.Duration) (Announcement, bool) {
	ranked := RankHosts(anns, now, maxAge)
	if len(ranked) == 0 {
		return Announcement{}, false
	}
	return ranked[0], true
}

// RankHosts возвращает живые объявления по убыванию приоритета ведущего. Если лучший ведущий недоступен
// этому устройству, приложение берёт следующего.
func RankHosts(anns []Announcement, now time.Time, maxAge time.Duration) []Announcement {
	var out []Announcement
	for _, a := range anns {
		// At хранится с точностью до секунды (усечена вниз), поэтому возраст завышен меньше чем на секунду: вычитаем её,
		// иначе при коротком maxAge (в тестах) свежее объявление считалось бы устаревшим.
		age := now.Sub(time.Unix(a.At, 0)) - time.Second
		if age > maxAge || age < -5*time.Minute {
			continue
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool { return hostBefore(out[i], out[j]) })
	return out
}