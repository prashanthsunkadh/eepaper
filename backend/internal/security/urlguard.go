package security

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// SanitizePublicWebURL ensures user/admin-supplied links (such as ad target_url, ad image_url, or tenant logo_url)
// only use safe http(s):// schemes or local /media/ paths, blocking javascript:, data:, file:, and vbscript: URIs.
func SanitizePublicWebURL(raw string, allowRelativeMedia bool) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if allowRelativeMedia && strings.HasPrefix(s, "/media/") && !strings.Contains(s, "..") && !strings.HasPrefix(s, "//") {
		return s, nil
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", errors.New("invalid URL format")
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || strings.TrimSpace(u.Host) == "" {
		return "", errors.New("URL must start with https:// or http:// (or /media/ for local uploads)")
	}
	return u.String(), nil
}

// ValidateSafeExternalFetchURL verifies that an outbound webhook media URL uses HTTPS (or HTTP in dev)
// and does not target localhost, private RFC1918 networks, or cloud metadata endpoints (169.254.169.254).
func ValidateSafeExternalFetchURL(rawURL string, requireHTTPS bool) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return errors.New("invalid pdf_url")
	}
	scheme := strings.ToLower(u.Scheme)
	if requireHTTPS && scheme != "https" {
		return errors.New("pdf_url must use https:// in production")
	}
	if scheme != "https" && scheme != "http" {
		return errors.New("pdf_url must use https:// or http://")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return errors.New("pdf_url missing hostname")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") {
		return errors.New("pdf_url cannot target internal or localhost hosts")
	}
	if ip := net.ParseIP(host); ip != nil && isDisallowedFetchIP(ip) {
		return fmt.Errorf("pdf_url target IP %s is disallowed", ip.String())
	}
	return nil
}

func isDisallowedFetchIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() ||
		ip.IsMulticast()
}

// NewSSRFSafeHTTPClient returns an http.Client whose socket dialer verifies resolved IP addresses
// at connect time (defeating DNS-rebinding SSRF against 127.0.0.1, RFC1918 LANs, and 169.254.169.254).
func NewSSRFSafeHTTPClient(timeout time.Duration, requireHTTPS bool) *http.Client {
	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip != nil && isDisallowedFetchIP(ip) {
				return fmt.Errorf("blocked outbound connection to private/metadata IP %s", ip.String())
			}
			return nil
		},
	}

	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       60 * time.Second,
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return ValidateSafeExternalFetchURL(req.URL.String(), requireHTTPS)
		},
	}
}
