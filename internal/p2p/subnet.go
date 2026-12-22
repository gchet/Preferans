package p2p

import (
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
)

// Подсети. Два устройства «в одной квартире» бывают в разных подсетях (разные Wi-Fi сети или роутеры: 192.168.88.x,
// 192.168.0.x, 10.28.93.x), и тогда соединения по локальной сети не будет: роутер отвечает «no route to host» или молчит.
// Партия 10.12: одно устройство получало адрес то в 192.168.88.0/24, то в 192.168.0.0/24 и теряло связь, пока оба не
// переходили на одну сеть. Эти функции только называют факты (подсети своих интерфейсов и подсети адресов партнёра).

// mySubnets — частные IPv4-сети интерфейсов устройства (без виртуальных адаптеров).
func mySubnets() []*net.IPNet {
	virtual := virtualInterfaceIPs()
	addrs, err := net.InterfaceAddrs()
	var out []*net.IPNet
	if err != nil {
		addrs = nil
	}
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipn.IP.To4()
		if ip == nil || !ip.IsPrivate() || virtual[ip.String()] {
			continue
		}
		out = append(out, &net.IPNet{IP: ip.Mask(ipn.Mask), Mask: ipn.Mask})
	}
	if len(out) == 0 {
		// Интерфейсов ядро не видит (Android): подсети по адресам, названным оболочкой, маска /24 (как у домашних сетей).
		if m := extraPhysical.Load(); m != nil {
			for _, ip := range *m {
				mask := net.CIDRMask(24, 32)
				out = append(out, &net.IPNet{IP: ip.Mask(mask), Mask: mask})
			}
		}
	}
	return out
}

// privateIPsOf — частные IPv4-адреса из списка multiaddr-строк.
func privateIPsOf(addrs []string) []net.IP {
	var out []net.IP
	for _, s := range addrs {
		m, err := ma.NewMultiaddr(s)
		if err != nil {
			continue
		}
		if ip := net.ParseIP(ipOf(m)).To4(); ip != nil && ip.IsPrivate() {
			out = append(out, ip)
		}
	}
	return out
}

func subnetStrings(nets []*net.IPNet) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range nets {
		if s := n.String(); !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// SubnetVerdict сравнивает адреса партнёра в локальной сети с подсетями этого устройства: "same" — хотя бы один адрес
// партнёра в нашей подсети, "different" — адреса партнёра есть, но все в других подсетях, "unknown" — адресов
// локальной сети нет (или у устройства нет частной сети). Возвращает также подсети устройства и /24 адресов партнёра.
func SubnetVerdict(partnerAddrs []string) (verdict string, mine, theirs []string) {
	nets := mySubnets()
	ips := privateIPsOf(partnerAddrs)
	mine = subnetStrings(nets)
	seen := map[string]bool{}
	for _, ip := range ips {
		if s := (&net.IPNet{IP: ip.Mask(net.CIDRMask(24, 32)), Mask: net.CIDRMask(24, 32)}).String(); !seen[s] {
			seen[s] = true
			theirs = append(theirs, s)
		}
	}
	sort.Strings(theirs)
	if len(ips) == 0 || len(nets) == 0 {
		return "unknown", mine, theirs
	}
	for _, ip := range ips {
		for _, n := range nets {
			if n.Contains(ip) {
				return "same", mine, theirs
			}
		}
	}
	return "different", mine, theirs
}

// subnetNote не даёт повторять одну и ту же запись о подсетях чаще раза в subnetNoteEvery для каждого партнёра.
type subnetNote struct {
	mu   sync.Mutex
	last map[peer.ID]time.Time
	own  string
}

const subnetNoteEvery = 30 * time.Second

func (s *subnetNote) due(id peer.ID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil {
		s.last = map[peer.ID]time.Time{}
	}
	if time.Since(s.last[id]) < subnetNoteEvery {
		return false
	}
	s.last[id] = time.Now()
	return true
}

// SharesPublicIP: у партнёра среди известных адресов есть публичный с тем же IP, что у нас, то есть устройства стоят за
// одним внешним адресом (одна квартира, один роутер). Только при этом разные подсети — повод для подсказки «подключите
// оба к одной сети»: удалённые игроки всегда в других подсетях, и это не неисправность.
func (n *Node) SharesPublicIP(id string) bool {
	pid, err := peer.Decode(id)
	if err != nil {
		return false
	}
	return sharesNAT(n.publicIPs(), n.h.Peerstore().Addrs(pid))
}

// noteSubnets пишет в журнал подсети устройства, когда они изменились.
func (n *Node) noteSubnets() {
	if n.cfg.LoopbackOnly {
		return
	}
	now := strings.Join(subnetStrings(mySubnets()), ", ")
	n.subnets.mu.Lock()
	changed := now != n.subnets.own
	n.subnets.own = now
	n.subnets.mu.Unlock()
	if changed {
		if now == "" {
			now = "нет"
		}
		n.logf("сеть: подсети этого устройства: %s", now)
	}
}

// noteSubnetsOf пишет, в каких подсетях партнёр и в какой это устройство (раз в subnetNoteEvery на партнёра).
func (n *Node) noteSubnetsOf(id peer.ID, addrs []string) {
	if n.cfg.LoopbackOnly || !n.subnets.due(id) {
		return
	}
	verdict, mine, theirs := SubnetVerdict(addrs)
	switch verdict {
	case "different":
		if sameSite := sharesNAT(n.publicIPs(), n.h.Peerstore().Addrs(id)); sameSite {
			n.logf("сеть: партнёр %s за тем же внешним адресом, но в подсетях %s, а это устройство в %s: по локальной сети его не достать (разные Wi-Fi сети или роутеры?)", short(id), strings.Join(theirs, ", "), strings.Join(mine, ", "))
		} else {
			n.logf("сеть: партнёр %s в подсетях %s, это устройство в %s: подсети разные (внешний адрес не совпадает или неизвестен — это другая сеть)", short(id), strings.Join(theirs, ", "), strings.Join(mine, ", "))
		}
	case "same":
		n.logf("сеть: партнёр %s в подсетях %s, это устройство в %s: подсеть общая", short(id), strings.Join(theirs, ", "), strings.Join(mine, ", "))
	}
}