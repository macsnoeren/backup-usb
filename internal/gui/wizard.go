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

import "github.com/macsnoeren/backup-usb/internal/gui/theme"

// WizardStep is a step of the first-time setup.
type WizardStep int

// The steps, in order.
const (
	StepPassword   WizardStep = iota // choose the vault password
	StepBreakglass                   // save and confirm the break-glass key
	StepSource                       // add a folder to back up
	StepDisk                         // register a disk
	StepDone                         // what happens next
)

// WizardSteps is how many steps there are.
const WizardSteps = int(StepDone) + 1

// StepKeys are the message keys of the step names.
var StepKeys = map[WizardStep]string{
	StepPassword: "gui.wizard.password", StepBreakglass: "gui.wizard.breakglass", StepSource: "gui.wizard.source",
	StepDisk: "gui.wizard.disk", StepDone: "gui.wizard.done",
}

// Wizard is the state of the first-time setup: no step can be skipped,
// and Back never passes the break-glass confirmation, because by then the
// keys exist.
type Wizard struct {
	step WizardStep
	done map[WizardStep]bool
}

// NewWizard starts at the password.
func NewWizard() *Wizard { return &Wizard{done: map[WizardStep]bool{}} }

// Step is the current step.
func (w *Wizard) Step() WizardStep { return w.step }

// Progress is the step number and the number of steps, for "Step 2 of 5".
func (w *Wizard) Progress() (int, int) { return int(w.step) + 1, WizardSteps }

// Complete marks the current step done; Next then goes on.
func (w *Wizard) Complete() { w.done[w.step] = true }

// Done reports whether the current step is complete.
func (w *Wizard) Done() bool { return w.done[w.step] }

// Next goes to the next step when the current one is complete.
func (w *Wizard) Next() bool {
	if !w.done[w.step] || w.step >= StepDone {
		return false
	}
	w.step++
	return true
}

// CanBack reports whether Back is possible: not from the first step, and
// not back into or past the break-glass step once it is complete.
func (w *Wizard) CanBack() bool {
	if w.step == StepPassword {
		return false
	}
	return w.step-1 > StepBreakglass || !w.done[StepBreakglass]
}

// Back goes one step back when CanBack.
func (w *Wizard) Back() bool {
	if !w.CanBack() {
		return false
	}
	w.step--
	return true
}

// force jumps to a step as if the ones before were complete; only for
// the screenshots.
func (w *Wizard) force(step WizardStep) {
	for s := StepPassword; s < step; s++ {
		w.done[s] = true
	}
	w.step = step
}

// Design size of the wizard at 96 DPI.
const (
	wizardWidth  = 640
	wizardHeight = 440
)

// WizardRects places the title, the progress bar, the page and the
// buttons.
type WizardRects struct {
	Title, Progress, Page Rect
	Back, Next, Cancel    Rect
}

// WizardLayout lays the wizard out in a client area of w by h at dpi.
func WizardLayout(w, h, dpi int) WizardRects {
	px := func(v int) int { return theme.Px(v, dpi) }
	m, btnW, btnH := px(statusMargin), px(100), px(24)
	var r WizardRects
	r.Title = Rect{m, m, w - 2*m, px(28)}
	r.Progress = Rect{m, r.Title.Bottom() + px(6), w - 2*m, px(6)}
	y := h - m - btnH
	r.Cancel = Rect{w - m - btnW, y, btnW, btnH}
	r.Next = Rect{r.Cancel.X - px(8) - btnW, y, btnW, btnH}
	r.Back = Rect{r.Next.X - px(8) - btnW, y, btnW, btnH}
	r.Page = Rect{m, r.Progress.Bottom() + px(12), w - 2*m, y - px(12) - r.Progress.Bottom() - px(12)}
	return r
}
