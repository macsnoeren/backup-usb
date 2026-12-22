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
	"testing"

	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/msg"
)

func TestWizard(t *testing.T) {
	w := NewWizard()
	if w.Step() != StepPassword || w.CanBack() || w.Back() || w.Next() {
		t.Fatal("a fresh wizard moves")
	}
	if i, n := w.Progress(); i != 1 || n != 5 {
		t.Errorf("progress %d of %d", i, n)
	}
	// No step can be skipped: Next needs Complete.
	for step := StepPassword; step < StepDone; step++ {
		if w.Step() != step {
			t.Fatalf("at %d, want %d", w.Step(), step)
		}
		if w.Next() {
			t.Errorf("step %d: Next without Complete", step)
		}
		w.Complete()
		if !w.Done() || !w.Next() {
			t.Errorf("step %d: Next after Complete", step)
		}
	}
	if w.Step() != StepDone || w.Next() {
		t.Errorf("end: %d", w.Step())
	}
	w.Complete()
	if w.Next() {
		t.Error("past the end")
	}
	// Back never passes the break-glass step once it is complete.
	if !w.Back() || w.Step() != StepDisk || !w.Back() || w.Step() != StepSource {
		t.Errorf("back to source: %d", w.Step())
	}
	if w.CanBack() || w.Back() || w.Step() != StepSource {
		t.Errorf("back into break-glass allowed: %d", w.Step())
	}
	// Before the keys exist, Back from break-glass to the password works.
	fresh := NewWizard()
	fresh.Complete()
	fresh.Next()
	if fresh.Step() != StepBreakglass || !fresh.CanBack() || !fresh.Back() || fresh.Step() != StepPassword {
		t.Errorf("back to the password: %d", fresh.Step())
	}
	// force, for the screenshots, lands on a step with the earlier ones done.
	forced := NewWizard()
	forced.force(StepDisk)
	if forced.Step() != StepDisk || forced.Done() || !forced.CanBack() || !forced.Back() || forced.Step() != StepSource || forced.Back() {
		t.Errorf("forced: %d", forced.Step())
	}
	p := msg.Printer{Lang: msg.EN}
	for s := StepPassword; s <= StepDone; s++ {
		if k, ok := StepKeys[s]; !ok || p.T(k) == k {
			t.Errorf("step %d: no name", s)
		}
	}
}

func TestWizardLayout(t *testing.T) {
	for _, dpi := range []int{96, 144, 192} {
		w, h := theme.Px(wizardWidth, dpi), theme.Px(wizardHeight, dpi)
		r := WizardLayout(w, h, dpi)
		rects := []Rect{r.Title, r.Progress, r.Page, r.Back, r.Next, r.Cancel}
		for i, rc := range rects {
			if rc.X < 0 || rc.Y < 0 || rc.Right() > w || rc.Bottom() > h || rc.W <= 0 || rc.H <= 0 {
				t.Errorf("dpi %d: rect %d %+v outside %dx%d", dpi, i, rc, w, h)
			}
			for j := 0; j < i; j++ {
				if rc.Overlaps(rects[j]) {
					t.Errorf("dpi %d: %d and %d overlap", dpi, i, j)
				}
			}
		}
		if r.Page.H < theme.Px(250, dpi) || r.Back.X >= r.Next.X || r.Next.X >= r.Cancel.X {
			t.Errorf("dpi %d: page %+v buttons %+v %+v %+v", dpi, r.Page, r.Back, r.Next, r.Cancel)
		}
	}
}
