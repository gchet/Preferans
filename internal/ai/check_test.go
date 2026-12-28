package ai

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type keyStatus int

func (a keyStatus) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(a), Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}}, nil
}

func TestCheckGeminiKey(t *testing.T) {
	for status, rejected := range map[keyStatus]bool{200: false, 429: false, 400: true, 401: true, 403: true} {
		err := Client{HTTP: &http.Client{Transport: status}}.CheckGeminiKey(context.Background(), "AQ.test")
		if errors.Is(err, ErrKeyRejected) != rejected || (!rejected && err != nil) {
			t.Errorf("%d: %v", status, err)
		}
	}
	if err := (Client{}).CheckGeminiKey(context.Background(), "two words"); !errors.Is(err, ErrKeyRejected) {
		t.Errorf("text that is not a key: %v", err)
	}
}
