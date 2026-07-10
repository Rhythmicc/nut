package inspect

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Result struct {
	Target    string     `json:"target"`
	Host      string     `json:"host"`
	Addresses []string   `json:"addresses"`
	HTTP      HTTPResult `json:"http"`
}

type HTTPResult struct {
	URL             string        `json:"url"`
	Status          string        `json:"status"`
	Duration        time.Duration `json:"duration"`
	Server          string        `json:"server,omitempty"`
	ContentType     string        `json:"content_type,omitempty"`
	ContentLength   int64         `json:"content_length,omitempty"`
	TLSVersion      string        `json:"tls_version,omitempty"`
	TLSCipher       string        `json:"tls_cipher,omitempty"`
	CertificateDNS  []string      `json:"certificate_dns_names,omitempty"`
	CertificateEnds time.Time     `json:"certificate_expires_at,omitempty"`
}

func Run(ctx context.Context, target string) (Result, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return Result{}, fmt.Errorf("target is required")
	}
	requestURL := target
	if !strings.Contains(requestURL, "://") {
		requestURL = "https://" + requestURL
	}
	parsed, err := url.ParseRequestURI(requestURL)
	if err != nil || parsed.Hostname() == "" {
		return Result{}, fmt.Errorf("invalid target %q", target)
	}

	result := Result{Target: target, Host: parsed.Hostname()}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, result.Host)
	if err != nil {
		return result, fmt.Errorf("resolve %s: %w", result.Host, err)
	}
	seen := make(map[string]struct{})
	for _, address := range addresses {
		value := address.IP.String()
		if _, exists := seen[value]; !exists {
			seen[value] = struct{}{}
			result.Addresses = append(result.Addresses, value)
		}
	}
	sort.Strings(result.Addresses)

	client := &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			TLSHandshakeTimeout:   8 * time.Second,
			ResponseHeaderTimeout: 8 * time.Second,
		},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, parsed.String(), nil)
	if err != nil {
		return result, err
	}
	request.Header.Set("User-Agent", "nut/0.1")
	started := time.Now()
	response, err := client.Do(request)
	result.HTTP.Duration = time.Since(started)
	if err != nil {
		return result, fmt.Errorf("inspect HTTP endpoint: %w", err)
	}
	defer response.Body.Close()
	result.HTTP.URL = response.Request.URL.String()
	result.HTTP.Status = response.Status
	result.HTTP.Server = response.Header.Get("Server")
	result.HTTP.ContentType = response.Header.Get("Content-Type")
	result.HTTP.ContentLength = response.ContentLength
	if response.TLS != nil {
		result.HTTP.TLSVersion = tlsVersion(response.TLS.Version)
		result.HTTP.TLSCipher = tls.CipherSuiteName(response.TLS.CipherSuite)
		if len(response.TLS.PeerCertificates) > 0 {
			certificate := response.TLS.PeerCertificates[0]
			result.HTTP.CertificateDNS = append([]string(nil), certificate.DNSNames...)
			result.HTTP.CertificateEnds = certificate.NotAfter
		}
	}
	return result, nil
}

func tlsVersion(version uint16) string {
	switch version {
	case tls.VersionTLS10:
		return "TLS 1.0"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS13:
		return "TLS 1.3"
	default:
		return fmt.Sprintf("0x%04x", version)
	}
}
