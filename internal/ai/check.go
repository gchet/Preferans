package ai

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// CheckGeminiKey makes one harmless request (the list of models) with the key.
// Google answers 400, 401 or 403 to a key it does not accept.
func (c Client) CheckGeminiKey(ctx context.Context, key string) error {
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	if strings.TrimSpace(key) == "" || strings.ContainsAny(key, " \t\r\n") {
		return ErrKeyRejected
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://generativelanguage.googleapis.com/v1beta/models?pageSize=1", nil)
	if err != nil {
		return err
	}
	req.Header.Set("x-goog-api-key", key)
	resp, err := httpClient.Do(req)
	if err != nil {
		return errors.New("network-error")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	// an exhausted quota still proves that the key is real
	case http.StatusOK, http.StatusTooManyRequests:
		return nil
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		return ErrKeyRejected
	}
	return errors.New("request-failed")
}

var ErrKeyRejected = errors.New("key-rejected")
