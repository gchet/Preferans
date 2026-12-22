package dealstore

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	tokenFileVersion = 1
	tokenPrefix      = "pfdt_"
	maxTokenNameLen  = 64
)

var (
	ErrTokenNotFound    = errors.New("dealstore: token not found")
	ErrTokenAmbiguous   = errors.New("dealstore: several tokens share this name; use the token id")
	ErrInvalidTokenName = errors.New("dealstore: token name must be 1..64 printable characters")
)

// TokenRecord is the on-disk representation of one personal token. Only the
// SHA-256 hash is stored; the plaintext token is returned once on creation.
type TokenRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Hash      string `json:"hash"`
	CreatedAt int64  `json:"createdAt"`
	RevokedAt int64  `json:"revokedAt,omitempty"`
}

// TokenSummary is safe to show in lists and API responses.
type TokenSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"createdAt"`
	RevokedAt int64  `json:"revokedAt,omitempty"`
}

// CreatedToken contains the only copy of a newly issued plaintext token.
type CreatedToken struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Token     string `json:"token"`
	CreatedAt int64  `json:"createdAt"`
}

type tokenFile struct {
	Version int           `json:"version"`
	Tokens  []TokenRecord `json:"tokens"`
}

// TokenStore persists personal bearer tokens in <dir>/tokens.json. The file is
// re-read on every lookup so CLI changes take effect without a service restart.
type TokenStore struct {
	dir string
	mu  sync.Mutex
}

func NewTokenStore(dir string) *TokenStore {
	return &TokenStore{dir: dir}
}

func (s *TokenStore) file() string {
	return filepath.Join(s.dir, "tokens.json")
}

func (s *TokenStore) load() ([]TokenRecord, error) {
	data, err := os.ReadFile(s.file())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) > 1<<20 {
		return nil, errors.New("dealstore: token registry is too large")
	}
	var f tokenFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	if f.Version != 0 && f.Version != tokenFileVersion {
		return nil, errors.New("dealstore: unsupported token registry version")
	}
	return f.Tokens, nil
}

func (s *TokenStore) save(records []TokenRecord) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(tokenFile{Version: tokenFileVersion, Tokens: records}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	f, err := os.CreateTemp(s.dir, ".tokens-*")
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
		err = os.Rename(tmp, s.file())
	}
	return err
}

func cleanTokenName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxTokenNameLen || !utf8.ValidString(name) {
		return "", ErrInvalidTokenName
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", ErrInvalidTokenName
		}
	}
	return name, nil
}

func randomID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func summarize(r TokenRecord) TokenSummary {
	return TokenSummary{ID: r.ID, Name: r.Name, CreatedAt: r.CreatedAt, RevokedAt: r.RevokedAt}
}

// Create issues a new personal token and returns its plaintext value once.
func (s *TokenStore) Create(name string) (CreatedToken, error) {
	name, err := cleanTokenName(name)
	if err != nil {
		return CreatedToken{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.load()
	if err != nil {
		return CreatedToken{}, err
	}
	var id string
	for {
		id, err = randomID()
		if err != nil {
			return CreatedToken{}, err
		}
		used := false
		for _, r := range records {
			if r.ID == id {
				used = true
				break
			}
		}
		if !used {
			break
		}
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return CreatedToken{}, err
	}
	token := tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	rec := TokenRecord{
		ID:        id,
		Name:      name,
		Hash:      hex.EncodeToString(sum[:]),
		CreatedAt: time.Now().UnixMilli(),
	}
	records = append(records, rec)
	if err := s.save(records); err != nil {
		return CreatedToken{}, err
	}
	return CreatedToken{ID: rec.ID, Name: rec.Name, Token: token, CreatedAt: rec.CreatedAt}, nil
}

// List returns all tokens, including revoked ones, in creation order.
func (s *TokenStore) List() ([]TokenSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.load()
	if err != nil {
		return nil, err
	}
	out := make([]TokenSummary, 0, len(records))
	for _, r := range records {
		out = append(out, summarize(r))
	}
	return out, nil
}

// Revoke marks an active token revoked. target may be the token ID or its
// exact name; a name shared by several active tokens must be disambiguated by ID.
func (s *TokenStore) Revoke(target string) (TokenSummary, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return TokenSummary{}, ErrTokenNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.load()
	if err != nil {
		return TokenSummary{}, err
	}
	index := -1
	for i := range records {
		if records[i].RevokedAt == 0 && records[i].ID == target {
			index = i
			break
		}
	}
	if index < 0 {
		for i := range records {
			if records[i].RevokedAt != 0 || records[i].Name != target {
				continue
			}
			if index >= 0 {
				return TokenSummary{}, ErrTokenAmbiguous
			}
			index = i
		}
	}
	if index < 0 {
		return TokenSummary{}, ErrTokenNotFound
	}
	records[index].RevokedAt = time.Now().UnixMilli()
	if err := s.save(records); err != nil {
		return TokenSummary{}, err
	}
	return summarize(records[index]), nil
}

// Match finds an active personal token by its plaintext value.
func (s *TokenStore) Match(token string) (TokenSummary, bool, error) {
	if token == "" {
		return TokenSummary{}, false, nil
	}
	s.mu.Lock()
	records, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return TokenSummary{}, false, err
	}
	sum := sha256.Sum256([]byte(token))
	hash := []byte(hex.EncodeToString(sum[:]))
	found := false
	var match TokenRecord
	for _, r := range records {
		if r.RevokedAt != 0 || len(r.Hash) != len(hash) {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(r.Hash), hash) == 1 {
			found = true
			match = r
		}
	}
	if !found {
		return TokenSummary{}, false, nil
	}
	return summarize(match), true, nil
}
