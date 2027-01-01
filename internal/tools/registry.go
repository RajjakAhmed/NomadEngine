package tools

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

type Tool struct {
	Name, Description string
	Required          []string
	Run               func(context.Context, map[string]any) (map[string]any, error)
}

var registry = map[string]Tool{}

func Register(t Tool)                 { registry[t.Name] = t }
func Lookup(name string) (Tool, bool) { t, ok := registry[name]; return t, ok }
func ListTools() []Tool {
	out := make([]Tool, 0, len(registry))
	for _, t := range registry {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func Execute(ctx context.Context, name string, input map[string]any) (map[string]any, error) {
	t, ok := Lookup(name)
	if !ok {
		return nil, fmt.Errorf("unknown tool %s", name)
	}
	for _, k := range t.Required {
		if input[k] == nil {
			return nil, fmt.Errorf("missing input: %s", k)
		}
	}
	return t.Run(ctx, input)
}
func String(input map[string]any, key string, max int) (string, error) {
	s, ok := input[key].(string)
	s = strings.TrimSpace(s)
	if !ok || s == "" || len(s) > max {
		return "", fmt.Errorf("%s must be nonempty text, maximum %d bytes", key, max)
	}
	return s, nil
}
