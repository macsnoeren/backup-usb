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

package app

import (
	"math"
	"testing"
	"time"
)

func TestProgressGate(t *testing.T) {
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	g := progressGate{now: func() time.Time { return now }}
	for i, tc := range []struct {
		pct  int
		wait time.Duration
		want bool
	}{
		{0, 0, true},                       // the first always
		{0, 0, false},                      // nothing new
		{0, 999 * time.Millisecond, false}, // still nothing new
		{0, time.Millisecond, true},        // a second later: the time left
		{1, 0, true},                       // another percentage
		{1, 10 * time.Millisecond, false},
		{100, 0, true},
		{100, 0, false},
	} {
		now = now.Add(tc.wait)
		if got := g.pass(tc.pct); got != tc.want {
			t.Errorf("step %d (%d%%): %v", i, tc.pct, got)
		}
	}
}

// Many small files must not give an event each: the window would redraw
// thousands of times a second.
func TestProgressGateManyFiles(t *testing.T) {
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	g := progressGate{now: func() time.Time { return now }}
	n := 0
	for i := 1; i <= 100_000; i++ {
		if g.pass(i * 100 / 100_000) {
			n++
		}
	}
	if n != 101 {
		t.Errorf("%d events for 100000 files", n)
	}
}

func TestPercent(t *testing.T) {
	for _, tc := range []struct {
		done, total uint64
		want        int
	}{{0, 0, 100}, {0, 10, 0}, {1, 3, 33}, {10, 10, 100}, {11, 10, 100}, {math.MaxUint64 / 2, math.MaxUint64, 50}, {math.MaxUint64 - 1, math.MaxUint64, 100}} {
		if got := percent(tc.done, tc.total); got != tc.want {
			t.Errorf("%d of %d: %d", tc.done, tc.total, got)
		}
	}
}
