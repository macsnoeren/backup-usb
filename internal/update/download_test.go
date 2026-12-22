//go:build integration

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
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/macsnoeren/backup-usb/internal/testutil"
)

// releaseFiles serves the three files of a release and counts requests.
type releaseFiles struct {
	setup, sums, sig []byte
	setupHits        atomic.Int32
	// wrongLength announces another Content-Length for the setup.
	wrongLength bool
	// slow sends the setup in two halves with a pause, for cancelling;
	// pause is that pause (default 300 ms).
	slow  bool
	pause time.Duration
	// drip sends the setup in ten pieces 100 ms apart: slow but alive.
	drip bool
	// serve replaces the setup bytes actually sent.
	serve []byte
}

func (r *releaseFiles) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	switch req.URL.Path {
	case "/" + SumsName:
		_, _ = w.Write(r.sums)
	case "/" + SumsSigName:
		_, _ = w.Write(r.sig)
	case "/" + SetupName:
		r.setupHits.Add(1)
		body := r.setup
		if r.serve != nil {
			body = r.serve
		}
		if r.wrongLength {
			w.Header().Set("Content-Length", "5")
			_, _ = w.Write([]byte("12345"))
			return
		}
		if r.slow {
			pause := r.pause
			if pause == 0 {
				pause = 300 * time.Millisecond
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			_, _ = w.Write(body[:len(body)/2])
			w.(http.Flusher).Flush()
			time.Sleep(pause)
			_, _ = w.Write(body[len(body)/2:])
			return
		}
		if r.drip {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			n := len(body) / 10
			for i := 0; i < 10; i++ {
				end := (i + 1) * n
				if i == 9 {
					end = len(body)
				}
				_, _ = w.Write(body[i*n : end])
				w.(http.Flusher).Flush()
				time.Sleep(100 * time.Millisecond)
			}
			return
		}
		_, _ = w.Write(body)
	default:
		http.NotFound(w, req)
	}
}

type dlWorld struct {
	t     *testing.T
	files *releaseFiles
	srv   *httptest.Server
	dir   string
	d     *Downloader
	st    State
	pub   ed25519.PublicKey
	priv  ed25519.PrivateKey
}

func newDL(t *testing.T) *dlWorld {
	t.Helper()
	insecureLoopback = true
	priv := ed25519.NewKeyFromSeed(testutil.TestSigningSeed(t, "signing"))
	pub := priv.Public().(ed25519.PublicKey)
	setup := []byte(strings.Repeat("MZ setup bytes ", 20000)) // 300 KB
	sum := sha256.Sum256(setup)
	sums := []byte(hex.EncodeToString(sum[:]) + "  " + SetupName + "\n" + strings.Repeat("ab", 32) + "  other.zip\n")
	sig, err := SignSums(priv, "v0.4.0", sums)
	if err != nil {
		t.Fatal(err)
	}
	files := &releaseFiles{setup: setup, sums: sums, sig: sig}
	srv := httptest.NewServer(files)
	t.Cleanup(srv.Close)
	w := &dlWorld{t: t, files: files, srv: srv, dir: filepath.Join(t.TempDir(), "updates"), pub: pub, priv: priv}
	w.d = &Downloader{Client: &Client{UserAgent: "usb-backup/test", Now: time.Now}, Dir: w.dir, Keys: []ed25519.PublicKey{pub}}
	w.st = State{Latest: "v0.4.0", URL: "https://github.com/a/b/releases/tag/v0.4.0", Assets: []Asset{
		{Name: SetupName, URL: srv.URL + "/" + SetupName, Size: int64(len(setup))},
		{Name: SumsName, URL: srv.URL + "/" + SumsName, Size: int64(len(sums))},
		{Name: SumsSigName, URL: srv.URL + "/" + SumsSigName, Size: int64(len(sig))},
	}}
	return w
}

func (w *dlWorld) noPart() {
	w.t.Helper()
	entries, _ := os.ReadDir(w.dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			w.t.Fatalf(".part left behind: %s", e.Name())
		}
	}
}

