package tools

import (
	"context"
	"strings"
)

func extractText(_ context.Context, input map[string]any) (map[string]any, error) {
	text, err := String(input, "text", 60000)
	if err != nil {
		return nil, err
	}
	return map[string]any{"text": strings.Join(strings.Fields(text), " ")}, nil
}
func init() {
	Register(Tool{"extract_text", "Normalize whitespace in supplied text", []string{"text"}, extractText})
}
