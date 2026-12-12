package p2p

import (
	"fmt"
	"net"
	"testing"
	"time"
)

func freeUDPPort(t *testing.T) int {
	t.Helper()
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port
}

func lanNode(t *testing.T, ownPort int, targetPorts ...int) *Node {
	t.Helper()
	var targets []string
	for _, p := range targetPorts {
		targets = append(targets, fmt.Sprintf("127.0.0.1:%d", p))
	}
	n, err := NewNode(Config{LoopbackOnly: true, LANPort: ownPort, LANTargets: targets})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Close)
	return n
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("не дождались: %s", what)
}

// Два узла в одной сети находят друг друга по UDP-маячкам без ntfy и интернета; приостановленный узел замолкает, и сосед
// через lanPeerTTL пропадает из списка.
func TestLANBeaconFindsNeighboursWithoutInternet(t *testing.T) {
	oldLoop, oldPeriod, oldTTL := TestLoopback, lanBeaconPeriod, lanPeerTTL
	TestLoopback, lanBeaconPeriod, lanPeerTTL = true, 30*time.Millisecond, 400*time.Millisecond
	defer func() { TestLoopback, lanBeaconPeriod, lanPeerTTL = oldLoop, oldPeriod, oldTTL }()
	pa, pb := freeUDPPort(t), freeUDPPort(t)
	a := lanNode(t, pa, pb)
	b := lanNode(t, pb, pa)
	a.cfg.Mobile = true
	a.StartLAN()
	b.StartLAN()
	waitFor(t, "b видит a", func() bool { l := b.LANPeers(); return len(l) == 1 && l[0].ID == a.ID() })
	waitFor(t, "a видит b", func() bool { l := a.LANPeers(); return len(l) == 1 && l[0].ID == b.ID() })
	got := b.LANPeers()[0]
	if !got.Mobile || got.Since != a.Since() || len(got.Addrs) == 0 || time.Now().Unix()-got.At > 2 {
		t.Fatalf("объявление соседа %+v", got)
	}
	if !validAnnouncement(got) || got.Invite().ID != a.ID() {
		t.Fatalf("сосед должен быть годным кандидатом: %+v", got)
	}
	a.PauseLAN(true)
	waitFor(t, "замолчавший сосед пропадает", func() bool { return len(b.LANPeers()) == 0 })
	a.PauseLAN(false)
	waitFor(t, "сосед вернулся", func() bool { return len(b.LANPeers()) == 1 })
}

// Чужие и испорченные датаграммы маячками не считаются.
func TestLANBeaconIgnoresGarbage(t *testing.T) {
	oldLoop := TestLoopback
	TestLoopback = true
	defer func() { TestLoopback = oldLoop }()
	pa := freeUDPPort(t)
	a := lanNode(t, pa)
	a.StartLAN()
	conn, err := net.Dial("udp4", fmt.Sprintf("127.0.0.1:%d", pa))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, msg := range []string{"hello", `{"m":"other","a":{}}`, `{"m":"preferans-lan-v1","a":{"v":1,"id":"bad","a":["/ip4/1.1.1.1/udp/1"],"s":1,"t":1}}`} {
		conn.Write([]byte(msg))
	}
	time.Sleep(200 * time.Millisecond)
	if l := a.LANPeers(); len(l) != 0 {
		t.Fatalf("мусор принят за соседа: %+v", l)
	}
}

func TestMergeAnnouncementsUnionsAddresses(t *testing.T) {
	const relay = "/ip4/203.0.113.9/udp/4001/quic-v1/p2p/12D3KooWRSJ2uH6BgDdJJCbTrbVvj5WKMQtbN4yq3J1m7Z2gVnZk/p2p-circuit"
	id := "12D3KooWRSJ2uH6BgDdJJCbTrbVvj5WKMQtbN4yq3J1m7Z2gVnZk"
	ntfy := []Announcement{{V: 1, ID: id, Addrs: []string{relay}, Since: 100, At: 10}, {V: 1, ID: "other", Addrs: []string{"/ip4/1.1.1.1/udp/1"}, Since: 5, At: 1}}
	lan := []Announcement{{V: 1, ID: id, Addrs: []string{"/ip4/192.168.1.5/udp/1/quic-v1", relay}, Since: 90, At: 20, Mobile: true}}
	got := MergeAnnouncements(ntfy, lan)
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	var m Announcement
	for _, an := range got {
		if an.ID == id {
			m = an
		}
	}
	if len(m.Addrs) != 2 || !m.HasRelay() || m.At != 20 || m.Since != 90 || !m.Mobile {
		t.Fatalf("объединённое объявление: %+v", m)
	}
}