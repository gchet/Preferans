package app

import (
	"fmt"
	"strings"

	"preferans/internal/p2p"
)

// SetVPNAddresses принимает от оболочки Android адреса VPN-сетей через запятую (NetGuard и другие VPN-сервисы создают
// туннель с собственным адресом вроде 10.28.93.x и становятся сетью по умолчанию при каждом сбое Wi-Fi). Эти адреса
// исключаются из локальных адресов устройства: туннель никому снаружи не доступен, а его подсеть не должна считаться
// «своей локальной сетью» (иначе настоящие адреса Wi-Fi партнёра пропускаются как «из другой подсети»).
func (a *App) SetVPNAddresses(csv string) {
	var ips []string
	for _, s := range strings.Split(csv, ",") {
		if s = strings.TrimSpace(s); s != "" {
			ips = append(ips, s)
		}
	}
	if !p2p.SetVirtualAddrs(ips) {
		return
	}
	list := "нет"
	if cur := p2p.VirtualAddrs(); len(cur) > 0 {
		list = maskAddrs(cur)
	}
	a.p2pLog(fmt.Sprintf("сеть: адреса VPN исключены из локальных адресов устройства: %s", list))
}

// SetPhysicalAddresses принимает от оболочки Android частные адреса реальных сетей (Wi-Fi, Ethernet) через запятую. Они нужны,
// когда маршрутом по умолчанию стал туннель VPN или маршрута нет вовсе (Wi-Fi без интернета): иначе у устройства нет ни одного
// адреса локальной сети, и соседи не могут ни найти его, ни принять от него приглашение.
func (a *App) SetPhysicalAddresses(csv string) {
	var ips []string
	for _, s := range strings.Split(csv, ",") {
		if s = strings.TrimSpace(s); s != "" {
			ips = append(ips, s)
		}
	}
	if !p2p.SetPhysicalAddrs(ips) {
		return
	}
	list := "нет"
	if cur := p2p.PhysicalAddrs(); len(cur) > 0 {
		list = maskAddrs(cur)
	}
	a.p2pLog(fmt.Sprintf("сеть: частные адреса реальных сетей устройства (Wi-Fi, Ethernet): %s", list))
}

// maskAddrs сокращает IPv4-адреса до подсети /24 («10.28.93.x»): точные адреса в журнале не нужны.
func maskAddrs(ips []string) string {
	seen := map[string]bool{}
	var out []string
	for _, s := range ips {
		if p := strings.Split(s, "."); len(p) == 4 {
			s = p[0] + "." + p[1] + "." + p[2] + ".x"
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}