package p2p

import (
	"fmt"
	"net"
	"testing"
)

func TestSubnetVerdict(t *testing.T) {
	if v, _, _ := SubnetVerdict([]string{"/ip4/203.0.113.9/tcp/4001"}); v != "unknown" {
		t.Fatalf("публичный адрес — не локальная сеть: %q", v)
	}
	if v, _, _ := SubnetVerdict(nil); v != "unknown" {
		t.Fatalf("без адресов: %q", v)
	}
	nets := mySubnets()
	if len(nets) == 0 {
		t.Skip("у машины нет частной сети")
	}
	// адрес из своей подсети — «общая»
	ip := nets[0].IP.To4()
	same := fmt.Sprintf("/ip4/%d.%d.%d.%d/udp/5/quic-v1", ip[0], ip[1], ip[2], ip[3])
	if v, mine, _ := SubnetVerdict([]string{same}); v != "same" || len(mine) == 0 {
		t.Fatalf("адрес своей подсети: %q %v", v, mine)
	}
	// частный адрес вне всех своих подсетей — «разные», а с общим рядом — «общая»
	other := ""
	for _, c := range []string{"10.254.253.7", "172.31.250.9", "192.168.254.77"} {
		in := false
		for _, n := range nets {
			in = in || n.Contains(net.ParseIP(c))
		}
		if !in {
			other = fmt.Sprintf("/ip4/%s/tcp/9", c)
			break
		}
	}
	if other == "" {
		t.Skip("не нашлось чужой частной подсети")
	}
	v, _, theirs := SubnetVerdict([]string{other})
	if v != "different" || len(theirs) != 1 {
		t.Fatalf("чужая подсеть: %q %v", v, theirs)
	}
	if v, _, _ := SubnetVerdict([]string{other, same}); v != "same" {
		t.Fatalf("есть и общая подсеть: %q", v)
	}
}

// Когда ядро не видит интерфейсов (Android), подсети устройства берутся из адресов, названных оболочкой.
func TestMySubnetsFallBackToShellAddresses(t *testing.T) {
	t.Cleanup(func() { SetPhysicalAddrs(nil) })
	SetPhysicalAddrs([]string{"192.168.77.5"})
	found := false
	for _, n := range mySubnets() {
		if n.Contains(net.ParseIP("192.168.77.200")) {
			found = true
		}
	}
	if !found {
		t.Skip("на этой машине есть свои частные сети: запасной путь не нужен")
	}
	if v, _, theirs := SubnetVerdict([]string{"/ip4/192.168.77.9/udp/1/quic-v1"}); v != "same" || len(theirs) != 1 {
		t.Fatalf("адрес из подсети оболочки: %q %v", v, theirs)
	}
}