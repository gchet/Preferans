package dealstore

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func request(t *testing.T, h http.Handler, method, path, token string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestDealStoreLifecycle(t *testing.T) {
	s, err := New(t.TempDir(), "secret-token")
	if err != nil {
		t.Fatal(err)
	}
	const id = "abcdef0123456789abcdef0123456789"
	payload := []byte("encrypted-bytes")
	const token = "secret-token"

	if w := request(t, s, http.MethodGet, "/v1/deals/"+id, "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized GET: %d", w.Code)
	}
	if w := request(t, s, http.MethodPost, "/v1/deals/"+id, "wrong", payload); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token POST: %d", w.Code)
	}
	if w := request(t, s, http.MethodGet, "/v1/deals/"+id, token, nil); w.Code != http.StatusNotFound {
		t.Fatalf("missing GET: %d", w.Code)
	}
	if w := request(t, s, http.MethodPost, "/v1/deals/"+id, token, payload); w.Code != http.StatusNoContent {
		t.Fatalf("upload: %d %s", w.Code, w.Body.String())
	}
	w := request(t, s, http.MethodGet, "/v1/deals/"+id, token, nil)
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), payload) {
		t.Fatalf("download: %d %q", w.Code, w.Body.Bytes())
	}
	if w := request(t, s, http.MethodPost, "/v1/deals/"+id, token, []byte("replacement")); w.Code != http.StatusNoContent {
		t.Fatalf("overwrite: %d", w.Code)
	}
	if w := request(t, s, http.MethodGet, "/v1/deals/"+id, token, nil); w.Code != http.StatusOK || w.Body.String() != "replacement" {
		t.Fatalf("overwritten download: %d %q", w.Code, w.Body.String())
	}
	if w := request(t, s, http.MethodDelete, "/v1/deals/"+id, token, nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", w.Code)
	}
	if w := request(t, s, http.MethodGet, "/v1/deals/"+id, token, nil); w.Code != http.StatusNotFound {
		t.Fatalf("deleted GET: %d", w.Code)
	}
	if w := request(t, s, http.MethodDelete, "/v1/deals/"+id, token, nil); w.Code != http.StatusNoContent {
		t.Fatalf("repeated delete: %d", w.Code)
	}
}

