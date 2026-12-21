// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Maurice Snoeren
//
// This file is part of USB Backup.
//
// USB Backup is free software: you can redistribute it and/or modify it under
// the terms of the GNU General Public License as published by the Free Software
// Foundation, either version 3 of the License, or (at your option) any later
// version.
//
// USB Backup is distributed in the hope that it will be useful, but WITHOUT ANY
// WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A
// PARTICULAR PURPOSE. See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License along with
// USB Backup. If not, see <https://www.gnu.org/licenses/>.

package update

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Names of the release files the updater uses.
const (
	SetupName   = "USB-Backup-Setup.exe"
	SumsName    = "SHA256SUMS"
	SumsSigName = "SHA256SUMS.ed25519"
)

// Network limits.
const (
	// Timeout is the limit for one request including the body.
	Timeout = 15 * time.Second
	// MaxRedirects is how many redirects are followed, all to allowed
	// hosts.
	MaxRedirects = 3
	// AutoInterval is the least time between two automatic checks.
	AutoInterval = 24 * time.Hour
)

// Errors from the network.
var (
	ErrRateLimited = errors.New("the release page refused the request for now (rate limit)")
	ErrNoRelease   = errors.New("the repository has no release")
	ErrHTTP        = errors.New("unexpected answer from the release page")
)

// Client asks the release page for the newest version.
type Client struct {
	// APIURL is the endpoint for the latest release (Repo.APIURL).
	APIURL string
	// UserAgent is sent with every request: usb-backup/<version>.
	UserAgent string
	// Now is the clock.
	Now func() time.Time
	// Insecure allows plain http to a loopback address, for a test server.
	// Only a fakes build ever sets it.
	Insecure bool

	http *http.Client
}

// Source says where a Result came from.
const (
	SourceNetwork  = "network"  // the release page was asked
	SourceCache    = "cache"    // the remembered answer, no network
	SourceDisabled = "disabled" // updateCheck is off
	SourceDev      = "dev"      // a development build never gets updates
)

// Result is the outcome of a check.
type Result struct {
	Current   string    `json:"current"`
	Latest    string    `json:"latest,omitempty"`
	Available bool      `json:"available"`
	Skipped   bool      `json:"skipped,omitempty"`
	URL       string    `json:"url,omitempty"`
	Setup     bool      `json:"setup"`
	Checked   time.Time `json:"checked,omitempty"`
	Source    string    `json:"source"`
}

// checkURL applies CheckURL, or in a test build also allows http to a
// loopback address.
func (c *Client) checkURL(raw string) error {
	if c.Insecure {
		if u, err := url.Parse(raw); err == nil && u.Scheme == "http" {
			if ip := net.ParseIP(u.Hostname()); ip != nil && ip.IsLoopback() {
				return nil
			}
		}
	}
	return CheckURL(raw)
}

func (c *Client) client() *http.Client {
	if c.http != nil {
		return c.http
	}
	tr := &http.Transport{
		Proxy:                  http.ProxyFromEnvironment,
		ForceAttemptHTTP2:      true,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:    10 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		IdleConnTimeout:        30 * time.Second,
	}
	c.http = &http.Client{
		Timeout:   Timeout,
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= MaxRedirects {
				return fmt.Errorf("%w: more than %d redirects", ErrBadHost, MaxRedirects)
			}
			return c.checkURL(req.URL.String())
		},
	}
	return c.http
}

// get performs a GET with the fixed headers and returns the response. The
// caller closes the body.
func (c *Client) get(ctx context.Context, rawURL, etag string, accept string) (*http.Response, error) {
	if err := c.checkURL(rawURL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", accept)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("release page: %w", err)
	}
	return resp, nil
}

// readLimited reads at most max bytes of a body; more is an error.
func readLimited(r io.Reader, maxSize int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	if int64(len(data)) > maxSize {
		return nil, fmt.Errorf("%w: more than %d bytes", ErrTooLarge, maxSize)
	}
	return data, nil
}

// Check asks the release page and updates st: LastCheck, ETag, Latest,
// URL and Assets. With a matching ETag the stored release is kept. The
// Result compares the newest release with current; a prerelease or draft
// is never offered.
func (c *Client) Check(ctx context.Context, current string, st *State) (Result, error) {
	resp, err := c.get(ctx, c.APIURL, st.ETag, "application/vnd.github+json")
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = resp.Body.Close() }() // read-only
	now := c.Now()
	switch resp.StatusCode {
	case http.StatusOK:
		data, err := readLimited(resp.Body, MaxReleaseJSON)
		if err != nil {
			return Result{}, err
		}
		rel, err := ParseRelease(data)
		if err != nil {
			return Result{}, err
		}
		st.LastCheck = now
		st.ETag = resp.Header.Get("ETag")
		if rel.Prerelease || rel.Draft {
			st.Latest, st.URL, st.Assets = "", "", nil
		} else {
			st.Latest, st.URL, st.Assets = rel.Tag, rel.URL, rel.Assets
		}
	case http.StatusNotModified:
		st.LastCheck = now
	case http.StatusForbidden, http.StatusTooManyRequests:
		return Result{}, ErrRateLimited
	case http.StatusNotFound:
		return Result{}, ErrNoRelease
	default:
		return Result{}, fmt.Errorf("%w: status %d", ErrHTTP, resp.StatusCode)
	}
	return Evaluate(current, *st, SourceNetwork), nil
}

// Evaluate builds the Result for current from a state, without network.
func Evaluate(current string, st State, source string) Result {
	r := Result{Current: current, Checked: st.LastCheck, Source: source}
	if !IsRelease(current) {
		r.Source = SourceDev
		return r
	}
	if st.Latest == "" {
		return r
	}
	cur, _ := Parse(current)
	latest, err := Parse(st.Latest)
	if err != nil || Compare(latest, cur) <= 0 {
		return r
	}
	r.Latest = latest.String()
	r.URL = st.URL
	r.Setup = st.Setup()
	r.Available = true
	if skip, err := Parse(st.SkipVersion); err == nil && Compare(skip, latest) == 0 {
		r.Skipped = true
	}
	return r
}

// Due reports whether an automatic check should ask the network: never
// before AutoInterval has passed since the last check.
func Due(st State, now time.Time) bool {
	return st.LastCheck.IsZero() || now.Sub(st.LastCheck) >= AutoInterval || st.LastCheck.After(now.Add(time.Hour))
}

// Quiet reports whether err is a network condition that is logged but
// never shown as an error window: offline, timeouts, rate limits, a repo
// without releases.
func Quiet(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrRateLimited) || errors.Is(err, ErrNoRelease) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return true
	}
	return strings.Contains(err.Error(), "connection refused")
}
