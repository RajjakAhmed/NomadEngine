package tools

import (
	"context"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestNetworkRestrictions(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "169.254.169.254", "10.0.0.1", "192.168.1.1", "100.64.0.1", "::1", "::ffff:127.0.0.1", "192.0.2.1"} {
		if publicIP(netip.MustParseAddr(s)) {
			t.Fatalf("allowed restricted IP %s", s)
		}
	}
	if !publicIP(netip.MustParseAddr("8.8.8.8")) {
		t.Fatal("public address rejected")
	}
	for _, s := range []string{"http://example.org", "https://localhost:8080", "https://user@example.org", "https://127.0.0.1"} {
		u, _ := url.Parse(s)
		if publicURL(u) == nil {
			t.Fatalf("allowed restricted URL %s", s)
		}
	}
}
func TestOfflineTools(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("BRAVE_SEARCH_API_KEY", "")
	if _, err := Execute(context.Background(), "web_search", map[string]any{"query": "test"}); err == nil {
		t.Fatal("search should require credentials")
	}
	out, err := Execute(context.Background(), "summarize_text", map[string]any{"text": "Test document"})
	if err != nil || out["mode"] != "offline_excerpt" {
		t.Fatalf("unexpected output %v %v", out, err)
	}
	out, err = Execute(context.Background(), "export_csv", map[string]any{"rows": []any{[]any{"name", "=SUM(1,2)"}}})
	if err != nil || !strings.Contains(out["csv"].(string), "'=SUM") {
		t.Fatalf("unsafe CSV %v %v", out, err)
	}
	if _, err = Execute(context.Background(), "export_csv", map[string]any{"rows": "invalid"}); err == nil {
		t.Fatal("invalid rows accepted")
	}
}
