package planner

import (
	"context"
	"fmt"
	"github.com/RajjakAhmed/NomadEngine/internal/llm"
	"github.com/RajjakAhmed/NomadEngine/internal/tools"
	"github.com/RajjakAhmed/NomadEngine/internal/workflow"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type PlannedStep = workflow.PlanStep

var refPattern = regexp.MustCompile(`^\$step\.([1-9][0-9]*)\.([a-z_]+)$`)
var fields = map[string]map[string]bool{
	"fetch_url": {"text": true, "url": true}, "extract_text": {"text": true}, "summarize_text": {"summary": true, "mode": true}, "generate_email": {"email": true, "mode": true}, "web_search": {"text": true, "url": true, "results": true}, "export_csv": {"csv": true, "filename": true},
}

func Validate(steps []PlannedStep) error {
	if len(steps) == 0 || len(steps) > 12 {
		return fmt.Errorf("plan must contain 1–12 steps")
	}
	for i, s := range steps {
		tool, ok := tools.Lookup(s.Action)
		if !ok {
			return fmt.Errorf("step %d: unknown tool %q", i+1, s.Action)
		}
		allowed := map[string]bool{}
		for _, key := range tool.Required {
			allowed[key] = true
		}
		for key := range s.Input {
			if !allowed[key] {
				return fmt.Errorf("step %d: unexpected input %s", i+1, key)
			}
		}
		for _, key := range tool.Required {
			v, ok := s.Input[key]
			if !ok || v == nil {
				return fmt.Errorf("step %d: missing %s", i+1, key)
			}
			if str, ok := v.(string); ok {
				if strings.TrimSpace(str) == "" || len(str) > 60000 {
					return fmt.Errorf("step %d: invalid %s", i+1, key)
				}
				if strings.HasPrefix(str, "$step.") {
					m := refPattern.FindStringSubmatch(str)
					if len(m) != 3 {
						return fmt.Errorf("step %d: invalid reference", i+1)
					}
					n, err := strconv.Atoi(m[1])
					if err != nil || n < 1 || n > i || !fields[steps[n-1].Action][m[2]] {
						return fmt.Errorf("step %d: reference must point to an earlier step output", i+1)
					}
				} else if key == "rows" {
					return fmt.Errorf("step %d: rows must be arrays", i+1)
				}
			} else if key == "rows" {
				if _, ok := v.([]any); !ok {
					return fmt.Errorf("step %d: rows must be arrays", i+1)
				}
			} else {
				return fmt.Errorf("step %d: %s must be text or a step reference", i+1, key)
			}
		}
	}
	return nil
}
func Resolve(input map[string]any, outputs map[int]map[string]any) (map[string]any, error) {
	result := map[string]any{}
	for key, value := range input {
		if str, ok := value.(string); ok && strings.HasPrefix(str, "$step.") {
			m := refPattern.FindStringSubmatch(str)
			if len(m) != 3 {
				return nil, fmt.Errorf("invalid reference")
			}
			n, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, err
			}
			v, ok := outputs[n][m[2]]
			if !ok {
				return nil, fmt.Errorf("step %d output %s missing", n, m[2])
			}
			result[key] = v
		} else {
			result[key] = value
		}
	}
	return result, nil
}

var urlPattern = regexp.MustCompile(`https://[^\s<>"']+`)

func Plan(ctx context.Context, goal string) ([]PlannedStep, string, error) {
	goal = strings.TrimSpace(goal)
	if goal == "" || len(goal) > 12000 {
		return nil, "", fmt.Errorf("goal must contain 1–12000 bytes")
	}
	if key := os.Getenv("GEMINI_API_KEY"); key != "" {
		steps, err := LLMPlan(ctx, goal, llm.NewGemini(key))
		if err != nil {
			return nil, "", err
		}
		return steps, "gemini", nil
	}
	// Deterministic, intentionally restricted offline planning.
	lower := strings.ToLower(goal)
	var steps []PlannedStep
	if u := urlPattern.FindString(goal); u != "" {
		u = strings.TrimRight(u, ".,;!)")
		steps = append(steps, PlannedStep{Action: "fetch_url", Input: map[string]any{"url": u}})
		steps = append(steps, PlannedStep{Action: "summarize_text", Input: map[string]any{"text": "$step.1.text"}})
		if strings.Contains(lower, "email") {
			steps = append(steps, PlannedStep{Action: "generate_email", Input: map[string]any{"context": "$step.2.summary"}})
		}
	} else if strings.HasPrefix(lower, "summarize:") {
		steps = []PlannedStep{{Action: "summarize_text", Input: map[string]any{"text": strings.TrimSpace(goal[len("summarize:"):])}}}
	} else if strings.HasPrefix(lower, "draft email:") {
		steps = []PlannedStep{{Action: "generate_email", Input: map[string]any{"context": strings.TrimSpace(goal[len("draft email:"):])}}}
	} else if strings.HasPrefix(lower, "search:") && os.Getenv("BRAVE_SEARCH_API_KEY") != "" {
		steps = []PlannedStep{{Action: "web_search", Input: map[string]any{"query": strings.TrimSpace(goal[len("search:"):])}}, {Action: "summarize_text", Input: map[string]any{"text": "$step.1.text"}}}
	} else {
		return nil, "", fmt.Errorf("without Gemini, use a public HTTPS URL, 'Summarize: text', 'Draft email: context', or configure a search provider and use 'Search: query'")
	}
	if err := Validate(steps); err != nil {
		return nil, "", err
	}
	return steps, "rules", nil
}
