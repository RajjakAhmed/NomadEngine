package tools

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

var denied = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range denied {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
func publicURL(u *url.URL) error {
	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return fmt.Errorf("only public HTTPS URLs on port 443 are allowed")
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !publicIP(ip) {
		return fmt.Errorf("destination is not public")
	}
	return nil
}
func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("public destination lookup failed")
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, fmt.Errorf("destination is not public")
		}
	}
	d := net.Dialer{Timeout: 8 * time.Second}
	return d.DialContext(ctx, "tcp4", net.JoinHostPort(ips[0].String(), port))
}
func FetchURL(ctx context.Context, input map[string]any) (map[string]any, error) {
	target, err := String(input, "url", 2048)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(target)
	if err != nil {
		return nil, fmt.Errorf("invalid URL")
	}
	if err = publicURL(u); err != nil {
		return nil, err
	}
	transport := &http.Transport{DialContext: publicDial, TLSHandshakeTimeout: 8 * time.Second, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 {
			return fmt.Errorf("too many redirects")
		}
		return publicURL(req.URL)
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "NomadEngine/1.0")
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("webpage request failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("webpage returned HTTP %d", res.StatusCode)
	}
	typ := strings.ToLower(res.Header.Get("Content-Type"))
	if !strings.Contains(typ, "text/html") && !strings.Contains(typ, "text/plain") {
		return nil, fmt.Errorf("unsupported content type")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1024*1024+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > 1024*1024 {
		return nil, fmt.Errorf("webpage too large")
	}
	text := string(raw)
	if strings.Contains(typ, "text/html") {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(text))
		if err != nil {
			return nil, err
		}
		doc.Find("script,style,noscript,nav,footer").Remove()
		text = doc.Find("body").Text()
	}
	text = strings.Join(strings.Fields(text), " ")
	r := []rune(text)
	if len(r) > 12000 {
		text = string(r[:12000])
	}
	if text == "" {
		return nil, fmt.Errorf("no readable text")
	}
	return map[string]any{"text": text, "url": res.Request.URL.String()}, nil
}
func init() {
	Register(Tool{"fetch_url", "Fetch readable text from a public HTTPS URL", []string{"url"}, FetchURL})
}
