package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// MaxSpeechBytes bounds a decoded TTS clip (about 20 seconds of 24 kHz mono PCM).
const MaxSpeechBytes = 1024 * 1024

// MaxRemarkAudioBytes bounds one player voice remark sent to the conversation model.
const MaxRemarkAudioBytes = 384 * 1024

// NormalizeLine keeps a conversational reply to a single short line.
func NormalizeLine(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	value = strings.Trim(value, " \t\"'«»“”„")
	runes := []rune(value)
	if len(runes) > 240 {
		value = strings.TrimSpace(string(runes[:240]))
	}
	return value
}

// Kinds of what the model heard.
const (
	HeardAddressed = "A" // said to the bots
	HeardTalk      = "T" // table talk
	HeardNoise     = "N" // a cough, a sigh, a laugh
)

// RemarkReply is what the model heard and what it would answer; Line is empty for SKIP.
type RemarkReply struct {
	Kind  string
	Heard string
	Line  string
}

// ParseRemark reads "kind|heard words|reply". A model that ignores the format
// gives just the reply, which counts as table talk.
func ParseRemark(text string) RemarkReply {
	text = strings.Join(strings.Fields(text), " ")
	r := RemarkReply{Kind: HeardTalk}
	if parts := strings.SplitN(text, "|", 3); len(parts) == 3 {
		switch kind := strings.ToUpper(strings.Trim(parts[0], " `*\"")); kind {
		case HeardAddressed, HeardTalk, HeardNoise:
			r.Kind, text = kind, parts[2]
			heard := []rune(strings.TrimSpace(parts[1]))
			r.Heard = string(heard[:min(len(heard), 160)])
		}
	}
	r.Line = NormalizeLine(strings.Trim(text, " `"))
	if strings.EqualFold(strings.TrimRight(r.Line, ".!…"), "SKIP") {
		r.Line = ""
	}
	return r
}

// Remark asks the conversation model to hear a short player voice fragment and
// react to it. It uses the native Gemini generateContent endpoint because the
// OpenAI-compatible endpoint does not accept inline audio. Empty result means
// the model chose not to react (SKIP / silence).
func (c Client) Remark(ctx context.Context, m Model, key, system string, event any, wav []byte) (RemarkReply, error) {
	if len(wav) < 44 || len(wav) > MaxRemarkAudioBytes || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return RemarkReply{}, errors.New("invalid-audio")
	}
	data, err := json.Marshal(event)
	if err != nil {
		return RemarkReply{}, err
	}
	remarkURL, err := SpeechURL(m.URL, m.Model)
	if err != nil {
		return RemarkReply{}, err
	}
	limit := m.MaxTokens
	if limit <= 0 || limit > 300 {
		limit = 300
	}
	payload := map[string]any{
		"systemInstruction": map[string]any{"parts": []any{map[string]string{"text": system}}},
		"contents": []any{map[string]any{"role": "user", "parts": []any{
			map[string]any{"inlineData": map[string]string{"mimeType": "audio/wav", "data": base64.StdEncoding.EncodeToString(wav)}},
			map[string]string{"text": string(data)},
		}}},
		"generationConfig": map[string]any{"temperature": m.Temperature, "maxOutputTokens": limit},
	}
	body, _ := json.Marshal(payload)
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, remarkURL, bytes.NewReader(body))
	if err != nil {
		return RemarkReply{}, errors.New("request-failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", key)
	resp, err := httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return RemarkReply{}, ctx.Err()
		}
		return RemarkReply{}, errors.New("network-error")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		detail, _ := readHTTPFailure(resp, key)
		return RemarkReply{}, httpCallError(resp.StatusCode, detail)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, 128*1024+1))
	if err != nil || len(data) > 128*1024 {
		return RemarkReply{}, errors.New("invalid-response")
	}
	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
	}
	if json.Unmarshal(data, &result) != nil || len(result.Candidates) == 0 {
		return RemarkReply{}, errors.New("invalid-response")
	}
	var b strings.Builder
	for _, part := range result.Candidates[0].Content.Parts {
		if !part.Thought {
			b.WriteString(part.Text)
		}
	}
	return ParseRemark(b.String()), nil
}

// Line asks the model for a short public table remark. It uses the regular
// chat-completions endpoint and never sends game commands or private state.
func (c Client) Line(ctx context.Context, m Model, key, system string, event any) (string, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return "", err
	}
	limit := m.MaxTokens
	if limit > 160 {
		limit = 160
	}
	messages := []ChatMessage{{Role: "system", Content: system}, {Role: "user", Content: string(data)}}
	payload := map[string]any{"model": m.Model, "messages": messages, "max_tokens": limit, "temperature": m.Temperature}
	body, _ := json.Marshal(payload)
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.URL, bytes.NewReader(body))
	if err != nil {
		return "", errors.New("request-failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("network-error")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		detail, _ := readHTTPFailure(resp, key)
		return "", httpCallError(resp.StatusCode, detail)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, 64*1024+1))
	if err != nil || len(data) > 64*1024 {
		return "", errors.New("invalid-response")
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Finish string `json:"finish_reason"`
		} `json:"choices"`
	}
	if json.Unmarshal(data, &result) != nil || len(result.Choices) != 1 || result.Choices[0].Finish != "stop" {
		return "", errors.New("invalid-answer")
	}
	line := NormalizeLine(result.Choices[0].Message.Content)
	if line == "" {
		return "", errors.New("invalid-answer")
	}
	return line, nil
}

