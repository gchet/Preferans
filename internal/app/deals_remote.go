package app

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"preferans/config"
	"preferans/internal/game"
	"preferans/locales"
	"regexp"
	"strings"
	"time"
)

const (
	dealCodePrefix = "PREFD1"
	dealAAD        = "Preferans-deal-v1"
	dealMaxBody    = 2 << 20
	dealMetaHeader = "X-Preferans-Deal-Meta"
	dealKeyHeader  = "X-Preferans-Deal-Key"
)

var dealIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,64}$`)

// DealPublishResult carries the short code that lets another device fetch the
// encrypted deal from the user's own service. The key never leaves the device
// except inside this code, so the service only ever sees ciphertext.
type DealPublishResult struct {
	ID   string `json:"id"`
	Code string `json:"code"`
}

func dealError(key string, args ...any) error {
	return locales.Errorf(key, args...)
}

func (a *App) initDeals() {
	a.dealCodes = map[string]string{}
	var sealed string
	if err := a.config.Load("deal-token", &sealed); err == nil {
		sealed = strings.TrimSpace(sealed)
		if sealed != "" {
			a.dealSealed = sealed
			if a.secretCipher != nil {
				if token, openErr := a.secretCipher.Open(sealed); openErr == nil {
					a.dealToken = token
				} else {
					a.logLocked("%s", locales.Text("go.internal.app.deals.text006"))
				}
			}
		}
	} else if !os.IsNotExist(err) {
		a.logLocked("%s", locales.Text("go.internal.app.deals.text006"))
	}
	var codes map[string]string
	if err := a.config.Load("deal-codes", &codes); err == nil && codes != nil {
		a.dealCodes = codes
	} else if err != nil && !os.IsNotExist(err) {
		a.logLocked("%s: %v", locales.Text("go.internal.app.deals.text018"), err)
	}
}

func (a *App) dealServiceLocked() (string, error) {
	base := strings.TrimSpace(a.appearance.DealServiceURL)
	if base == "" {
		return "", dealError("go.internal.app.deals.text004")
	}
	if err := config.ValidateHTTPURL(base); err != nil {
		return "", dealError("go.internal.app.deals.text004")
	}
	u, err := url.Parse(base)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", dealError("go.internal.app.deals.text004")
	}
	return strings.TrimRight(base, "/"), nil
}

func (a *App) dealTokenLocked() (string, error) {
	if a.dealToken != "" {
		return a.dealToken, nil
	}
	if a.dealSealed == "" {
		return "", dealError("go.internal.app.deals.text007")
	}
	if a.secretCipher == nil {
		return "", dealError("go.internal.app.deals.text008")
	}
	token, err := a.secretCipher.Open(a.dealSealed)
	if err != nil || token == "" {
		return "", dealError("go.internal.app.deals.text007")
	}
	a.dealToken = token
	return token, nil
}

// SaveDealToken stores the service bearer token encrypted by the platform
// vault. An empty value forgets the token.
func (a *App) SaveDealToken(value string) error {
	value = strings.TrimSpace(value)
	if len(value) > 4096 || strings.ContainsAny(value, "\r\n") {
		return dealError("go.internal.app.deals.text019")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if value == "" {
		if err := a.config.Delete("deal-token"); err != nil {
			return err
		}
		a.dealToken, a.dealSealed = "", ""
		return nil
	}
	if a.secretCipher == nil {
		return dealError("go.internal.app.deals.text008")
	}
	sealed, err := a.secretCipher.Seal(value)
	if err != nil {
		return dealError("go.internal.app.deals.text014", err)
	}
	if err := a.config.Save("deal-token", sealed); err != nil {
		return dealError("go.internal.app.deals.text014", err)
	}
	a.dealSealed, a.dealToken = sealed, value
	return nil
}

func (a *App) rememberDealCode(id, code string) {
	if a.dealCodes == nil {
		a.dealCodes = map[string]string{}
	}
	if a.dealCodes[id] == code {
		return
	}
	a.dealCodes[id] = code
	if err := a.config.Save("deal-codes", a.dealCodes); err != nil {
		a.logLocked("%s: %v", locales.Text("go.internal.app.deals.text018"), err)
	}
}

func dealEndpoint(base, id string) string {
	return base + "/v1/deals/" + url.PathEscape(id)
}

func dealHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func dealCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("invalid deal key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func sealDeal(key, plain []byte) ([]byte, error) {
	gcm, err := dealCipher(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, []byte(dealAAD)), nil
}

func openDeal(key, encrypted []byte) ([]byte, error) {
	gcm, err := dealCipher(key)
	if err != nil {
		return nil, err
	}
	if len(encrypted) < gcm.NonceSize()+gcm.Overhead() {
		return nil, errors.New("deal ciphertext too short")
	}
	nonce := encrypted[:gcm.NonceSize()]
	return gcm.Open(nil, nonce, encrypted[gcm.NonceSize():], []byte(dealAAD))
}

func formatDealCode(id string, key []byte) string {
	return dealCodePrefix + "." + id + "." + base64.RawURLEncoding.EncodeToString(key)
}

func parseDealCode(code string) (string, []byte, error) {
	parts := strings.Split(strings.TrimSpace(code), ".")
	if len(parts) != 3 || parts[0] != dealCodePrefix || !dealIDPattern.MatchString(parts[1]) {
		return "", nil, dealError("go.internal.app.deals.text009")
	}
	key, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[2], "="))
	if err != nil || len(key) != 32 {
		return "", nil, dealError("go.internal.app.deals.text009")
	}
	return parts[1], key, nil
}

func dealHTTPError(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return dealError("go.internal.app.deals.text011")
	case http.StatusNotFound:
		return dealError("go.internal.app.deals.text010")
	case http.StatusRequestEntityTooLarge:
		return dealError("go.internal.app.deals.text012")
	default:
		return dealError("go.internal.app.deals.text015", resp.StatusCode)
	}
}

// DealPublish encrypts one locally saved deal and uploads it to the configured
// service. The returned code contains the deal ID and the encryption key.
func (a *App) DealPublish(id string) (*DealPublishResult, error) {
	id = strings.TrimSpace(id)
	if !dealIDPattern.MatchString(id) {
		return nil, dealError("go.internal.app.deals.text002")
	}
	a.mu.Lock()
	var rec game.DealRecord
	if err := a.deals.Load(id, &rec); err != nil {
		a.mu.Unlock()
		if errors.Is(err, os.ErrNotExist) {
			return nil, dealError("go.internal.app.deals.text002")
		}
		return nil, err
	}
	if rec.Version != game.DealVersion || rec.Start.State == nil || !rec.Complete {
		a.mu.Unlock()
		return nil, dealError("go.internal.app.deals.text002")
	}
	base, err := a.dealServiceLocked()
	if err != nil {
		a.mu.Unlock()
		return nil, err
	}
	token, err := a.dealTokenLocked()
	if err != nil {
		a.mu.Unlock()
		return nil, err
	}
	a.mu.Unlock()

	plain, err := json.Marshal(&rec)
	if err != nil {
		return nil, err
	}
	if len(plain) > dealMaxBody-64 {
		return nil, dealError("go.internal.app.deals.text012")
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	encrypted, err := sealDeal(key, plain)
	if err != nil {
		return nil, err
	}
	if len(encrypted) > dealMaxBody {
		return nil, dealError("go.internal.app.deals.text012")
	}
	metaJSON, err := json.Marshal(dealInfo(&rec))
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, dealEndpoint(base, id), bytes.NewReader(encrypted))
	if err != nil {
		return nil, dealError("go.internal.app.deals.text004")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set(dealMetaHeader, base64.RawURLEncoding.EncodeToString(metaJSON))
	req.Header.Set(dealKeyHeader, base64.RawURLEncoding.EncodeToString(key))
	resp, err := dealHTTPClient().Do(req)
	if err != nil {
		return nil, dealError("go.internal.app.deals.text005", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, dealHTTPError(resp)
	}
	code := formatDealCode(id, key)
	a.mu.Lock()
	a.rememberDealCode(id, code)
	a.mu.Unlock()
	return &DealPublishResult{ID: id, Code: code}, nil
}

// DealImport downloads a deal by its PREFD1 code, verifies it by replaying the
// whole deal, and stores it in the local list.
func (a *App) DealImport(code string) (*DealInfo, error) {
	id, key, err := parseDealCode(code)
	if err != nil {
		return nil, err
	}
	code = strings.TrimSpace(code)
	a.mu.Lock()
	base, err := a.dealServiceLocked()
	var token string
	if err == nil {
		token, err = a.dealTokenLocked()
	}
	a.mu.Unlock()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, dealEndpoint(base, id), nil)
	if err != nil {
		return nil, dealError("go.internal.app.deals.text004")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := dealHTTPClient().Do(req)
	if err != nil {
		return nil, dealError("go.internal.app.deals.text005", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, dealHTTPError(resp)
	}
	encrypted, err := io.ReadAll(io.LimitReader(resp.Body, dealMaxBody+1))
	if err != nil {
		return nil, dealError("go.internal.app.deals.text005", err)
	}
	if len(encrypted) > dealMaxBody {
		return nil, dealError("go.internal.app.deals.text012")
	}
	plain, err := openDeal(key, encrypted)
	if err != nil {
		return nil, dealError("go.internal.app.deals.text013")
	}
	var rec game.DealRecord
	if err := json.Unmarshal(plain, &rec); err != nil {
		return nil, dealError("go.internal.app.deals.text013")
	}
	if rec.Version != game.DealVersion || rec.Start.State == nil || rec.ID != id {
		return nil, dealError("go.internal.app.deals.text013")
	}
	if _, err := game.Replay(&rec); err != nil {
		return nil, dealError("go.internal.app.deals.text013")
	}
	a.mu.Lock()
	if err := a.deals.Save(id, &rec); err != nil {
		a.mu.Unlock()
		return nil, err
	}
	a.trimDealsLocked()
	a.rememberDealCode(id, code)
	info := a.dealInfoLocked(&rec)
	a.mu.Unlock()
	return &info, nil
}

// DealRemoteList returns metadata of all deals published to the configured
// service. Any active token sees the same shared list; no local code is
// required. Deals are marked Remote so the UI can avoid offering publish and
// delete actions for another user's copy.
func (a *App) DealRemoteList() ([]DealInfo, error) {
	a.mu.Lock()
	configured := strings.TrimSpace(a.appearance.DealServiceURL) != "" && (a.dealToken != "" || a.dealSealed != "")
	var base, token string
	var err error
	if configured {
		base, err = a.dealServiceLocked()
		if err == nil {
			token, err = a.dealTokenLocked()
		}
	}
	a.mu.Unlock()
	if !configured {
		return []DealInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, base+"/v1/deals", nil)
	if err != nil {
		return nil, dealError("go.internal.app.deals.text004")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := dealHTTPClient().Do(req)
	if err != nil {
		return nil, dealError("go.internal.app.deals.text005", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		// A service build without the shared list endpoint still works for
		// publishing and loading by code; treat it as an empty shared list.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return []DealInfo{}, nil
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, dealHTTPError(resp)
	}
	var payload struct {
		Deals []DealInfo `json:"deals"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return nil, dealError("go.internal.app.deals.text013")
	}
	for i := range payload.Deals {
		payload.Deals[i].Remote = true
		payload.Deals[i].Code = ""
	}
	return payload.Deals, nil
}

