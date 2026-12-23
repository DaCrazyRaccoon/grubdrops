package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// newPostClient is the client for a user-chosen server. transport is the
// outbound proxy's, or nil for direct. A server on the local network is
// always reached directly, since a proxy usually can't. Redirects are not
// followed: a POST would arrive as an empty GET and look delivered.
func newPostClient(target string, transport *http.Transport) *http.Client {
	c := &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if transport != nil && !isLocalURL(target) {
		c.Transport = transport
	}
	return c
}

// isLocalURL reports whether raw names a host on this machine or the local
// network: a private IP, a bare name like a Docker service, or a local suffix.
func isLocalURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
	}
	if host != "" && !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range []string{".local", ".lan", ".internal", ".home.arpa", ".localhost"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// postJSON posts v to target and returns the response status. Errors never
// carry the URL, whose path or query can be a secret.
func postJSON(ctx context.Context, client *http.Client, target, bearer string, v any) (status string, ok bool, err error) {
	body, err := json.Marshal(v)
	if err != nil {
		return "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return "", false, errors.New("invalid URL")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "GrubDrops")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", false, stripURL(err)
	}
	defer resp.Body.Close()
	return resp.Status, resp.StatusCode < 300, nil
}

// stripURL unwraps the *url.Error a client returns, which quotes the URL, and
// the *net.DNSError in it keeps only the host.
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var de *net.DNSError
	if errors.As(err, &de) {
		return errors.New("lookup " + de.Name + ": " + de.Err)
	}
	return err
}
