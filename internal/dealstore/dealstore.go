// Package dealstore is a small encrypted-blob store for shared Preferans
// deals. The server only ever sees authenticated, client-encrypted bytes; the
// decryption key travels in the PREFD1 code, never to the server.
package dealstore

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// MaxDealSize limits one encrypted deal body accepted by the service.
const MaxDealSize = 2 << 20

var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,64}$`)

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
	case strings.HasPrefix(r.URL.Path, "/v1/deals/"):
		s.dealsRoute(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) dealsRoute(w http.ResponseWriter, r *http.Request) {
	const prefix = "/v1/deals/"
	id := strings.TrimPrefix(r.URL.Path, prefix)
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

func (s *Server) upload(w http.ResponseWriter, r *http.Request, id string) {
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
	s.mu.Unlock()
	if err != nil && !os.IsNotExist(err) {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
