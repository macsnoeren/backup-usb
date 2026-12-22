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
	"net/http"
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
	// Timeout is the limit for one small request including the body (the
	// release description, SHA256SUMS and its signature), and for the
	// headers of the setup download.
	Timeout = 15 * time.Second
	// Stall is how long the setup download may go without any data
	// before it is given up; the whole download has no limit but the
	// size, so a slow line still gets there.
	Stall = Timeout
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
	// StallLimit replaces Stall; zero means Stall. Tests set it low.
	StallLimit time.Duration

	http   *http.Client // small requests, with Timeout
	stream *http.Client // the setup, bounded per read by the stall limit
}

func (c *Client) stall() time.Duration {
	if c.StallLimit > 0 {
		return c.StallLimit
	}
	return Stall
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

func (c *Client) clients() (small, stream *http.Client) {
	if c.http != nil {
		return c.http, c.stream
	}
	tr := &http.Transport{
		Proxy:                  http.ProxyFromEnvironment,
		ForceAttemptHTTP2:      true,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  Timeout,
		MaxResponseHeaderBytes: 64 << 10,
		IdleConnTimeout:        30 * time.Second,
	}
	redirect := func(req *http.Request, via []*http.Request) error {
		if len(via) >= MaxRedirects {
			return fmt.Errorf("%w: more than %d redirects", ErrBadHost, MaxRedirects)
		}
		return CheckURL(req.URL.String())
	}
	c.http = &http.Client{Timeout: Timeout, Transport: tr, CheckRedirect: redirect}
	c.stream = &http.Client{Transport: tr, CheckRedirect: redirect}
	return c.http, c.stream
}

// get performs a GET with the fixed headers and returns the response. The
// caller closes the body. The whole request is bounded by Timeout.
func (c *Client) get(ctx context.Context, rawURL, etag string, accept string) (*http.Response, error) {
	small, _ := c.clients()
	return c.do(ctx, small, rawURL, etag, accept)
}

// getStream is get for the setup: only the headers are bounded by
// Timeout; the caller watches the body for stalls.
func (c *Client) getStream(ctx context.Context, rawURL, accept string) (*http.Response, error) {
	_, stream := c.clients()
	return c.do(ctx, stream, rawURL, "", accept)
}

func (c *Client) do(ctx context.Context, hc *http.Client, rawURL, etag, accept string) (*http.Response, error) {
	if err := CheckURL(rawURL); err != nil {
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
	resp, err := hc.Do(req)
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
		// An ETag is only a hint; one that would not fit the state file
		// is forgotten rather than failing the check.
		st.ETag = resp.Header.Get("ETag")
		if len(st.ETag) > MaxETag {
			st.ETag = ""
		}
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