// SpeechURL derives the native Gemini generateContent URL from the
// OpenAI-compatible chat-completions URL configured for the model.
func SpeechURL(chatURL, model string) (string, error) {
	if !safeModelName.MatchString(model) {
		return "", errors.New("invalid-voice")
	}
	u, err := url.Parse(chatURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid-url")
	}
	path := strings.TrimRight(u.Path, "/")
	path = strings.TrimSuffix(path, "/chat/completions")
	path = strings.TrimSuffix(path, "/openai")
	path = strings.TrimRight(path, "/")
	if path == "" {
		path = "/v1beta"
	}
	return u.Scheme + "://" + u.Host + path + "/models/" + url.PathEscape(model) + ":generateContent", nil
}

var pcmRate = regexp.MustCompile(`rate=(\d+)`)

func wavHeader(dataLen, rate int) []byte {
	header := make([]byte, 44)
	copy(header[0:4], "RIFF")
	binary.LittleEndian.PutUint32(header[4:8], uint32(36+dataLen))
	copy(header[8:12], "WAVE")
	copy(header[12:16], "fmt ")
	binary.LittleEndian.PutUint32(header[16:20], 16)
	binary.LittleEndian.PutUint16(header[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(header[22:24], 1) // mono
	binary.LittleEndian.PutUint32(header[24:28], uint32(rate))
	binary.LittleEndian.PutUint32(header[28:32], uint32(rate*2))
	binary.LittleEndian.PutUint16(header[32:34], 2)
	binary.LittleEndian.PutUint16(header[34:36], 16)
	copy(header[36:40], "data")
	binary.LittleEndian.PutUint32(header[40:44], uint32(dataLen))
	return header
}

// Speech calls Gemini TTS and returns a mono 16-bit WAV clip.
func (c Client) Speech(ctx context.Context, m Model, key, text string) ([]byte, error) {
	if strings.TrimSpace(text) == "" || len([]rune(text)) > 300 {
		return nil, errors.New("invalid-text")
	}
	speechURL, err := SpeechURL(m.URL, m.TTSModel)
	if err != nil {
		return nil, err
	}
	voice := strings.TrimSpace(m.VoiceName)
	if voice == "" {
		voice = "Kore"
	}
	// Send only the remark text: an English read-aloud instruction made TTS
	// pronounce the instruction first before the actual Russian line.
	payload := map[string]any{
		"contents": []any{map[string]any{"parts": []any{map[string]string{"text": text}}}},
		"generationConfig": map[string]any{
			"responseModalities": []string{"AUDIO"},
			"speechConfig": map[string]any{
				"voiceConfig": map[string]any{
					"prebuiltVoiceConfig": map[string]string{"voiceName": voice},
				},
			},
		},
	}
	body, _ := json.Marshal(payload)
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, speechURL, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("request-failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", key)
	resp, err := httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("network-error")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		detail, _ := readHTTPFailure(resp, key)
		return nil, httpCallError(resp.StatusCode, detail)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*MaxSpeechBytes))
	if err != nil {
		return nil, errors.New("invalid-response")
	}
	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if json.Unmarshal(data, &result) != nil || len(result.Candidates) == 0 {
		return nil, errors.New("invalid-response")
	}
	var pcm []byte
	var mime string
	for _, part := range result.Candidates[0].Content.Parts {
		if part.InlineData.Data != "" {
			pcm, err = base64.StdEncoding.DecodeString(part.InlineData.Data)
			if err != nil {
				return nil, errors.New("invalid-response")
			}
			mime = part.InlineData.MimeType
			break
		}
	}
	if len(pcm) == 0 || len(pcm) > MaxSpeechBytes {
		return nil, errors.New("invalid-answer")
	}
	// Newer TTS models return a complete WAV clip instead of raw PCM.
	if len(pcm) >= 44 && string(pcm[0:4]) == "RIFF" && string(pcm[8:12]) == "WAVE" {
		return pcm, nil
	}
	if len(pcm)%2 != 0 {
		return nil, errors.New("invalid-answer")
	}
	rate := 24000
	if match := pcmRate.FindStringSubmatch(mime); len(match) == 2 {
		if parsed, e := strconv.Atoi(match[1]); e == nil && parsed >= 8000 && parsed <= 48000 {
			rate = parsed
		}
	}
	out := append(wavHeader(len(pcm), rate), pcm...)
	return out, nil
}
