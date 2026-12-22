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
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/macsnoeren/backup-usb/internal/fsx"
)

// MaxSetup bounds the Windows setup.
const MaxSetup = 200 << 20

// setupPrefix and setupSuffix frame the file name of a downloaded setup:
// USB-Backup-Setup-v1.2.3.exe. Cleanup only ever touches such names.
const (
	setupPrefix = "USB-Backup-Setup-"
	setupSuffix = ".exe"
)

// Errors of the download.
var (
	ErrNoSetup      = errors.New("the release has no Windows setup with signed checksums")
	ErrHashMismatch = errors.New("the downloaded setup does not match SHA256SUMS")
	ErrSizeMismatch = errors.New("the downloaded setup has not the announced size")
	ErrUnsupported  = errors.New("automatic download is only for Windows on amd64")
)

// DownloadDir is where setups are kept: %LOCALAPPDATA%\USB Backup\updates.
// Only on Windows; elsewhere the user installs by hand.
func DownloadDir(goos string, getenv func(string) string) (string, error) {
	if goos != "windows" {
		return "", ErrUnsupported
	}
	base := getenv("LOCALAPPDATA")
	if base == "" {
		return "", errors.New("LOCALAPPDATA is not set")
	}
	return filepath.Join(base, "USB Backup", "updates"), nil
}

// Downloaded describes a verified setup on disk.
type Downloaded struct {
	Version string `json:"version"`
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
}

// Downloader fetches and verifies the setup of a release.
type Downloader struct {
	Client *Client
	// Dir is the download folder; created when missing.
	Dir string
	// Keys are the release public keys (ReleaseKeys()).
	Keys []ed25519.PublicKey
	// Progress, if set, is called while the setup is written.
	Progress func(done, total int64)
}

// SetupFileName returns the file name of the setup for a version.
func SetupFileName(version string) string { return setupPrefix + version + setupSuffix }

// Download gets the setup of the release in st. Order: the small files
// SHA256SUMS and its signature first, the signature is checked against the
// release keys, then the setup is streamed to a .part file with its hash
// computed on the way, the size and the hash are compared, and only then is
// the file renamed. A complete file with the right hash is reused. Any
// error or cancellation leaves no .part behind.
func (d *Downloader) Download(ctx context.Context, st State) (Downloaded, error) {
	if st.Latest == "" || !hasSetup(st.Assets) {
		return Downloaded{}, ErrNoSetup
	}
	v, err := Parse(st.Latest)
	if err != nil {
		return Downloaded{}, fmt.Errorf("%w: %w", ErrNoSetup, err)
	}
	setup, _ := assetOf(st.Assets, SetupName)
	sumsAsset, _ := assetOf(st.Assets, SumsName)
	sigAsset, _ := assetOf(st.Assets, SumsSigName)
	if setup.Size <= 0 || setup.Size > MaxSetup || sumsAsset.Size > MaxSums || sigAsset.Size > 1024 {
		return Downloaded{}, fmt.Errorf("%w: announced sizes out of bounds", ErrNoSetup)
	}

	sums, err := d.fetchSmall(ctx, sumsAsset.URL, MaxSums)
	if err != nil {
		return Downloaded{}, fmt.Errorf("%s: %w", SumsName, err)
	}
	sig, err := d.fetchSmall(ctx, sigAsset.URL, 1024)
	if err != nil {
		return Downloaded{}, fmt.Errorf("%s: %w", SumsSigName, err)
	}
	// The signature must name the release the files are served under.
	if _, err := VerifySums(sums, sig, d.Keys, v.String()); err != nil {
		return Downloaded{}, err
	}
	entries, err := ParseSums(sums)
	if err != nil {
		return Downloaded{}, err
	}
	wantHex, ok := entries[SetupName]
	if !ok {
		return Downloaded{}, fmt.Errorf("%w: %s is not in SHA256SUMS", ErrNoSetup, SetupName)
	}
	want, err := hex.DecodeString(wantHex)
	if err != nil || len(want) != sha256.Size {
		return Downloaded{}, fmt.Errorf("%w: bad hash in SHA256SUMS", ErrBadSums)
	}

	if err := os.MkdirAll(d.Dir, 0o750); err != nil {
		return Downloaded{}, fmt.Errorf("create download folder: %w", err)
	}
	root, err := os.OpenRoot(d.Dir)
	if err != nil {
		return Downloaded{}, fmt.Errorf("open download folder: %w", err)
	}
	defer func() { _ = root.Close() }() // read-only handle

	name := SetupFileName(v.String())
	cleanup(root, name)
	res := Downloaded{Version: v.String(), Path: filepath.Join(d.Dir, name), SHA256: wantHex, Size: setup.Size}
	if reuse(root, name, want, setup.Size) {
		if d.Progress != nil {
			d.Progress(setup.Size, setup.Size)
		}
		return res, nil
	}
	if err := d.fetchSetup(ctx, root, name, setup, want); err != nil {
		return Downloaded{}, err
	}
	return res, nil
}

