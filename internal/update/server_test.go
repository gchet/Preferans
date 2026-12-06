package update

import (
	"io"
	"net"
	"net/http"
	"testing"
)

func TestServerCarriesOnlyAITransfer(t *testing.T) {
	s, err := StartOn("127.0.0.1", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, port, err := net.SplitHostPort(s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	base := "http://" + net.JoinHostPort("127.0.0.1", port)

	get := func(path string) (int, string) {
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}

	// Update files are not served any more: updates come from GitHub Releases.
	for _, path := range []string{"/version.json", "/Preferans.apk", "/secret.txt", "/"} {
		if status, _ := get(path); status != http.StatusNotFound {
			t.Fatalf("%s status: %d", path, status)
		}
	}
	// No transfer is registered yet.
	if status, _ := get("/ai-transfer/abc"); status != http.StatusNotFound {
		t.Fatalf("ai-transfer without a handler: %d", status)
	}
	s.SetAITransfer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("transfer")) }))
	if status, body := get("/ai-transfer/abc"); status != http.StatusOK || body != "transfer" {
		t.Fatalf("ai-transfer: %d %q", status, body)
	}
	if _, err := StartOn("127.0.0.1", 70000); err == nil {
		t.Fatal("invalid port accepted")
	}
}