func TestDealStoreSharedListAndKey(t *testing.T) {
	dir := t.TempDir()
	const admin = "admin-token"
	s, err := New(dir, admin)
	if err != nil {
		t.Fatal(err)
	}
	anya := createToken(t, s, admin, "Аня")
	boris := createToken(t, s, admin, "Борис")
	const id = "shared-deal-1234"
	key := bytes.Repeat([]byte{7}, 32)
	meta, err := json.Marshal(DealInfo{
		ID:        "ignored",
		Table:     "table-1",
		TableName: "Host",
		Round:     2,
		Names:     []string{"Аня", "Боб", "Вика"},
		CreatedAt: 1700000000000,
		Complete:  true,
		Events:    5,
	})
	if err != nil {
		t.Fatal(err)
	}
	upload := func(token, dealID string, metaJSON, keyBytes []byte, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/deals/"+dealID, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if metaJSON != nil {
			req.Header.Set(dealMetaHeader, base64.RawURLEncoding.EncodeToString(metaJSON))
		}
		if keyBytes != nil {
			req.Header.Set(dealKeyHeader, base64.RawURLEncoding.EncodeToString(keyBytes))
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		return w
	}

	if w := upload(anya.Token, id, meta, key, []byte("ciphertext")); w.Code != http.StatusNoContent {
		t.Fatalf("upload with metadata: %d %s", w.Code, w.Body.String())
	}
	if w := upload(anya.Token, "old-deal-1234", nil, nil, []byte("legacy")); w.Code != http.StatusNoContent {
		t.Fatalf("legacy upload: %d %s", w.Code, w.Body.String())
	}
	if w := upload(anya.Token, "bad-deal-1234", meta, nil, []byte("ciphertext")); w.Code != http.StatusBadRequest {
		t.Fatalf("upload with metadata but no key: %d", w.Code)
	}
	if w := upload(anya.Token, "bad-deal-1234", meta, key[:16], []byte("ciphertext")); w.Code != http.StatusBadRequest {
		t.Fatalf("upload with short key: %d", w.Code)
	}

	w := request(t, s, http.MethodGet, "/v1/deals", boris.Token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("shared list: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), `"key"`) || strings.Contains(w.Body.String(), base64.RawURLEncoding.EncodeToString(key)) {
		t.Fatalf("shared list leaked the deal key: %s", w.Body.String())
	}
	var listed struct {
		Deals []DealInfo `json:"deals"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Deals) != 1 {
		t.Fatalf("shared list entries: %+v", listed.Deals)
	}
	got := listed.Deals[0]
	if got.ID != id || got.Table != "table-1" || got.TableName != "Host" || got.Round != 2 || len(got.Names) != 3 || !got.Complete || got.Events != 5 {
		t.Fatalf("shared list deal: %+v", got)
	}
	if w := request(t, s, http.MethodPost, "/v1/deals", boris.Token, []byte("{}")); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /v1/deals: %d", w.Code)
	}
	w = request(t, s, http.MethodGet, "/v1/deals/"+id+"/key", boris.Token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("deal key: %d %s", w.Code, w.Body.String())
	}
	var keyResp struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &keyResp); err != nil || keyResp.Key != base64.RawURLEncoding.EncodeToString(key) {
		t.Fatalf("deal key response: %+v %v", keyResp, err)
	}
	if w := request(t, s, http.MethodGet, "/v1/deals/old-deal-1234/key", boris.Token, nil); w.Code != http.StatusNotFound {
		t.Fatalf("legacy deal key: %d", w.Code)
	}
	if w := request(t, s, http.MethodGet, "/v1/deals/"+id+"/key", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous deal key: %d", w.Code)
	}

	if w := request(t, s, http.MethodDelete, "/v1/deals/"+id, boris.Token, nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete shared deal: %d", w.Code)
	}
	w = request(t, s, http.MethodGet, "/v1/deals", boris.Token, nil)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), id) {
		t.Fatalf("deleted deal still listed: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s, http.MethodGet, "/v1/deals/"+id+"/key", boris.Token, nil); w.Code != http.StatusNotFound {
		t.Fatalf("deleted deal key: %d", w.Code)
	}
}

func TestDealStoreRejectsBadRequests(t *testing.T) {
	s, err := New(t.TempDir(), "tok")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/v1/deals/", "/v1/deals/short", "/v1/deals/../escape", "/v1/deals/a/b", "/other/abcdefgh"} {
		if w := request(t, s, http.MethodGet, path, "tok", nil); w.Code != http.StatusNotFound && w.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	if w := request(t, s, http.MethodPost, "/v1/deals/validid123", "tok", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("empty upload: %d", w.Code)
	}
	tooBig := strings.Repeat("x", MaxDealSize+1)
	if w := request(t, s, http.MethodPost, "/v1/deals/validid123", "tok", []byte(tooBig)); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload: %d", w.Code)
	}
	if w := request(t, s, http.MethodPut, "/v1/deals/validid123", "tok", []byte("x")); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("PUT: %d", w.Code)
	}
	if _, err := New(t.TempDir(), " "); err == nil {
		t.Fatal("empty token accepted")
	}
}

func createToken(t *testing.T, h http.Handler, adminToken, name string) CreatedToken {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"name": name})
	w := request(t, h, http.MethodPost, "/v1/tokens", adminToken, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create token %q: %d %s", name, w.Code, w.Body.String())
	}
	var created CreatedToken
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	return created
}

func TestDealStorePersonalTokens(t *testing.T) {
	dir := t.TempDir()
	const admin = "admin-token"
	s, err := New(dir, admin)
	if err != nil {
		t.Fatal(err)
	}
	if w := request(t, s, http.MethodGet, "/v1/whoami", admin, nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"admin"`) {
		t.Fatalf("admin whoami: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s, http.MethodGet, "/v1/tokens", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous token list: %d", w.Code)
	}
	if w := request(t, s, http.MethodPost, "/v1/tokens", admin, []byte(`{"name":""}`)); w.Code != http.StatusBadRequest {
		t.Fatalf("empty token name: %d", w.Code)
	}
	if w := request(t, s, http.MethodPost, "/v1/tokens", admin, []byte(`{"name":"bad\nname"}`)); w.Code != http.StatusBadRequest {
		t.Fatalf("multiline token name: %d", w.Code)
	}

	created := createToken(t, s, admin, "Аня")
	if created.ID == "" || !strings.HasPrefix(created.Token, tokenPrefix) || created.Name != "Аня" || created.CreatedAt == 0 {
		t.Fatalf("created token: %+v", created)
	}
	registry, err := os.ReadFile(filepath.Join(dir, "tokens.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(registry, []byte(created.Token)) || bytes.Contains(registry, []byte("hash\":"+string(created.Token))) {
		t.Fatal("plaintext token was written to the registry")
	}
	if !bytes.Contains(registry, []byte(created.ID)) || !bytes.Contains(registry, []byte(`"hash"`)) {
		t.Fatalf("token registry missing record: %s", registry)
	}

	if w := request(t, s, http.MethodGet, "/v1/whoami", created.Token, nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), created.ID) || !strings.Contains(w.Body.String(), "Аня") {
		t.Fatalf("personal whoami: %d %s", w.Code, w.Body.String())
	}
	const id = "personal-deal-1234"
	payload := []byte("encrypted-personal")
	if w := request(t, s, http.MethodPost, "/v1/deals/"+id, created.Token, payload); w.Code != http.StatusNoContent {
		t.Fatalf("personal upload: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s, http.MethodGet, "/v1/deals/"+id, created.Token, nil); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), payload) {
		t.Fatalf("personal download: %d %q", w.Code, w.Body.Bytes())
	}

	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		path := "/v1/tokens"
		if method == http.MethodDelete {
			path += "/" + created.ID
		}
		if w := request(t, s, method, path, created.Token, []byte(`{"name":"x"}`)); w.Code != http.StatusForbidden {
			t.Fatalf("personal token %s %s: %d", method, path, w.Code)
		}
	}

	w := request(t, s, http.MethodGet, "/v1/tokens", admin, nil)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), created.Token) || strings.Contains(w.Body.String(), `"hash"`) {
		t.Fatalf("token list leaked secrets: %d %s", w.Code, w.Body.String())
	}
	var listed struct {
		Tokens []TokenSummary `json:"tokens"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Tokens) != 1 || listed.Tokens[0].ID != created.ID || listed.Tokens[0].Name != "Аня" || listed.Tokens[0].RevokedAt != 0 {
		t.Fatalf("token list: %+v", listed.Tokens)
	}

	second := createToken(t, s, admin, "Аня")
	if second.ID == created.ID || second.Token == created.Token {
		t.Fatalf("second token collided: %+v", second)
	}
	store := NewTokenStore(dir)
	if _, err := store.Revoke("Аня"); !errors.Is(err, ErrTokenAmbiguous) {
		t.Fatalf("ambiguous revoke: %v", err)
	}
	if w := request(t, s, http.MethodDelete, "/v1/tokens/"+created.ID, admin, nil); w.Code != http.StatusNoContent {
		t.Fatalf("revoke token: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s, http.MethodGet, "/v1/whoami", created.Token, nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token accepted: %d", w.Code)
	}
	if w := request(t, s, http.MethodGet, "/v1/deals/"+id, created.Token, nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token downloaded deal: %d", w.Code)
	}
	if w := request(t, s, http.MethodGet, "/v1/deals/"+id, second.Token, nil); w.Code != http.StatusOK {
		t.Fatalf("second token download: %d", w.Code)
	}
	if w := request(t, s, http.MethodDelete, "/v1/tokens/"+created.ID, admin, nil); w.Code != http.StatusNotFound {
		t.Fatalf("revoked token revoked twice: %d", w.Code)
	}

	restarted, err := New(dir, admin)
	if err != nil {
		t.Fatal(err)
	}
	if w := request(t, restarted, http.MethodGet, "/v1/whoami", created.Token, nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token survived restart: %d", w.Code)
	}
	if w := request(t, restarted, http.MethodGet, "/v1/whoami", second.Token, nil); w.Code != http.StatusOK {
		t.Fatalf("active token lost across restart: %d", w.Code)
	}
	revoked, err := NewTokenStore(dir).Revoke("Аня")
	if err != nil || revoked.ID != second.ID {
		t.Fatalf("revoke by unique name: %+v %v", revoked, err)
	}
	if _, ok, err := NewTokenStore(dir).Match(second.Token); err != nil || ok {
		t.Fatalf("revoked token still matches: ok=%v err=%v", ok, err)
	}
	if _, err := NewTokenStore(dir).Revoke("missing"); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("missing revoke: %v", err)
	}
}

func TestTokenStoreValidation(t *testing.T) {
	store := NewTokenStore(t.TempDir())
	for _, name := range []string{"", " ", strings.Repeat("x", maxTokenNameLen+1), "a\nb", "a\tb"} {
		if _, err := store.Create(name); !errors.Is(err, ErrInvalidTokenName) {
			t.Fatalf("name %q: %v", name, err)
		}
	}
	created, err := store.Create("  Игрок 1  ")
	if err != nil || created.Name != "Игрок 1" {
		t.Fatalf("trimmed name: %+v %v", created, err)
	}
	list, err := store.List()
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("list: %+v %v", list, err)
	}
	summary, ok, err := store.Match(created.Token)
	if err != nil || !ok || summary.ID != created.ID {
		t.Fatalf("match: %+v %v %v", summary, ok, err)
	}
	if _, ok, err := store.Match(created.Token + "x"); err != nil || ok {
		t.Fatalf("wrong token matched: %v %v", ok, err)
	}
}
