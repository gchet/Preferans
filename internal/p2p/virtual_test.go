package p2p

import (
	"net"
	"testing"

	ma "github.com/multiformats/go-multiaddr"
)

// Адрес туннеля VPN (NetGuard: 10.28.93.x) не должен становиться адресом локальной сети: ни в приглашении, ни как
// «наша подсеть» при отборе адресов партнёра.
func TestVPNAddressesAreNotLANAddresses(t *testing.T) {
	t.Cleanup(func() { SetVirtualAddrs(nil) })
	vpn := "/ip4/10.28.93.86/udp/39403/quic-v1"
	wifi := "/ip4/192.168.88.14/udp/39403/quic-v1"
	rank := func(s string, out net.IP) int {
		m, err := ma.NewMultiaddr(s)
		if err != nil {
			t.Fatal(err)
		}
		return lanRank(m, out, virtualInterfaceIPs())
	}
	vpnIP := net.ParseIP("10.28.93.86").To4()
	if rank(vpn, vpnIP) != 0 {
		t.Fatal("без сведений о VPN адрес маршрута по умолчанию — лучший")
	}
	if !SetVirtualAddrs([]string{"10.28.93.86", " fd00::7 ", "мусор"}) {
		t.Fatal("набор адресов VPN изменился")
	}
	if SetVirtualAddrs([]string{"fd00::7", "10.28.93.86"}) {
		t.Fatal("тот же набор в другом порядке — не изменение")
	}
	if got := VirtualAddrs(); len(got) != 2 || got[0] != "10.28.93.86" {
		t.Fatalf("%v", got)
	}
	if rank(vpn, vpnIP) != -1 {
		t.Fatal("адрес VPN не годится для приглашения, даже когда он маршрут по умолчанию")
	}
	if rank(wifi, net.ParseIP("192.168.88.14").To4()) != 0 {
		t.Fatal("адрес Wi-Fi остаётся лучшим")
	}
	if !isExtraVirtual(vpnIP) || isExtraVirtual(net.ParseIP("192.168.88.14")) {
		t.Fatal("isExtraVirtual")
	}
	// подсеть туннеля не входит в «наши подсети», настоящие адреса Wi-Fi партнёра не пропускаются из-за неё
	for _, n := range mySubnets() {
		if n.Contains(vpnIP) {
			t.Fatalf("подсеть туннеля попала в подсети устройства: %v", n)
		}
	}
	if ip := physicalPrivateIP(); ip != nil && ip.Equal(vpnIP) {
		t.Fatal("physicalPrivateIP вернул адрес VPN")
	}
	if !SetVirtualAddrs(nil) {
		t.Fatal("очистка набора — изменение")
	}
	if rank(vpn, vpnIP) != 0 {
		t.Fatal("после исчезновения VPN адрес снова обычный")
	}
}