func assetOf(assets []Asset, name string) (Asset, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

// fetchSmall downloads a small file completely into memory.
func (d *Downloader) fetchSmall(ctx context.Context, rawURL string, maxSize int64) ([]byte, error) {
	resp, err := d.Client.get(ctx, rawURL, "", "application/octet-stream")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }() // read-only
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrHTTP, resp.StatusCode)
	}
	return readLimited(resp.Body, maxSize)
}

// cleanup removes a stale .part and setups of other versions. Only names
// of the form USB-Backup-Setup-<version>.exe are ever removed.
func cleanup(root *os.Root, keep string) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		if n == keep || !isSetupName(strings.TrimSuffix(n, fsx.PartSuffix)) {
			continue
		}
		if e.Type().IsRegular() || n == keep+fsx.PartSuffix {
			_ = root.Remove(n)
		}
	}
}

func isSetupName(n string) bool {
	if !strings.HasPrefix(n, setupPrefix) || !strings.HasSuffix(n, setupSuffix) {
		return false
	}
	_, err := Parse(strings.TrimSuffix(strings.TrimPrefix(n, setupPrefix), setupSuffix))
	return err == nil
}

// reuse reports whether a complete setup with the right size and hash is
// already there. It is hashed on the open handle.
func reuse(root *os.Root, name string, want []byte, size int64) bool {
	f, err := fsx.OpenRegular(root, name)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }() // read-only
	st, err := f.Stat()
	if err != nil || st.Size() != size {
		return false
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, size+1)); err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(h.Sum(nil), want) == 1
}

// fetchSetup streams the setup to name+".part" and renames it when size
// and hash are right.
func (d *Downloader) fetchSetup(ctx context.Context, root *os.Root, name string, a Asset, want []byte) (err error) {
	// The body has no overall limit but the size: a slow line may take as
	// long as it needs, as long as data keeps coming.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stall := d.Client.stall()
	var stalled atomic.Bool
	watchdog := time.AfterFunc(stall, func() { stalled.Store(true); cancel() })
	defer watchdog.Stop()
	defer func() {
		if err != nil && stalled.Load() {
			err = fmt.Errorf("read setup: no data for %s: %w", stall, context.DeadlineExceeded)
		}
	}()
	resp, err := d.Client.getStream(ctx, a.URL, "application/octet-stream")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }() // read-only
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d", ErrHTTP, resp.StatusCode)
	}
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		if n, perr := strconv.ParseInt(cl, 10, 64); perr != nil || n != a.Size {
			return fmt.Errorf("%w: announced %d, Content-Length %s", ErrSizeMismatch, a.Size, cl)
		}
	}
	part := name + fsx.PartSuffix
	f, err := fsx.CreateExclusive(root, part, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = root.Remove(part)
		}
	}()
	h := sha256.New()
	var done int64
	buf := make([]byte, 256<<10)
	lastPct := -1
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			watchdog.Reset(stall)
			done += int64(n)
			if done > a.Size {
				return fmt.Errorf("%w: more than %d bytes", ErrSizeMismatch, a.Size)
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				return fmt.Errorf("write %s: %w", part, werr)
			}
			_, _ = h.Write(buf[:n])
			if d.Progress != nil {
				if pct := int(done * 100 / a.Size); pct != lastPct {
					lastPct = pct
					d.Progress(done, a.Size)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return fmt.Errorf("read setup: %w", rerr)
		}
	}
	if done != a.Size {
		return fmt.Errorf("%w: got %d of %d bytes", ErrSizeMismatch, done, a.Size)
	}
	if subtle.ConstantTimeCompare(h.Sum(nil), want) != 1 {
		return ErrHashMismatch
	}
	if err = f.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", part, err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", part, err)
	}
	if err = fsx.RootRename(root, part, name); err != nil {
		return err
	}
	return nil
}
