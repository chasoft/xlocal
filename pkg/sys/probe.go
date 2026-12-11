package sys

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/peterldowns/localias/pkg/domain"
)

// ProbeResult captures end-to-end verification results for a configured alias.
type ProbeResult struct {
	Alias       string
	URL         string
	Host        string
	DNSResolved bool
	ResolvedIPs []string
	TLSChecked  bool
	TLSTrusted  bool
	TLSError    string
	HTTPStatus  int
	Reachable   bool
	Error       string
	Latency     time.Duration
}

// ProbeAlias tests DNS resolution, TLS verification, and HTTP reachability for an alias.
func ProbeAlias(alias string, caddyStatePath string, timeout time.Duration) ProbeResult {
	scheme, host, err := domain.Parse(alias)
	res := ProbeResult{
		Alias: alias,
		URL:   domain.DisplayURL(alias),
		Host:  host,
	}
	if err != nil {
		res.Error = err.Error()
		return res
	}

	start := time.Now()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	ips, dnsErr := net.DefaultResolver.LookupHost(ctx, host)
	if dnsErr != nil {
		res.Error = fmt.Sprintf("DNS lookup failed: %v", dnsErr)
		res.Latency = time.Since(start)
		return res
	}
	res.DNSResolved = true
	res.ResolvedIPs = ips

	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}
	if scheme == "https" {
		res.TLSChecked = true
		pool, poolErr := loadCertPool(caddyStatePath)
		if poolErr == nil {
			tlsCfg.RootCAs = pool
		}
	}

	transport := &http.Transport{
		TLSClientConfig: tlsCfg,
		DialContext: (&net.Dialer{
			Timeout: timeout,
		}).DialContext,
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, res.URL, nil)
	if err != nil {
		res.Error = err.Error()
		res.Latency = time.Since(start)
		return res
	}

	resp, httpErr := client.Do(req)
	res.Latency = time.Since(start)
	if httpErr != nil {
		if scheme == "https" && isTLSError(httpErr) {
			res.TLSError = httpErr.Error()
		}
		res.Error = httpErr.Error()
		return res
	}
	defer resp.Body.Close()

	if scheme == "https" {
		res.TLSTrusted = true
	}
	res.HTTPStatus = resp.StatusCode
	res.Reachable = true
	return res
}

func loadCertPool(caddyStatePath string) (*x509.CertPool, error) {
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if caddyStatePath != "" {
		if pemData, rErr := os.ReadFile(RootCertPath(caddyStatePath)); rErr == nil {
			pool.AppendCertsFromPEM(pemData)
		}
	}
	return pool, nil
}

func isTLSError(err error) bool {
	var certErr x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var invalidErr x509.CertificateInvalidError
	return errors.As(err, &certErr) || errors.As(err, &hostErr) || errors.As(err, &invalidErr)
}
