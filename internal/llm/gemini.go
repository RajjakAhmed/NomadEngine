package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"
)

type GeminiClient struct {
	APIKey string
	Model  string
}

func NewGemini(apiKey string) *GeminiClient {
	model := os.Getenv("GEMINI_MODEL")
	if model == "" {
		model = "gemini-2.5-flash"
	}
	return &GeminiClient{APIKey: apiKey, Model: model}
}

var modelName = regexp.MustCompile("^[a-zA-Z0-9._-]+$")

func (g *GeminiClient) Generate(ctx context.Context, prompt string, structured bool) (string, error) {
	if g.APIKey == "" || !modelName.MatchString(g.Model) {
		return "", fmt.Errorf("Gemini is not configured")
	}
	config := map[string]any{"maxOutputTokens": 4096}
	if structured {
		config["responseMimeType"] = "application/json"
	}
	data, err := json.Marshal(map[string]any{"contents": []any{map[string]any{"parts": []any{map[string]string{"text": prompt}}}}, "generationConfig": config})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://generativelanguage.googleapis.com/v1beta/models/"+g.Model+":generateContent", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.APIKey)
	client := &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("Gemini request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("Gemini returned HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1024*1024+1))
	if err != nil {
		return "", err
	}
	if len(raw) > 1024*1024 {
		return "", fmt.Errorf("Gemini response too large")
	}
	var payload struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err = json.Unmarshal(raw, &payload); err != nil {
		return "", fmt.Errorf("invalid Gemini response")
	}
	if len(payload.Candidates) == 0 {
		return "", fmt.Errorf("Gemini returned no candidates")
	}
	text := ""
	for _, part := range payload.Candidates[0].Content.Parts {
		text += part.Text
	}
	if text == "" {
		return "", fmt.Errorf("Gemini returned no text")
	}
	return text, nil
}
