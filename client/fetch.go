package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// MaxInfoBytes bounds one app entry size read into memory.
const MaxInfoBytes = 1 << 20

// HTTPError reports a non-200 response from a manifest or asset URL.
type HTTPError struct {
	URL        string
	StatusCode int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("GET %s: unexpected HTTP status %d", e.URL, e.StatusCode)
}

// Fetcher downloads files over HTTPS. AppImage downloads are verified by
// the SHA-256 values pinned in the source's appimage.json manifest.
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
	base.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" {
			return errors.New("refusing redirect to a non-HTTPS URL")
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

// GetManifest downloads and parses the appimage.json at rawURL over HTTPS.
// The returned App's Source is rawURL; its Name is left empty for the
// client to choose locally.
func (f *Fetcher) GetManifest(ctx context.Context, rawURL string) (App, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	data, err := f.get(ctx, rawURL, MaxInfoBytes, "application/json")
	if err != nil {
		return App{}, err
	}
	app, err := ParseInfo(data)
	if err != nil {
		return App{}, err
	}
	app.Source = rawURL
	return app, nil
}

// ResolveSource fetches the manifest for a source. Short names are looked
// up in listingsBase (or DefaultListingsBase when empty). Repository sources
// try the pinned branch or main then master; a 404 on one candidate moves
// to the next and any other error aborts. The returned App's Source is the
// URL that served the manifest.
func (f *Fetcher) ResolveSource(ctx context.Context, src Source, bases map[string]string, listingsBase string) (App, error) {
	if src.Listing != "" {
		rawURL := src.ListingURL(listingsBase)
		app, err := f.GetManifest(ctx, rawURL)
		if err != nil {
			var httpErr *HTTPError
			if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound {
				return App{}, fmt.Errorf("no listing found for %q (tried %s): %w", src.Listing, rawURL, err)
			}
			return App{}, err
		}
		app.SourceRepo = src.WebURL()
		return app, nil
	}
	urls := src.Candidates(bases)
	var lastErr error
	for _, rawURL := range urls {
		app, err := f.GetManifest(ctx, rawURL)
		if err == nil {
			app.SourceRepo = src.WebURL()
			return app, nil
		}
		var httpErr *HTTPError
		if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound {
			lastErr = err
			continue
		}
		return App{}, err
	}
	return App{}, fmt.Errorf("no appimage.json found in source (tried %s): %w", strings.Join(urls, ", "), lastErr)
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
