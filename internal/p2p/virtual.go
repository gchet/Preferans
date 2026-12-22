package p2p

import (
	"net"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// Адреса, которые оболочка Android назвала адресами VPN-сетей (например, NetGuard, который запускает локальный
// VPN-сервис и становится сетью по умолчанию при каждом сбое Wi-Fi). Эти адреса не принадлежат реальной сети:
// туннель никому снаружи не доступен, поэтому они не годятся для приглашений и объявлений, а подсеть туннеля не должна
// считаться «своей локальной сетью» (иначе настоящие адреса Wi-Fi партнёра отбрасываются как «из другой подсети»).
var extraVirtual atomic.Pointer[map[string]bool]

// SetVirtualAddrs задаёт адреса VPN-интерфейсов; возвращает true, если набор изменился.
func SetVirtualAddrs(ips []string) bool {
	next := map[string]bool{}
	for _, s := range ips {
		if ip := net.ParseIP(strings.TrimSpace(s)); ip != nil {
			next[ip.String()] = true
		}
	}
	old := extraVirtual.Load()
	same := old != nil && len(*old) == len(next)
	if same {
		for k := range next {
			if !(*old)[k] {
				same = false
				break
			}
		}
	}
	if old == nil && len(next) == 0 {
		return false
	}
	if same {
		return false
	}
	extraVirtual.Store(&next)
	outboundMu.Lock()
	outboundAt = time.Time{} // адрес маршрута по умолчанию мог измениться
	outboundMu.Unlock()
	return true
}

// VirtualAddrs возвращает заданные оболочкой адреса VPN (для журнала).
func VirtualAddrs() []string {
	m := extraVirtual.Load()
	if m == nil {
		return nil
	}
	out := make([]string, 0, len(*m))
	for k := range *m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func isExtraVirtual(ip net.IP) bool {
	m := extraVirtual.Load()
	return m != nil && ip != nil && (*m)[ip.String()]
}

// Частные адреса реальных сетей (Wi-Fi, Ethernet), которые оболочка Android называет через ConnectivityManager. На Android
// ядро не видит интерфейсов, а когда маршрутом по умолчанию становится туннель VPN (NetGuard), по маршруту адрес Wi-Fi не
// узнать: без этого списка у устройства не оставалось ни одного адреса локальной сети, оно не могло ни объявиться соседям,
// ни выдать приглашение (первый тест без внешнего интернета 18.12: соединиться не удалось).
var extraPhysical atomic.Pointer[[]net.IP]

// SetPhysicalAddrs задаёт частные адреса реальных сетей; возвращает true, если набор изменился.
func SetPhysicalAddrs(ips []string) bool {
	var next []net.IP
	seen := map[string]bool{}
	for _, s := range ips {
		ip := net.ParseIP(strings.TrimSpace(s)).To4()
		if ip == nil || !ip.IsPrivate() || seen[ip.String()] || isExtraVirtual(ip) {
			continue
		}
		seen[ip.String()] = true
		next = append(next, ip)
	}
	sort.Slice(next, func(i, j int) bool { return next[i].String() < next[j].String() })
	old := extraPhysical.Load()
	same := (old == nil && len(next) == 0) || (old != nil && len(*old) == len(next))
	if same && old != nil {
		for i := range next {
			if !(*old)[i].Equal(next[i]) {
				same = false
				break
			}
		}
	}
	if same {
		return false
	}
	extraPhysical.Store(&next)
	outboundMu.Lock()
	outboundAt = time.Time{}
	outboundMu.Unlock()
	return true
}

// PhysicalAddrs возвращает заданные оболочкой частные адреса реальных сетей (для журнала).
func PhysicalAddrs() []string {
	m := extraPhysical.Load()
	if m == nil {
		return nil
	}
	out := make([]string, 0, len(*m))
	for _, ip := range *m {
		out = append(out, ip.String())
	}
	return out
}

// providedPhysicalIP — лучший из адресов, названных оболочкой: 192.168/16, затем 172.16/12, затем 10/8.
func providedPhysicalIP() net.IP {
	m := extraPhysical.Load()
	if m == nil {
		return nil
	}
	var best net.IP
	bestRank := 99
	for _, ip := range *m {
		rank := 2
		switch {
		case ip[0] == 192 && ip[1] == 168:
			rank = 0
		case ip[0] == 172:
			rank = 1
		}
		if rank < bestRank {
			best, bestRank = ip, rank
		}
	}
	return best
}

// physicalPrivateIP возвращает частный IPv4-адрес устройства вне VPN и виртуальных адаптеров: когда маршрутом по
// умолчанию стал туннель VPN, настоящей локальной сетью остаётся Wi-Fi. Сначала адреса, названные оболочкой Android,
// затем перечисление интерфейсов. Предпочтение: 192.168/16, 172.16/12, 10/8.
func physicalPrivateIP() net.IP {
	if ip := providedPhysicalIP(); ip != nil {
		return ip
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	virtual := virtualInterfaceIPs()
	var best net.IP
	bestRank := 99
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipn.IP.To4()
		if ip == nil || !ip.IsPrivate() || virtual[ip.String()] {
			continue
		}
		rank := 2
		switch {
		case ip[0] == 192 && ip[1] == 168:
			rank = 0
		case ip[0] == 172:
			rank = 1
		}
		if rank < bestRank {
			best, bestRank = ip, rank
		}
	}
	return best
}