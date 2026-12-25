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

const (
	// MaxIndexBytes bounds the signed catalog size read into memory.
	MaxIndexBytes = 10 << 20
	maxSigBytes   = 8 << 10
)

// HTTPError reports a non-200 response from a catalog or release URL.
type HTTPError struct {
	URL        string
	StatusCode int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("GET %s: unexpected HTTP status %d", e.URL, e.StatusCode)
}

// Fetcher downloads and verifies signed files over HTTPS.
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

// GetSigned downloads dataURL and dataURL+".sig", then verifies the detached
// Ed25519 signature with pubkey before returning the data.
func (f *Fetcher) GetSigned(ctx context.Context, dataURL, pubkey string, maxBytes int64) ([]byte, error) {
	pub, err := ParsePublic(pubkey)
	if err != nil {
		return nil, fmt.Errorf("signing public key is not configured: %w", err)
	}
	data, err := f.get(ctx, dataURL, maxBytes, "application/octet-stream")
	if err != nil {
		return nil, err
	}
	sig, err := f.get(ctx, dataURL+".sig", maxSigBytes, "text/plain")
	if err != nil {
		return nil, fmt.Errorf("download signature: %w", err)
	}
	if err := Verify(pub, data, string(sig)); err != nil {
		return nil, fmt.Errorf("verify %s: %w", dataURL, err)
	}
	return data, nil
}

// GetIndex downloads, verifies, and parses the catalog index.
func (f *Fetcher) GetIndex(ctx context.Context, indexURL, pubkey string) (Index, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	data, err := f.GetSigned(ctx, indexURL, pubkey, MaxIndexBytes)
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
