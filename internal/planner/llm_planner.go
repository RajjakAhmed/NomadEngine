package planner

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/RajjakAhmed/NomadEngine/internal/llm"
	"github.com/RajjakAhmed/NomadEngine/internal/tools"
	"os"
	"strings"
)

func LLMPlan(ctx context.Context, goal string, client *llm.GeminiClient) ([]PlannedStep, error) {
	var descriptions strings.Builder
	for _, t := range tools.ListTools() {
		if t.Name == "web_search" && os.Getenv("BRAVE_SEARCH_API_KEY") == "" {
			continue
		}
		fmt.Fprintf(&descriptions, "%s: %s; required inputs: %s\n", t.Name, t.Description, strings.Join(t.Required, ", "))
	}
	prompt := fmt.Sprintf("Convert the user goal into a JSON array of 1-12 executable steps. Only use listed tools. Each step has action and input. Use exact string references $step.1.text, $step.2.summary, etc to earlier outputs, with 1-based step indices. Never invent search results, URLs or user data. Return [] if unsupported. No markdown.\nTools:\n%s\nOutput fields: fetch_url text,url; extract_text text; web_search text,url,results; summarize_text summary; generate_email email; export_csv csv,filename.\nGoal: %s", descriptions.String(), goal)
	reply, err := client.Generate(ctx, prompt, true)
	if err != nil {
		return nil, err
	}
	var steps []PlannedStep
	if err = json.Unmarshal([]byte(reply), &steps); err != nil {
		return nil, fmt.Errorf("AI returned invalid plan JSON")
	}
	if err = Validate(steps); err != nil {
		return nil, err
	}
	for _, s := range steps {
		if s.Action == "web_search" && os.Getenv("BRAVE_SEARCH_API_KEY") == "" {
			return nil, fmt.Errorf("web search is not configured")
		}
	}
	return steps, nil
}