// DealRemoteImport downloads the key for a published deal and imports the
// encrypted deal through the normal PREFD1 path. It lets any active token open
// a shared deal from the remote list without asking the publisher for a code.
func (a *App) DealRemoteImport(id string) (*DealInfo, error) {
	id = strings.TrimSpace(id)
	if !dealIDPattern.MatchString(id) {
		return nil, dealError("go.internal.app.deals.text002")
	}
	a.mu.Lock()
	base, err := a.dealServiceLocked()
	var token string
	if err == nil {
		token, err = a.dealTokenLocked()
	}
	a.mu.Unlock()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, dealEndpoint(base, id)+"/key", nil)
	if err != nil {
		return nil, dealError("go.internal.app.deals.text004")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := dealHTTPClient().Do(req)
	if err != nil {
		return nil, dealError("go.internal.app.deals.text005", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, dealHTTPError(resp)
	}
	var payload struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&payload); err != nil {
		return nil, dealError("go.internal.app.deals.text013")
	}
	key, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(payload.Key))
	if err != nil || len(key) != 32 {
		return nil, dealError("go.internal.app.deals.text013")
	}
	return a.DealImport(formatDealCode(id, key))
}

// maybeAutoUploadLocked starts a background upload after a finished deal has
// been stored. The lock is not held during the network request.
func (a *App) maybeAutoUploadLocked(rec *game.DealRecord) {
	if rec == nil || !a.appearance.DealAutoUpload || strings.TrimSpace(a.appearance.DealServiceURL) == "" {
		return
	}
	if a.dealSealed == "" && a.dealToken == "" {
		return
	}
	id := rec.ID
	go func() {
		if _, err := a.DealPublish(id); err != nil {
			a.mu.Lock()
			a.logLocked("%s", locales.Format("go.internal.app.deals.text016", err))
			a.mu.Unlock()
		}
	}()
}
