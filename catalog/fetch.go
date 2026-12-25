package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// MaxIndexBytes bounds the catalog size read into memory.
const MaxIndexBytes = 10 << 20

// HTTPError reports a non-200 response from a catalog or asset URL.
type HTTPError struct {
	URL        string
	StatusCode int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("GET %s: unexpected HTTP status %d", e.URL, e.StatusCode)
}

// Fetcher downloads files over HTTPS. The catalog is trusted from this
// GitHub repository; AppImage downloads are verified by SHA-256.
type Fetcher struct {
	client *http.Client
}

// NewFetcher returns a Fetcher using client, or a secure default when nil.
// HTTPS-only redirect handling is always installed on the resulting client.
func NewFetcher(client *http.Client) *Fetcher {
	base := client
	if base == nil {
		base = defaultClient()
	} else {
		copied := *base
		base = &copied
	}
	previousRedirect := base.CheckRedirect
	base.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" {
			return errors.New("refusing redirect to a non-HTTPS URL")
		}
		if previousRedirect != nil {
			return previousRedirect(req, via)
		}
		return nil
	}
	return &Fetcher{client: base}
}

func defaultClient() *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: time.Second,
		IdleConnTimeout:       90 * time.Second,
	}
	return &http.Client{Transport: transport}
}

// HTTPClient returns the underlying client, including its HTTPS-only redirect
// policy. Asset downloads should use it too.
func (f *Fetcher) HTTPClient() *http.Client {
	return f.client
}

// GetIndex downloads and parses the catalog index over HTTPS.
func (f *Fetcher) GetIndex(ctx context.Context, indexURL string) (Index, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	data, err := f.get(ctx, indexURL, MaxIndexBytes, "application/json")
	if err != nil {
		return Index{}, err
	}
	return ParseIndex(data)
}

func (f *Fetcher) get(ctx context.Context, rawURL string, maxBytes int64, accept string) ([]byte, error) {
	if err := ValidateHTTPSURL(rawURL); err != nil {
		return nil, fmt.Errorf("refusing to fetch %q: %w", rawURL, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &HTTPError{URL: rawURL, StatusCode: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%s is larger than the %d byte limit", rawURL, maxBytes)
	}
	return data, nil
}
