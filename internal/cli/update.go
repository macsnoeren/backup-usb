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

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/logx"
	"github.com/macsnoeren/backup-usb/internal/update"
)

func init() {
	register(&command{name: "update", summary: "Check the release page for a newer version (check), download and verify the Windows setup (download), skip a version (skip), or check the signature on a downloaded SHA256SUMS (verify).", run: cmdUpdate})
}

var updateCommands = map[string]func(c *ctx, args []string) error{
	"check":    cmdUpdateCheck,
	"download": cmdUpdateDownload,
	"skip":     cmdUpdateSkip,
	"verify":   cmdUpdateVerify,
}

func cmdUpdate(c *ctx, args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		names := make([]string, 0, len(updateCommands))
		for n := range updateCommands {
			names = append(names, n)
		}
		sort.Strings(names)
		fs := c.newFlags("update")
		fs.Usage()
		fmt.Fprintln(c.helpOutput(), "\nSubcommands:", strings.Join(names, ", "))
		if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
			return nil
		}
		return usageErr("update needs a subcommand: %s", strings.Join(names, ", "))
	}
	sub, ok := updateCommands[args[0]]
	if !ok {
		return usageErr("unknown update subcommand %q", args[0])
	}
	return sub(c, args[1:])
}

// updateEnv is what the update subcommands share: settings, log, the
// folder of the state file and the client.
type updateEnv struct {
	cfg      *config.Config
	log      *logx.Logger
	stateDir string
	client   *update.Client
}

func (c *ctx) updateEnv() (*updateEnv, error) {
	cfg, err := c.loadConfig()
	if err != nil {
		return nil, err
	}
	u := &updateEnv{cfg: cfg, log: c.logger(cfg)}
	u.stateDir = c.opts.logDir
	if u.stateDir == "" {
		u.stateDir = cfg.LogDir(c.configDir())
	}
	repo, err := update.ParseRepo(cfg.UpdateRepo)
	if err != nil {
		return nil, app.Errorf(app.KindUsage, err, "err.config", err.Error())
	}
	u.client = &update.Client{
		APIURL:    repo.APIURL(),
		UserAgent: "usb-backup/" + Version,
		Now:       c.env.Now,
	}
	if c.env.UpdateAPI != "" {
		// Only a fakes build sets this: a local test server over http.
		u.client.APIURL = c.env.UpdateAPI
		update.AllowInsecureLoopback()
	}
	return u, nil
}

// loadState reads the state file; a damaged file is logged and ignored.
func (u *updateEnv) loadState() update.State {
	st, err := update.LoadState(u.stateDir)
	if err != nil {
		u.log.Warn("update state ignored", "err", err)
		return update.State{}
	}
	return st
}

func (u *updateEnv) saveState(st update.State) error {
	if err := update.SaveState(u.stateDir, st); err != nil {
		return app.Errorf(app.KindIO, err, "err.write")
	}
	return nil
}

func cmdUpdateCheck(c *ctx, args []string) error {
	fs := c.newFlags("update check")
	auto := fs.Bool("auto", false, "only when updateCheck is on and the last check is older than a day; otherwise answer from memory without network")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if err := noPositional(pos); err != nil {
		return err
	}
	u, err := c.updateEnv()
	if err != nil {
		return err
	}
	st := u.loadState()
	var res update.Result
	switch {
	case *auto && !u.cfg.UpdateCheck:
		res = update.Evaluate(Version, update.State{SkipVersion: st.SkipVersion}, update.SourceDisabled)
	case *auto && !update.Due(st, c.env.Now()):
		res = update.Evaluate(Version, st, update.SourceCache)
	case !update.IsRelease(Version) && *auto:
		// A development build never asks the network by itself.
		res = update.Evaluate(Version, st, update.SourceDev)
	default:
		ctx, cancel := c.context()
		defer cancel()
		res, err = u.client.Check(ctx, Version, &st)
		if err != nil {
			u.log.Warn("update check failed", "err", err)
			if !*auto {
				return updateErr(err)
			}
			// Quiet: answer from memory, never an error window.
			res = update.Evaluate(Version, st, update.SourceCache)
		} else {
			u.log.Info("update check", "current", res.Current, "latest", st.Latest, "available", res.Available)
			if err := u.saveState(st); err != nil {
				return err
			}
		}
	}
	if *asJSON {
		return writeJSON(c.env.Stdout, res)
	}
	return u.printResult(c, res)
}

