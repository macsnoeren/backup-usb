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
	"fmt"
	"strings"

	"github.com/macsnoeren/backup-usb/internal/app"
)

func init() {
	register(&command{name: "status", summary: "Show the connected backup disks: health, free space, folders, last backup.", run: cmdStatus})
}

func cmdStatus(c *ctx, args []string) error {
	fs := c.newFlags("status")
	asJSON := fs.Bool("json", false, "print as JSON")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if err := noPositional(pos); err != nil {
		return err
	}
	cfg, err := c.loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := c.context()
	defer cancel()
	rep, err := app.Status(ctx, c.deps(cfg), cfg)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSON(c.env.Stdout, rep)
	}
	w := c.env.Stdout
	if rep.Done {
		fmt.Fprintln(w, c.p.T("status.periodDone", rep.Period, strings.Join(rep.Due, " / "), strings.Join(rep.Next, " / ")))
	} else {
		fmt.Fprintln(w, c.p.T("status.period", rep.Period, strings.Join(rep.Due, " / ")))
	}
	if len(rep.Disks) == 0 {
		fmt.Fprintln(w, c.p.T("status.noDisks"))
	}
	for _, d := range rep.Disks {
		last := c.p.T("status.never")
		if d.LastBackup != nil {
			last = d.LastBackup.Local().Format("2006-01-02 15:04")
		}
		mark := ""
		if d.Due {
			mark = c.p.T("status.dueMark")
		}
		fmt.Fprintln(w, c.p.T("status.disk", d.Name, d.Mount, d.Health, app.HumanBytes(d.FreeBytes), app.HumanBytes(d.TotalBytes), d.Folders, last, mark))
		if d.NeedsUpdate {
			fmt.Fprintln(w, c.p.T("status.needsUpdate"))
		}
	}
	if cp := rep.Copy; cp != nil {
		switch {
		case !cp.Available:
			fmt.Fprintln(w, c.p.T("status.copyMissing", cp.Path, cp.Problem))
		default:
			last := c.p.T("status.never")
			if cp.LastCopy != nil {
				last = cp.LastCopy.Local().Format("2006-01-02 15:04")
			}
			fmt.Fprintln(w, c.p.T("status.copy", cp.Path, cp.Folders, last, app.HumanBytes(cp.FreeBytes)))
			if cp.NeedsUpdate {
				fmt.Fprintln(w, c.p.T("status.copyNeedsUpdate"))
			}
		}
	}
	switch {
	case !rep.Encrypted:
		fmt.Fprintln(w, c.p.T("status.notEncrypted"))
	case rep.BreakglassTested == nil:
		fmt.Fprintln(w, c.p.T("status.bgNever"))
	default:
		fmt.Fprintln(w, c.p.T("status.bgTested", rep.BreakglassTested.Local().Format("2006-01-02")))
	}
	return nil
}