func TestDownloadGood(t *testing.T) {
	w := newDL(t)
	var last int64
	calls := 0
	w.d.Progress = func(done, total int64) {
		calls++
		if done < last || total != int64(len(w.files.setup)) {
			t.Errorf("progress went back: %d after %d (total %d)", done, last, total)
		}
		last = done
	}
	res, err := w.d.Download(context.Background(), w.st)
	if err != nil {
		t.Fatal(err)
	}
	if res.Version != "v0.4.0" || res.Path != filepath.Join(w.dir, "USB-Backup-Setup-v0.4.0.exe") || res.Size != int64(len(w.files.setup)) {
		t.Errorf("result: %+v", res)
	}
	data, err := os.ReadFile(res.Path)
	if err != nil || string(data) != string(w.files.setup) {
		t.Fatalf("file: %v", err)
	}
	sum := sha256.Sum256(data)
	if res.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("sha256 = %s", res.SHA256)
	}
	if last != int64(len(w.files.setup)) || calls < 2 {
		t.Errorf("progress: last=%d calls=%d", last, calls)
	}
	w.noPart()
	w.d.Progress = nil

	// A second download reuses the file.
	res2, err := w.d.Download(context.Background(), w.st)
	if err != nil || res2 != res || w.files.setupHits.Load() != 1 {
		t.Fatalf("reuse: %+v %v hits=%d", res2, err, w.files.setupHits.Load())
	}
	// A damaged file is downloaded again.
	if err := os.WriteFile(res.Path, append(data[:len(data)-1], 'X'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.d.Download(context.Background(), w.st); err != nil || w.files.setupHits.Load() != 2 {
		t.Fatalf("redownload: %v hits=%d", err, w.files.setupHits.Load())
	}
	if again, _ := os.ReadFile(res.Path); string(again) != string(w.files.setup) {
		t.Fatal("damaged file not replaced")
	}
}

func TestDownloadCleansOtherVersions(t *testing.T) {
	w := newDL(t)
	if err := os.MkdirAll(w.dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"USB-Backup-Setup-v0.3.0.exe", "USB-Backup-Setup-v0.4.0.exe.part", "USB-Backup-Setup-v0.3.9.exe.part", "notes.txt", "USB-Backup-Setup-latest.exe"} {
		if err := os.WriteFile(filepath.Join(w.dir, n), []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.d.Download(context.Background(), w.st); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(w.dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	want := "USB-Backup-Setup-latest.exe USB-Backup-Setup-v0.4.0.exe notes.txt"
	if got := strings.Join(names, " "); got != want {
		t.Fatalf("folder after download: %q, want %q", got, want)
	}
}

func TestDownloadWrongHash(t *testing.T) {
	w := newDL(t)
	w.files.serve = append([]byte(nil), w.files.setup...)
	w.files.serve[10] ^= 1
	_, err := w.d.Download(context.Background(), w.st)
	if !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(w.dir, "USB-Backup-Setup-v0.4.0.exe")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("bad file kept")
	}
	w.noPart()
}

func TestDownloadBadSignatureStopsEarly(t *testing.T) {
	w := newDL(t)
	w.files.sig = []byte("Zm9v\n")
	if _, err := w.d.Download(context.Background(), w.st); !errors.Is(err, ErrReleaseSignature) {
		t.Fatalf("err = %v", err)
	}
	if w.files.setupHits.Load() != 0 {
		t.Fatal("setup downloaded despite a bad signature")
	}
	// Another key signed the sums.
	other := ed25519.NewKeyFromSeed(testutil.TestSigningSeed(t, "signing-other"))
	w.files.sig, _ = SignSums(other, "v0.4.0", w.files.sums)
	if _, err := w.d.Download(context.Background(), w.st); !errors.Is(err, ErrReleaseSignature) || w.files.setupHits.Load() != 0 {
		t.Fatalf("other key: %v hits=%d", err, w.files.setupHits.Load())
	}
	// No key configured in this build.
	w.d.Keys = nil
	if _, err := w.d.Download(context.Background(), w.st); !errors.Is(err, ErrNoReleaseKey) {
		t.Fatalf("no key: %v", err)
	}
	if _, err := os.Stat(w.dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("folder created before the signature was checked")
	}
}

// The same, genuinely signed files of an older release served under a
// newer tag (someone with the release page but not the key) are refused:
// the signature names the version.
func TestDownloadRefusesRepublishedRelease(t *testing.T) {
	w := newDL(t)
	w.files.sig, _ = SignSums(w.priv, "v0.3.5", w.files.sums)
	_, err := w.d.Download(context.Background(), w.st)
	if !errors.Is(err, ErrWrongVersion) {
		t.Fatalf("err = %v", err)
	}
	if w.files.setupHits.Load() != 0 {
		t.Fatal("setup downloaded despite the wrong version")
	}
	if _, err := os.Stat(w.dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("folder created before the version was checked")
	}
}

// A slow line is fine as long as data keeps coming; a line that goes
// silent for longer than the stall limit is given up, without a .part.
func TestDownloadSlowAndStalled(t *testing.T) {
	w := newDL(t)
	w.d.Client.StallLimit = 400 * time.Millisecond
	w.files.drip = true // 1 s in all, never 400 ms silent
	got, err := w.d.Download(context.Background(), w.st)
	if err != nil {
		t.Fatalf("drip: %v", err)
	}
	if got.Size != int64(len(w.files.setup)) {
		t.Fatalf("size %d", got.Size)
	}
	if err := os.Remove(got.Path); err != nil {
		t.Fatal(err)
	}
	w.files.drip, w.files.slow, w.files.pause = false, true, 900*time.Millisecond
	_, err = w.d.Download(context.Background(), w.st)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stalled: %v", err)
	}
	w.noPart()
}

func TestDownloadSetupMissingFromSums(t *testing.T) {
	w := newDL(t)
	w.files.sums = []byte(strings.Repeat("ab", 32) + "  other.zip\n")
	w.files.sig, _ = SignSums(w.priv, "v0.4.0", w.files.sums)
	w.st.Assets[1].Size = int64(len(w.files.sums))
	w.st.Assets[2].Size = int64(len(w.files.sig))
	if _, err := w.d.Download(context.Background(), w.st); !errors.Is(err, ErrNoSetup) || w.files.setupHits.Load() != 0 {
		t.Fatalf("err = %v hits=%d", err, w.files.setupHits.Load())
	}
}

func TestDownloadSizeLimits(t *testing.T) {
	w := newDL(t)
	// Announced larger than allowed.
	st := w.st
	st.Assets = append([]Asset(nil), st.Assets...)
	st.Assets[0].Size = MaxSetup + 1
	if _, err := w.d.Download(context.Background(), st); !errors.Is(err, ErrNoSetup) {
		t.Fatalf("too large announced: %v", err)
	}
	// Server sends a different length than announced.
	w.files.wrongLength = true
	if _, err := w.d.Download(context.Background(), w.st); !errors.Is(err, ErrSizeMismatch) {
		t.Fatalf("content-length: %v", err)
	}
	w.files.wrongLength = false
	// Server sends more bytes than announced.
	w.files.serve = append(append([]byte(nil), w.files.setup...), "extra"...)
	if _, err := w.d.Download(context.Background(), w.st); !errors.Is(err, ErrSizeMismatch) {
		t.Fatalf("more bytes: %v", err)
	}
	// Fewer bytes than announced.
	w.files.serve = w.files.setup[:100]
	if _, err := w.d.Download(context.Background(), w.st); !errors.Is(err, ErrSizeMismatch) {
		t.Fatalf("fewer bytes: %v", err)
	}
	w.noPart()
}

func TestDownloadCancel(t *testing.T) {
	w := newDL(t)
	w.files.slow = true
	ctx, cancel := context.WithCancel(context.Background())
	w.d.Progress = func(done, total int64) {
		if done > 0 {
			cancel()
		}
	}
	_, err := w.d.Download(ctx, w.st)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	w.noPart()
	if _, err := os.Stat(filepath.Join(w.dir, "USB-Backup-Setup-v0.4.0.exe")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("setup kept after cancel")
	}
}

func TestDownloadNoSetupInRelease(t *testing.T) {
	w := newDL(t)
	st := w.st
	st.Assets = st.Assets[1:]
	if _, err := w.d.Download(context.Background(), st); !errors.Is(err, ErrNoSetup) {
		t.Fatalf("err = %v", err)
	}
	if _, err := w.d.Download(context.Background(), State{}); !errors.Is(err, ErrNoSetup) {
		t.Fatalf("empty state: %v", err)
	}
}

func TestDownloadDir(t *testing.T) {
	getenv := func(k string) string {
		if k == "LOCALAPPDATA" {
			return `C:\Users\me\AppData\Local`
		}
		return ""
	}
	if _, err := DownloadDir("linux", getenv); !errors.Is(err, ErrUnsupported) {
		t.Errorf("linux: %v", err)
	}
	d, err := DownloadDir("windows", getenv)
	if err != nil || !strings.HasSuffix(d, filepath.Join("USB Backup", "updates")) || !strings.HasPrefix(d, `C:\Users\me\AppData\Local`) {
		t.Errorf("windows: %q %v", d, err)
	}
	if _, err := DownloadDir("windows", func(string) string { return "" }); err == nil {
		t.Error("no LOCALAPPDATA accepted")
	}
}

func TestIsSetupName(t *testing.T) {
	for n, want := range map[string]bool{
		"USB-Backup-Setup-v0.4.0.exe":      true,
		"USB-Backup-Setup-v0.4.0-rc1.exe":  true,
		"USB-Backup-Setup-latest.exe":      false,
		"USB-Backup-Setup.exe":             false,
		"notes.txt":                        false,
		"USB-Backup-Setup-v0.4.0.exe.part": false,
	} {
		if got := isSetupName(n); got != want {
			t.Errorf("isSetupName(%q) = %v", n, got)
		}
	}
}
