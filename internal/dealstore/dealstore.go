// Package dealstore is a small encrypted-blob store for shared Preferans
// deals. The server only ever sees authenticated, client-encrypted bytes; the
// decryption key travels in the PREFD1 code, never to the server.
package dealstore

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// MaxDealSize limits one encrypted deal body accepted by the service.
const MaxDealSize = 2 << 20

const (
	dealMetaHeader = "X-Preferans-Deal-Meta"
	dealKeyHeader  = "X-Preferans-Deal-Key"
	maxDealMeta    = 16 << 10
)

var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,64}$`)

// DealInfo is the public metadata of one published deal. The encrypted body
// stays opaque; metadata and the per-deal key are stored in a sidecar so any
// active token can list and open shared deals without a PREFD1 code.
type DealInfo struct {
	ID         string   `json:"id"`
	Table      string   `json:"table,omitempty"`
	TableName  string   `json:"tableName,omitempty"`
	Round      int      `json:"round"`
	Names      []string `json:"names,omitempty"`
	CreatedAt  int64    `json:"createdAt,omitempty"`
	FinishedAt int64    `json:"finishedAt,omitempty"`
	Complete   bool     `json:"complete"`
	Events     int      `json:"events"`
}

type dealMeta struct {
	DealInfo
	Key         string `json:"key"`
	PublishedAt int64  `json:"publishedAt"`
}

func (m dealMeta) info() DealInfo {
	return m.DealInfo
}

// Server handles PUT-like uploads, downloads and deletions of one deal per ID.
// Token is the bootstrap/admin bearer token; personal tokens are stored in the
// token registry under Dir.
type Server struct {
	Dir    string
	Token  string
	tokens *TokenStore
	mu     sync.Mutex
}

// New creates the data directory and requires a non-empty bearer token.
func New(dir, token string) (*Server, error) {
	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return nil, errors.New("dealstore: a single-line auth token is required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Server{Dir: dir, Token: token, tokens: NewTokenStore(dir)}, nil
}

type authKind int

const (
	authNone authKind = iota
	authAdmin
	authPersonal
)

type authInfo struct {
	kind  authKind
	token TokenSummary
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	auth, err := s.authorize(r)
	if err != nil {
		http.Error(w, "token registry unavailable", http.StatusInternalServerError)
		return
	}
	if auth.kind == authNone {
		w.Header().Set("WWW-Authenticate", `Bearer realm="preferans-dealstore"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch {
	case r.URL.Path == "/v1/whoami":
		s.whoami(w, r, auth)
	case r.URL.Path == "/v1/tokens" || strings.HasPrefix(r.URL.Path, "/v1/tokens/"):
		s.tokensRoute(w, r, auth)
	case r.URL.Path == "/v1/deals":
		s.listDeals(w, r)
	case strings.HasPrefix(r.URL.Path, "/v1/deals/"):
		s.dealsRoute(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) dealsRoute(w http.ResponseWriter, r *http.Request) {
	const prefix = "/v1/deals/"
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	if strings.HasSuffix(rest, "/key") {
		id := strings.TrimSuffix(rest, "/key")
		if strings.Contains(id, "/") || !validID.MatchString(id) {
			http.Error(w, "invalid deal id", http.StatusBadRequest)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.dealKey(w, id)
		return
	}
	id := rest
	if strings.Contains(id, "/") || !validID.MatchString(id) {
		http.Error(w, "invalid deal id", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.download(w, id)
	case http.MethodPost:
		s.upload(w, r, id)
	case http.MethodDelete:
		s.remove(w, id)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) authorize(r *http.Request) (authInfo, error) {
	const prefix = "Bearer "
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, prefix) {
		return authInfo{}, nil
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if token == "" {
		return authInfo{}, nil
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.Token)) == 1 {
		return authInfo{kind: authAdmin}, nil
	}
	if s.tokens == nil {
		return authInfo{}, nil
	}
	summary, ok, err := s.tokens.Match(token)
	if err != nil {
		return authInfo{}, err
	}
	if !ok {
		return authInfo{}, nil
	}
	return authInfo{kind: authPersonal, token: summary}, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (s *Server) whoami(w http.ResponseWriter, r *http.Request, auth authInfo) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if auth.kind == authAdmin {
		writeJSON(w, http.StatusOK, map[string]string{"kind": "admin"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"kind": "personal", "id": auth.token.ID, "name": auth.token.Name})
}

func (s *Server) tokensRoute(w http.ResponseWriter, r *http.Request, auth authInfo) {
	if auth.kind != authAdmin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if s.tokens == nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	if r.URL.Path == "/v1/tokens" {
		switch r.Method {
		case http.MethodGet:
			list, err := s.tokens.List()
			if err != nil {
				http.Error(w, "storage unavailable", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"tokens": list})
		case http.MethodPost:
			var body struct {
				Name string `json:"name"`
			}
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
			if err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			if err := json.Unmarshal(data, &body); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			created, err := s.tokens.Create(body.Name)
			if errors.Is(err, ErrInvalidTokenName) {
				http.Error(w, "invalid token name", http.StatusBadRequest)
				return
			}
			if err != nil {
				http.Error(w, "storage unavailable", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusCreated, created)
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/tokens/")
	if id == "" || strings.Contains(id, "/") || len(id) > 64 {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, err := s.tokens.Revoke(id); err != nil {
		if errors.Is(err, ErrTokenNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) path(id string) string {
	return filepath.Join(s.Dir, id+".bin")
}

func (s *Server) metaPath(id string) string {
	return filepath.Join(s.Dir, id+".meta")
}

func (s *Server) listDeals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	entries, err := os.ReadDir(s.Dir)
	s.mu.Unlock()
	if err != nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	type item struct {
		info dealMeta
	}
	items := make([]item, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".meta") {
			continue
		}
		id := strings.TrimSuffix(name, ".meta")
		if !validID.MatchString(id) {
			continue
		}
		s.mu.Lock()
		_, blobErr := os.Stat(s.path(id))
		s.mu.Unlock()
		if blobErr != nil {
			continue
		}
		meta, err := s.readMeta(id)
		if err != nil {
			continue
		}
		items = append(items, item{info: *meta})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].info.PublishedAt != items[j].info.PublishedAt {
			return items[i].info.PublishedAt > items[j].info.PublishedAt
		}
		return items[i].info.ID < items[j].info.ID
	})
	out := make([]DealInfo, 0, len(items))
	for _, it := range items {
		out = append(out, it.info.info())
	}
	writeJSON(w, http.StatusOK, map[string]any{"deals": out})
}

func (s *Server) dealKey(w http.ResponseWriter, id string) {
	meta, err := s.readMeta(id)
	if os.IsNotExist(err) {
		http.NotFound(w, nil)
		return
	}
	if err != nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": meta.Key})
}

func parseDealMeta(r *http.Request, id string) (*dealMeta, error) {
	metaHeader := strings.TrimSpace(r.Header.Get(dealMetaHeader))
	keyHeader := strings.TrimSpace(r.Header.Get(dealKeyHeader))
	if metaHeader == "" && keyHeader == "" {
		return nil, nil
	}
	if metaHeader == "" || keyHeader == "" {
		return nil, errors.New("deal metadata and key must be sent together")
	}
	raw, err := base64.RawURLEncoding.DecodeString(metaHeader)
	if err != nil || len(raw) > maxDealMeta {
		return nil, errors.New("invalid deal metadata")
	}
	var info DealInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, errors.New("invalid deal metadata")
	}
	key, err := base64.RawURLEncoding.DecodeString(keyHeader)
	if err != nil || len(key) != 32 {
		return nil, errors.New("invalid deal key")
	}
	if len(info.Names) > 8 {
		return nil, errors.New("too many player names")
	}
	for _, name := range info.Names {
		if len(name) > 256 {
			return nil, errors.New("player name is too long")
		}
	}
	info.ID = id
	return &dealMeta{
		DealInfo:    info,
		Key:         base64.RawURLEncoding.EncodeToString(key),
		PublishedAt: time.Now().UnixMilli(),
	}, nil
}

func (s *Server) readMeta(id string) (*dealMeta, error) {
	data, err := os.ReadFile(s.metaPath(id))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDealMeta {
		return nil, errors.New("deal metadata is too large")
	}
	var meta dealMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	if meta.ID != id || !validID.MatchString(meta.ID) {
		return nil, errors.New("invalid deal metadata id")
	}
	key, err := base64.RawURLEncoding.DecodeString(meta.Key)
	if err != nil || len(key) != 32 {
		return nil, errors.New("invalid deal key")
	}
	return &meta, nil
}

func (s *Server) saveMeta(id string, meta *dealMeta) error {
	if meta == nil {
		err := os.Remove(s.metaPath(id))
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	f, err := os.CreateTemp(s.Dir, ".deal-meta-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp, s.metaPath(id))
	}
	return err
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request, id string) {
	meta, err := parseDealMeta(r, id)
	if err != nil {
		http.Error(w, "bad deal metadata", http.StatusBadRequest)
		return
	}
	body := http.MaxBytesReader(w, r.Body, MaxDealSize)
	data, err := io.ReadAll(body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "deal too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if len(data) == 0 {
		http.Error(w, "empty deal", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	f, err := os.CreateTemp(s.Dir, ".upload-*")
	if err != nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp, s.path(id))
	}
	if err != nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	if err := s.saveMeta(id, meta); err != nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) download(w http.ResponseWriter, id string) {
	s.mu.Lock()
	data, err := os.ReadFile(s.path(id))
	s.mu.Unlock()
	if os.IsNotExist(err) {
		http.NotFound(w, nil)
		return
	}
	if err != nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) remove(w http.ResponseWriter, id string) {
	s.mu.Lock()
	err := os.Remove(s.path(id))
	if err == nil || os.IsNotExist(err) {
		metaErr := os.Remove(s.metaPath(id))
		if metaErr != nil && !os.IsNotExist(metaErr) && err == nil {
			err = metaErr
		}
	}
	s.mu.Unlock()
	if err != nil && !os.IsNotExist(err) {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
