package planner

import (
	"context"
	"testing"
)

func TestOfflinePlanAndReferences(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	steps, mode, err := Plan(context.Background(), "Summarize https://example.com and draft an email")
	if err != nil || mode != "rules" || len(steps) != 3 {
		t.Fatalf("unexpected plan: %v, %s, %v", steps, mode, err)
	}
	result, err := Resolve(steps[2].Input, map[int]map[string]any{2: {"summary": "test research"}})
	if err != nil || result["context"] != "test research" {
		t.Fatalf("unexpected reference resolution: %v %v", result, err)
	}
}
func TestRejectInvalidPlan(t *testing.T) {
	cases := [][]PlannedStep{
		{},
		{{Action: "unknown", Input: map[string]any{}}},
		{{Action: "fetch_url", Input: map[string]any{"url": "$step.2.url"}}},
		{{Action: "fetch_url", Input: map[string]any{"url": 42}}},
		{{Action: "fetch_url", Input: map[string]any{}}},
	}
	for _, steps := range cases {
		if Validate(steps) == nil {
			t.Fatalf("accepted invalid plan: %v", steps)
		}
	}
}
func TestUnsupportedGoalNoKey(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("BRAVE_SEARCH_API_KEY", "")
	if _, _, err := Plan(context.Background(), "Do anything"); err == nil {
		t.Fatal("should reject unsupported goal")
	}
}
