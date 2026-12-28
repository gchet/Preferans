package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"preferans/internal/ai"
)

// CheckGeminiKey tries a key before it is saved. The key is not stored or logged here.
func (a *App) CheckGeminiKey(secret string) error {
	a.mu.Lock()
	client := a.ai.client
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err := client.CheckGeminiKey(ctx, strings.TrimSpace(secret))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ai.ErrKeyRejected):
		return aiError("gemini-key-rejected")
	}
	return aiError("gemini-unreachable")
}
