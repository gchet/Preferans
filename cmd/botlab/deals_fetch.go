package main

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"preferans/internal/dealstore"
	"preferans/internal/game"
	"preferans/internal/storage"
)

// runDealsFetch downloads every deal the service publishes and keeps it, decrypted, in a local
// directory that the other deals commands read. It only sends GET requests. The bearer token is
// read from a file and never printed.
//
//	botlab deals fetch -url https://host/deals -dir .lab/server-deals
func runDealsFetch(args []string) error {
	home, _ := os.UserHomeDir()
	fs := flag.NewFlagSet("deals fetch", flag.ContinueOnError)
	base := fs.String("url", "", "address of the deal service")
	tokenFile := fs.String("token-file", filepath.Join(home, ".preferans-deal-token"), "file holding the bearer token")
	dir := fs.String("dir", filepath.Join(".lab", "server-deals"), "directory for the downloaded deals")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if u, err := url.Parse(*base); err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("-url must be an https address")
	}
	raw, err := os.ReadFile(*tokenFile)
	if err != nil {
		return fmt.Errorf("token file: %w", err)
	}
	token := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string) ([]byte, error) {
		req, err := http.NewRequest(http.MethodGet, strings.TrimRight(*base, "/")+path, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GET %s: status %d", path, resp.StatusCode)
		}
		return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	}
	body, err := get("/v1/deals")
	if err != nil {
		return err
	}
	var list struct {
		Deals []dealstore.DealInfo `json:"deals"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return err
	}
	store := storage.Store{Dir: *dir}
	saved, failed := 0, 0
	for _, info := range list.Deals {
		rec, err := fetchDeal(get, info.ID)
		if err == nil {
			err = store.Save(info.ID, rec)
		}
		if err != nil {
			failed++
			fmt.Printf("%s: %v\n", info.ID, err)
			continue
		}
		saved++
	}
	fmt.Printf("published %d, saved %d, failed %d, in %s\n", len(list.Deals), saved, failed, *dir)
	return nil
}

func fetchDeal(get func(string) ([]byte, error), id string) (*game.DealRecord, error) {
	path := "/v1/deals/" + url.PathEscape(id)
	body, err := get(path + "/key")
	if err != nil {
		return nil, err
	}
	var answer struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, err
	}
	key, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(answer.Key, "="))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("bad key")
	}
	blob, err := get(path)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(blob) < gcm.NonceSize()+gcm.Overhead() {
		return nil, fmt.Errorf("deal too short")
	}
	plain, err := gcm.Open(nil, blob[:gcm.NonceSize()], blob[gcm.NonceSize():], []byte("Preferans-deal-v1"))
	if err != nil {
		return nil, err
	}
	rec := &game.DealRecord{}
	if err := json.Unmarshal(plain, rec); err != nil {
		return nil, err
	}
	if rec.Version != game.DealVersion || rec.Start.State == nil {
		return nil, fmt.Errorf("unsupported deal record")
	}
	return rec, nil
}
