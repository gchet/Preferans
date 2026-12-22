package app

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"preferans/config"
	"preferans/internal/dealstore"
	"preferans/internal/game"
)

func startDealServer(t *testing.T, token string) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	server, err := dealstore.New(dir, token)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server)
	t.Cleanup(ts.Close)
	return ts, dir
}

func TestDealPublishImportRoundTrip(t *testing.T) {
	const token = "test-service-token"
	ts, storeDir := startDealServer(t, token)
	dir := t.TempDir()
	a := prepareDealApp(t, dir, 3, 1)
	a.SetSecretCipher(testAICipher{})
	setDealAppearance(t, a, func(p *Appearance) {
		p.DealServiceURL = ts.URL
		p.DealAutoUpload = false
	})
	a.mu.Lock()
	startDealLocked(t, a)
	playDealLocked(t, a)
	id := a.saved.Deal.ID
	a.mu.Unlock()

	if err := a.SaveDealToken("bad\nvalue"); err == nil {
		t.Fatal("multi-line token accepted")
	}
	if _, err := a.DealPublish(id); err == nil {
		t.Fatal("publish without a token succeeded")
	}
	if err := a.SaveDealToken("wrong-token"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DealPublish(id); err == nil {
		t.Fatal("publish with a rejected token succeeded")
	}
	if err := a.SaveDealToken(token); err != nil {
		t.Fatal(err)
	}
	if !a.Status().DealTokenSet {
		t.Fatal("saved token is not reported")
	}
	var sealed string
	if err := a.config.Load("deal-token", &sealed); err != nil {
		t.Fatal(err)
	}
	if sealed == "" || sealed == token {
		t.Fatal("token was stored as plain text")
	}
	if opened, err := (testAICipher{}).Open(sealed); err != nil || opened != token {
		t.Fatalf("sealed token: %q %v", opened, err)
	}

	published, err := a.DealPublish(id)
	if err != nil {
		t.Fatal(err)
	}
	if published.ID != id || !strings.HasPrefix(published.Code, "PREFD1."+id+".") {
		t.Fatalf("published code: %+v", published)
	}
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	stored := false
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".bin") {
			continue
		}
		stored = true
		data, err := os.ReadFile(filepath.Join(storeDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("Host")) || bytes.Contains(data, []byte(`"events"`)) {
			t.Fatal("the service received a readable deal")
		}
	}
	if !stored {
		t.Fatal("the service did not store the deal")
	}

	bdir := t.TempDir()
	b := New(bdir)
	b.SetSecretCipher(testAICipher{})
	setDealAppearance(t, b, func(p *Appearance) { p.DealServiceURL = ts.URL })
	if err := b.SaveDealToken(token); err != nil {
		t.Fatal(err)
	}
	info, err := b.DealImport(published.Code)
	if err != nil {
		t.Fatal(err)
	}
	if info.ID != id || !info.Complete || info.Events == 0 || info.Code != published.Code || info.TableName != "Host" || info.Table == "" {
		t.Fatalf("imported deal: %+v", info)
	}
	review, err := b.DealReview(id)
	if err != nil {
		t.Fatal(err)
	}
	eventSteps := 0
	for _, step := range review.Steps {
		if step.Event != nil {
			eventSteps++
		}
	}
	if eventSteps != info.Events || len(review.Steps) < info.Events+1 || !review.Steps[len(review.Steps)-1].Final {
		t.Fatalf("review steps: %d (%d event steps) for %d events", len(review.Steps), eventSteps, info.Events)
	}
	if len(review.Steps[0].View.Players) != 3 {
		t.Fatalf("review hides hands: %+v", review.Steps[0].View.Players)
	}
	for _, p := range review.Steps[0].View.Players {
		if len(p.Cards) != 10 {
			t.Fatalf("review step 0 does not open every hand: %+v", p)
		}
	}

	_, key, err := parseDealCode(published.Code)
	if err != nil {
		t.Fatal(err)
	}
	key[0] ^= 0xff
	if _, err := b.DealImport(formatDealCode(id, key)); err == nil {
		t.Fatal("import with a wrong key succeeded")
	}
	c := New(t.TempDir())
	c.SetSecretCipher(testAICipher{})
	setDealAppearance(t, c, func(p *Appearance) { p.DealServiceURL = ts.URL })
	if err := c.SaveDealToken("wrong-token"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DealImport(published.Code); err == nil {
		t.Fatal("import with a rejected token succeeded")
	}
	c.Close()

	if err := b.SaveDealToken(""); err != nil {
		t.Fatal(err)
	}
	if b.Status().DealTokenSet {
		t.Fatal("deleted token is still reported")
	}
	if err := b.SaveDealToken(token); err != nil {
		t.Fatal(err)
	}
	b.Close()

	restarted := New(bdir)
	defer restarted.Close()
	restarted.SetSecretCipher(testAICipher{})
	if !restarted.Status().DealTokenSet {
		t.Fatal("token was lost across restart")
	}
	setDealAppearance(t, restarted, func(p *Appearance) { p.DealServiceURL = ts.URL })
	if _, err := restarted.DealPublish(id); err != nil {
		t.Fatalf("publish after restart: %v", err)
	}
}

func TestDealPublishImportWithPersonalToken(t *testing.T) {
	const adminToken = "admin-service-token"
	ts, storeDir := startDealServer(t, adminToken)
	personal, err := dealstore.NewTokenStore(storeDir).Create("Аня")
	if err != nil {
		t.Fatal(err)
	}
	a := prepareDealApp(t, t.TempDir(), 3, 1)
	defer a.Close()
	a.SetSecretCipher(testAICipher{})
	setDealAppearance(t, a, func(p *Appearance) { p.DealServiceURL = ts.URL })
	if err := a.SaveDealToken(personal.Token); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	startDealLocked(t, a)
	playDealLocked(t, a)
	id := a.saved.Deal.ID
	a.mu.Unlock()

	published, err := a.DealPublish(id)
	if err != nil {
		t.Fatal(err)
	}
	b := New(t.TempDir())
	defer b.Close()
	b.SetSecretCipher(testAICipher{})
	setDealAppearance(t, b, func(p *Appearance) { p.DealServiceURL = ts.URL })
	if err := b.SaveDealToken(personal.Token); err != nil {
		t.Fatal(err)
	}
	info, err := b.DealImport(published.Code)
	if err != nil || info.ID != id {
		t.Fatalf("import with personal token: %+v %v", info, err)
	}

	// Another user's personal token sees the shared published deal in the
	// service list and can open it without a PREFD1 code.
	boris, err := dealstore.NewTokenStore(storeDir).Create("Борис")
	if err != nil {
		t.Fatal(err)
	}
	c := New(t.TempDir())
	defer c.Close()
	c.SetSecretCipher(testAICipher{})
	setDealAppearance(t, c, func(p *Appearance) { p.DealServiceURL = ts.URL })
	if err := c.SaveDealToken(boris.Token); err != nil {
		t.Fatal(err)
	}
	shared, err := c.DealRemoteList()
	if err != nil {
		t.Fatal(err)
	}
	if len(shared) != 1 {
		t.Fatalf("shared deals: %+v", shared)
	}
	if shared[0].ID != id || !shared[0].Remote || shared[0].Code != "" || shared[0].TableName != "Host" || len(shared[0].Names) != 3 || !shared[0].Complete || shared[0].Events == 0 {
		t.Fatalf("shared deal metadata: %+v", shared[0])
	}
	if list, err := c.DealList(); err != nil || len(list) != 0 {
		t.Fatalf("remote deal appeared locally before opening: %+v %v", list, err)
	}
	review, err := c.DealReview(id)
	if err != nil || review.Deal.ID != id || len(review.Steps) < 2 {
		t.Fatalf("review of remote deal: %+v %v", review, err)
	}
	if list, err := c.DealList(); err != nil || len(list) != 1 || list[0].ID != id {
		t.Fatalf("remote deal not stored locally: %+v %v", list, err)
	}

	if _, err := dealstore.NewTokenStore(storeDir).Revoke(personal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DealPublish(id); err == nil {
		t.Fatal("publish with a revoked personal token succeeded")
	}
	if _, err := a.DealRemoteList(); err == nil {
		t.Fatal("shared list with a revoked token succeeded")
	}
	if shared, err := c.DealRemoteList(); err != nil || len(shared) != 1 || shared[0].ID != id {
		t.Fatalf("active token lost the shared deal: %+v %v", shared, err)
	}
}

func TestDealAutoUploadStoresCode(t *testing.T) {
	const token = "auto-upload-token"
	ts, _ := startDealServer(t, token)
	a := prepareDealApp(t, t.TempDir(), 3, 1)
	defer a.Close()
	a.SetSecretCipher(testAICipher{})
	setDealAppearance(t, a, func(p *Appearance) {
		p.DealServiceURL = ts.URL
		p.DealAutoUpload = true
	})
	if err := a.SaveDealToken(token); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	startDealLocked(t, a)
	playDealLocked(t, a)
	id := a.saved.Deal.ID
	a.mu.Unlock()

	deadline := time.Now().Add(5 * time.Second)
	for {
		list, err := a.DealList()
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range list {
			if d.ID != id || d.Code == "" {
				continue
			}
			if _, _, err := parseDealCode(d.Code); err != nil {
				t.Fatalf("auto-upload code: %v", err)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the finished deal was not uploaded automatically")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestDealReviewAndHint(t *testing.T) {
	a := prepareDealApp(t, t.TempDir(), 3, 1)
	defer a.Close()
	a.mu.Lock()
	startDealLocked(t, a)
	playDealLocked(t, a)
	rec := a.saved.Deal.Clone()
	a.mu.Unlock()
	if len(rec.Events) < 2 {
		t.Fatalf("too few recorded events: %d", len(rec.Events))
	}

	review, err := a.DealReview(rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Players) != 3 || review.Matched || review.Seat != rec.Players[0].Seat {
		t.Fatalf("unmatched review seat: %+v", review)
	}
	eventIndex := 0
	tricks := 0
	for i := 0; i < len(review.Steps); {
		step := review.Steps[i]
		if step.Index != i || step.View.Seat != review.Seat {
			t.Fatalf("review step %d: %+v", i, step)
		}
		if step.Final {
			if i != len(review.Steps)-1 || step.Event != nil || step.Trick {
				t.Fatalf("final review step %d: %+v", i, step)
			}
			i++
			continue
		}
		if step.Trick || step.Event == nil || step.EventIndex != eventIndex || step.Event.Action != rec.Events[eventIndex].Action {
			t.Fatalf("review event step %d (event %d): %+v", i, eventIndex, step)
		}
		i++
		eventIndex++
		if i < len(review.Steps) && review.Steps[i].Trick {
			trick := review.Steps[i]
			if trick.Index != i || trick.View.Seat != review.Seat || trick.Event != nil || trick.EventIndex != eventIndex-1 ||
				trick.View.Stage != "trick" || len(trick.View.Trick) < 3 {
				t.Fatalf("review trick step %d: %+v", i, trick)
			}
			tricks++
			i++
		}
	}
	if eventIndex != len(rec.Events) || tricks == 0 {
		t.Fatalf("review steps: %d events, %d tricks", eventIndex, tricks)
	}
	first := review.Steps[0]
	for _, p := range first.View.Players {
		if len(p.Cards) != 10 {
			t.Fatalf("review step 0 does not open every hand: %+v", p)
		}
	}
	if !review.Steps[len(review.Steps)-1].Final {
		t.Fatal("the final step is not marked")
	}

	// The profile name picks the main seat automatically, and every step,
	// including the final one, keeps that player at the bottom.
	wantSeat := rec.Players[2].Seat
	if err := a.SetName(rec.Players[2].Name); err != nil {
		t.Fatal(err)
	}
	review, err = a.DealReview(rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !review.Matched || review.Seat != wantSeat {
		t.Fatalf("matched review seat: %+v, want seat %d", review, wantSeat)
	}
	for i, step := range review.Steps {
		if step.View.Seat != wantSeat {
			t.Fatalf("review step %d seat: %d, want fixed %d", i, step.View.Seat, wantSeat)
		}
	}
	if review.Steps[len(review.Steps)-1].View.Seat != wantSeat {
		t.Fatalf("final review seat: %d, want fixed %d", review.Steps[len(review.Steps)-1].View.Seat, wantSeat)
	}
	seat := rec.Players[1].Seat
	explicit, err := a.DealReviewAt(rec.ID, seat)
	if err != nil {
		t.Fatal(err)
	}
	if explicit.Seat != seat || explicit.Matched {
		t.Fatalf("explicit review seat: %+v", explicit)
	}
	for i, step := range explicit.Steps {
		if step.View.Seat != seat {
			t.Fatalf("explicit review step %d seat: %d, want %d", i, step.View.Seat, seat)
		}
	}
	raw, err := a.RPC(Request{Action: "deal-review", ID: rec.ID, ReviewSeat: &seat})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := raw.(*DealReview); !ok || got.Seat != seat {
		t.Fatalf("deal-review RPC seat: %#v", raw)
	}

	old := config.Interface.LocalBotSearchTimeMs
	config.Interface.LocalBotSearchTimeMs = 150
	defer func() { config.Interface.LocalBotSearchTimeMs = old }()
	hint, err := a.DealHint(rec.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if hint.Command.Action == "" || hint.Search == nil || hint.Source != game.SourceLocalBot || hint.Step != 0 {
		t.Fatalf("local hint: %+v", hint)
	}

	ai := rec.Clone()
	ai.Events[0].Source = game.SourceAIModel
	ai.Events[0].Model = "test-model"
	ai.Events[0].Why = "saved explanation"
	a.mu.Lock()
	err = a.saveDealLocked(ai)
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	hint, err = a.DealHint(rec.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if hint.Source != game.SourceAIModel || hint.Model != "test-model" || hint.Why != "saved explanation" || !hint.Matches {
		t.Fatalf("AI hint: %+v", hint)
	}
	if _, err := a.DealHint(rec.ID, -1); err == nil {
		t.Fatal("negative hint step accepted")
	}
	if _, err := a.DealHint(rec.ID, len(rec.Events)); err == nil {
		t.Fatal("hint for the final position accepted")
	}
}
