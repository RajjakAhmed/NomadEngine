package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func webSearch(ctx context.Context, input map[string]any) (map[string]any, error) {
	query, err := String(input, "query", 500)
	if err != nil {
		return nil, err
	}
	key := os.Getenv("BRAVE_SEARCH_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("web search requires BRAVE_SEARCH_API_KEY")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.search.brave.com/res/v1/web/search?q="+url.QueryEscape(query)+"&count=5", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", key)
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("search request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("search returned HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1024*1024+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > 1024*1024 {
		return nil, fmt.Errorf("search response too large")
	}
	var payload struct {
		Web struct {
			Results []struct{ Title, URL, Description string } `json:"results"`
		} `json:"web"`
	}
	if err = json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("invalid search response")
	}
	results := []map[string]string{}
	lines := []string{}
	for _, r := range payload.Web.Results {
		results = append(results, map[string]string{"title": r.Title, "url": r.URL, "description": r.Description})
		lines = append(lines, r.Title+"\n"+r.URL+"\n"+r.Description)
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no search results")
	}
	return map[string]any{"results": results, "url": results[0]["url"], "text": strings.Join(lines, "\n\n")}, nil
}
func init() {
	Register(Tool{"web_search", "Search Brave and return actual results, first URL and snippets", []string{"query"}, webSearch})
}
