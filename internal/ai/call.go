package ai

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// CallInfo describes one voice-model HTTP call for diagnostics. It never
// contains API keys, prompts, player audio or generated speech text.
type CallInfo struct {
	Stage            string
	Model            string
	Endpoint         string
	Status           int
	Duration         time.Duration
	RequestBytes     int
	ResponseBytes    int
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	ThoughtTokens    int
	CachedTokens     int
	FinishReason     string
	OutputChars      int
	AudioBytes       int
	RetryAfter       string
	RateLimit        string
	Error            string
	Detail           string
}

func callEndpoint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + u.Path
}

// readHTTPFailure reads a bounded provider error body and extracts only a
// short safe message. Any echoed API key is redacted before logging.
func readHTTPFailure(resp *http.Response, key string) (string, int) {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	detail := ""
	var payload struct {
		Error struct {
			Message string `json:"message"`
			Status  string `json:"status"`
			Type    string `json:"type"`
			Code    any    `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &payload) == nil && (payload.Error.Message != "" || payload.Error.Status != "" || payload.Error.Type != "") {
		parts := make([]string, 0, 2)
		label := strings.TrimSpace(payload.Error.Status)
		if label == "" {
			label = strings.TrimSpace(payload.Error.Type)
		}
		if label != "" {
			parts = append(parts, label)
		}
		if message := strings.TrimSpace(payload.Error.Message); message != "" {
			parts = append(parts, message)
		}
		detail = strings.Join(parts, ": ")
	} else {
		detail = strings.TrimSpace(string(raw))
	}
	if key != "" {
		detail = strings.ReplaceAll(detail, key, "[redacted]")
	}
	detail = strings.Join(strings.Fields(detail), " ")
	if runes := []rune(detail); len(runes) > 240 {
		detail = string(runes[:240]) + "…"
	}
	return detail, len(raw)
}

func rateLimitHeaders(h http.Header) (retryAfter, limits string) {
	retryAfter = strings.TrimSpace(h.Get("Retry-After"))
	parts := make([]string, 0, 4)
	for name, values := range h {
		lower := strings.ToLower(name)
		if lower != "x-ratelimit-limit" && lower != "x-ratelimit-remaining" && lower != "x-ratelimit-reset" && !strings.Contains(lower, "quota") {
			continue
		}
		if len(values) == 0 {
			continue
		}
		parts = append(parts, name+"="+strings.Join(values, ","))
	}
	limits = strings.Join(parts, " ")
	if runes := []rune(limits); len(runes) > 200 {
		limits = string(runes[:200]) + "…"
	}
	return retryAfter, limits
}

func httpCallError(status int, detail string) error {
	if detail == "" {
		return fmt.Errorf("HTTP %d", status)
	}
	if runes := []rune(detail); len(runes) > 200 {
		detail = string(runes[:200]) + "…"
	}
	return fmt.Errorf("HTTP %d: %s", status, detail)
}

type usageInfo struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	ThoughtTokens    int
	CachedTokens     int
}

func (u *usageInfo) apply(info *CallInfo) {
	info.PromptTokens = u.PromptTokens
	info.CompletionTokens = u.CompletionTokens
	info.TotalTokens = u.TotalTokens
	info.ThoughtTokens = u.ThoughtTokens
	info.CachedTokens = u.CachedTokens
}
