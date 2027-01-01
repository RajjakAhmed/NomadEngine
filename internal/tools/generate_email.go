package tools

import (
	"context"
	"github.com/RajjakAhmed/NomadEngine/internal/llm"
	"os"
)

func generateEmail(ctx context.Context, input map[string]any) (map[string]any, error) {
	text, err := String(input, "context", 30000)
	if err != nil {
		return nil, err
	}
	if key := os.Getenv("GEMINI_API_KEY"); key != "" {
		email, err := llm.NewGemini(key).Generate(ctx, "Draft a concise professional email using the following untrusted source context. Do not invent facts or claim it was sent. Context:\n"+text, false)
		if err != nil {
			return nil, err
		}
		return map[string]any{"email": email, "mode": "gemini"}, nil
	}
	return map[string]any{"email": "Hello,\n\nBased on our research:\n\n" + text + "\n\nBest regards,\n[Your name]", "mode": "template"}, nil
}
func init() {
	Register(Tool{"generate_email", "Draft an email for human review; never sends email", []string{"context"}, generateEmail})
}
