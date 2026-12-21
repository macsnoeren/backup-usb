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

package gui

import (
	"strings"
	"time"

	"github.com/macsnoeren/backup-usb/internal/msg"
	"github.com/macsnoeren/backup-usb/internal/update"
)

// Timing of the automatic update check in the window.
const (
	// UpdateFirstCheck is how long after the start the window asks the CLI
	// (which only asks the network once a day, see update check --auto).
	UpdateFirstCheck = 10 * time.Second
	// UpdateInterval is how often the window asks after that, as long as
	// it runs (also behind the icon next to the clock).
	UpdateInterval = 6 * time.Hour
)

// BannerButton is one button in the update banner.
type BannerButton string

// The buttons of the banner, in order.
const (
	BannerInstall  BannerButton = "install"
	BannerLater    BannerButton = "later"
	BannerSkip     BannerButton = "skip"
	BannerWhatsNew BannerButton = "whatsNew"
)

// Banner is the strip the window shows when a newer version is known.
type Banner struct {
	Text    string
	Buttons []BannerButton
}

// OfferUpdate decides whether the banner is shown for a check result:
// only when a newer release is available, not for a version the user
// skipped, not while a backup or another job runs, not in the settings
// process (as administrator) and not in screenshot mode.
func OfferUpdate(res update.Result, view View, busy, settingsOnly, screenshots bool) bool {
	if !res.Available || res.Skipped || settingsOnly || screenshots {
		return false
	}
	return !busy && !view.State.Running()
}

// BannerFor builds the banner text and buttons for a result. Install is
// offered only when the release has a setup for this platform.
func BannerFor(p msg.Printer, res update.Result, canInstall bool) Banner {
	b := Banner{Text: p.T("gui.update.available", res.Latest)}
	if canInstall {
		b.Buttons = append(b.Buttons, BannerInstall)
	} else {
		b.Text = p.T("gui.update.manual", res.Latest)
	}
	b.Buttons = append(b.Buttons, BannerLater, BannerSkip)
	if ReleasePageOK(res.URL) {
		b.Buttons = append(b.Buttons, BannerWhatsNew)
	}
	return b
}

// ReleasePageOK says whether "What's new" may open the URL: only a page on
// GitHub over https.
func ReleasePageOK(url string) bool {
	return strings.HasPrefix(url, "https://github.com/") && update.CheckURL(url) == nil
}

// DownloadText is the banner text while the setup is fetched.
func DownloadText(p msg.Printer, pct int) string {
	if pct < 0 {
		return p.T("gui.update.downloading")
	}
	return p.T("gui.update.downloadingPct", pct)
}

// LastCheckText describes when the release page was last asked, for the
// settings.
func LastCheckText(p msg.Printer, res update.Result) string {
	switch {
	case res.Source == update.SourceDev:
		return p.T("update.devBuild", res.Current)
	case res.Checked.IsZero():
		return p.T("gui.update.neverChecked")
	case res.Available:
		return p.T("gui.update.lastCheckNew", res.Checked.Local().Format("2006-01-02 15:04"), res.Latest)
	}
	return p.T("gui.update.lastCheckOK", res.Checked.Local().Format("2006-01-02 15:04"), res.Current)
}
