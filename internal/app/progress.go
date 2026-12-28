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

import "time"

// progressEvery is how often progress is reported while the percentage
// stays the same, so the time that is left keeps moving.
const progressEvery = time.Second

// progressGate thins out progress: a backup of many small files would
// otherwise give thousands of events a second, which the window redraws.
type progressGate struct {
	now  func() time.Time // nil: the real clock
	sent bool
	pct  int
	at   time.Time
}

// pass reports whether this percentage is worth an event.
func (g *progressGate) pass(pct int) bool {
	clock := g.now
	if clock == nil {
		clock = time.Now
	}
	now := clock()
	if g.sent && pct == g.pct && now.Sub(g.at) < progressEvery {
		return false
	}
	g.sent, g.pct, g.at = true, pct, now
	return true
}

// percent is done of total as 0..100. Both may come from an untrusted
// index, so it cannot overflow.
func percent(done, total uint64) int {
	if done >= total {
		return 100
	}
	return int(float64(done) / float64(total) * 100)
}