// updateErr maps a failed check or download to an exit code: a refused
// answer, a bad signature or hash is a verification failure (12); a bad
// status, an oversized answer and anything else from the network is an
// I/O error (11).
func updateErr(err error) error {
	switch {
	case errors.Is(err, update.ErrReleaseSignature):
		return app.Errorf(app.KindVerify, err, "update.badSignature")
	case errors.Is(err, update.ErrWrongVersion):
		return app.Errorf(app.KindVerify, err, "update.wrongVersion")
	case errors.Is(err, update.ErrBadSums):
		return app.Errorf(app.KindVerify, err, "update.badSums")
	case errors.Is(err, update.ErrNoReleaseKey):
		return app.Errorf(app.KindVerify, err, "update.noKey")
	case errors.Is(err, update.ErrHashMismatch), errors.Is(err, update.ErrSizeMismatch):
		return app.Errorf(app.KindVerify, err, "update.badDownload")
	case errors.Is(err, update.ErrNoSetup):
		return app.Errorf(app.KindIO, err, "update.noSetup")
	case errors.Is(err, update.ErrBadRelease), errors.Is(err, update.ErrBadHost):
		return app.Errorf(app.KindVerify, err, "update.badAnswer")
	case errors.Is(err, update.ErrTooLarge), errors.Is(err, update.ErrHTTP):
		return app.Errorf(app.KindIO, err, "update.badAnswer")
	case errors.Is(err, update.ErrRateLimited):
		return app.Errorf(app.KindIO, err, "update.rateLimited")
	case errors.Is(err, update.ErrNoRelease):
		return app.Errorf(app.KindIO, err, "update.noRelease")
	}
	return app.Errorf(app.KindIO, err, "update.offline")
}

func (u *updateEnv) printResult(c *ctx, res update.Result) error {
	out := c.env.Stdout
	switch {
	case res.Source == update.SourceDev:
		fmt.Fprintln(out, c.p.T("update.devBuild", res.Current))
	case res.Source == update.SourceDisabled:
		fmt.Fprintln(out, c.p.T("update.disabled"))
	case res.Available && res.Skipped:
		fmt.Fprintln(out, c.p.T("update.skipped", res.Latest, res.URL))
	case res.Available:
		fmt.Fprintln(out, c.p.T("update.available", res.Latest, res.URL))
		printInstallHint(out, c, res)
	case res.Checked.IsZero():
		fmt.Fprintln(out, c.p.T("update.unknown", res.Current))
	default:
		fmt.Fprintln(out, c.p.T("update.upToDate", res.Current))
	}
	return nil
}

func printInstallHint(out io.Writer, c *ctx, res update.Result) {
	switch {
	case c.env.goos() == "windows" && c.env.goarch() == "amd64" && res.Setup:
		fmt.Fprintln(out, c.p.T("update.hintWindows"))
	case c.env.goos() == "windows":
		fmt.Fprintln(out, c.p.T("update.hintManual"))
	default:
		fmt.Fprintln(out, c.p.T("update.hintPackage"))
	}
}

// cmdUpdateDownload fetches the setup of the newest release (Windows on
// amd64), after checking the signed checksums, and reports where it is.
func cmdUpdateDownload(c *ctx, args []string) error {
	fs := c.newFlags("update download")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if err := noPositional(pos); err != nil {
		return err
	}
	u, err := c.updateEnv()
	if err != nil {
		return err
	}
	st := u.loadState()
	ctx, cancel := c.context()
	defer cancel()
	res, err := u.client.Check(ctx, Version, &st)
	if err != nil {
		if st.Latest == "" {
			return updateErr(err)
		}
		// Offline: the remembered release still names the files.
		u.log.Warn("update download: check failed, using the remembered release", "err", err)
		res = update.Evaluate(Version, st, update.SourceCache)
	} else if err := u.saveState(st); err != nil {
		return err
	}
	if !res.Available {
		if *asJSON {
			return writeJSON(c.env.Stdout, map[string]any{"available": false, "current": res.Current})
		}
		return u.printResult(c, res)
	}
	manual := c.env.goos() != "windows" || c.env.goarch() != "amd64" || !res.Setup
	if manual {
		if *asJSON {
			return writeJSON(c.env.Stdout, map[string]any{"available": true, "manual": true, "version": res.Latest, "url": res.URL})
		}
		fmt.Fprintln(c.env.Stdout, c.p.T("update.manualDownload", res.Latest, res.URL))
		return nil
	}
	dir := c.env.UpdateDir
	if dir == "" {
		if dir, err = update.DownloadDir(c.env.goos(), c.env.Getenv); err != nil {
			return app.Errorf(app.KindIO, err, "err.write")
		}
	}
	d := &update.Downloader{Client: u.client, Dir: dir, Keys: update.ReleaseKeys()}
	if emit := c.emitter(); emit != nil {
		emit(app.Event{Event: "state", State: "downloading"})
		d.Progress = func(done, total int64) {
			emit(app.Event{Event: "progress", Pct: int(done * 100 / total), Done: uint64(done), Total: uint64(total)}) //nolint:gosec // done and total are non-negative byte counts bounded by MaxSetup
		}
	}
	got, err := d.Download(ctx, st)
	if err != nil {
		u.log.Warn("update download failed", "err", err)
		if errors.Is(err, context.Canceled) {
			return app.Errorf(app.KindIO, err, "err.cancelled")
		}
		return updateErr(err)
	}
	u.log.Info("update downloaded", "version", got.Version, "sha256", got.SHA256, "size", got.Size)
	if *asJSON {
		return writeJSON(c.env.Stdout, got)
	}
	fmt.Fprintln(c.env.Stdout, c.p.T("update.downloaded", got.Version, got.Path))
	return nil
}

// cmdUpdateVerify checks a downloaded SHA256SUMS against its .ed25519
// signature with the release keys of this build, and prints the release
// the signature is for; with a version that must be the release. It needs
// no settings.
func cmdUpdateVerify(c *ctx, args []string) error {
	fs := c.newFlags("update verify")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 && len(pos) != 3 {
		return usageErr("usage: update verify <SHA256SUMS> <SHA256SUMS.ed25519> [version]")
	}
	version := ""
	if len(pos) == 3 {
		version = pos[2]
	}
	sums, err := config.ReadLimited(pos[0], update.MaxSums)
	if err != nil {
		return app.Errorf(app.KindIO, err, "err.read")
	}
	sig, err := config.ReadLimited(pos[1], 1024)
	if err != nil {
		return app.Errorf(app.KindIO, err, "err.read")
	}
	signed, err := update.VerifySums(sums, sig, update.ReleaseKeys(), version)
	if err != nil {
		return updateErr(err)
	}
	entries, err := update.ParseSums(sums)
	if err != nil {
		return app.Errorf(app.KindVerify, err, "update.badSums")
	}
	if *asJSON {
		return writeJSON(c.env.Stdout, map[string]any{"signature": "ok", "version": signed, "files": len(entries)})
	}
	fmt.Fprintln(c.env.Stdout, c.p.T("update.signatureOK", signed, len(entries)))
	return nil
}

func cmdUpdateSkip(c *ctx, args []string) error {
	fs := c.newFlags("update skip")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("usage: update skip <version>")
	}
	v, err := update.Parse(pos[0])
	if err != nil {
		return usageErr("%q is not a version", pos[0])
	}
	u, err := c.updateEnv()
	if err != nil {
		return err
	}
	st := u.loadState()
	st.SkipVersion = v.String()
	if err := u.saveState(st); err != nil {
		return err
	}
	u.log.Info("update skipped", "version", st.SkipVersion)
	if *asJSON {
		return writeJSON(c.env.Stdout, map[string]string{"skipVersion": st.SkipVersion})
	}
	fmt.Fprintln(c.env.Stdout, c.p.T("update.skipSaved", st.SkipVersion))
	return nil
}
