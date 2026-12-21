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

package config

import (
	"slices"
	"strings"
	"testing"
)

// webhookUrl was withdrawn. Files from older versions still load, but the
// key is not listed, cannot be set and is not written any more.
func TestLegacyWebhookURL(t *testing.T) {
	c, err := Parse([]byte(`{"webhookUrl": "https://example.com/hook", "keepPerDisk": 3}`))
	if err != nil {
		t.Fatalf("old file refused: %v", err)
	}
	if c.KeepPerDisk != 3 {
		t.Fatalf("keepPerDisk = %d", c.KeepPerDisk)
	}
	if slices.Contains(Keys(), "webhookUrl") {
		t.Error("Keys() still lists webhookUrl")
	}
	if _, _, err := c.Set("webhookUrl", "https://x"); err == nil || !strings.Contains(err.Error(), "unknown setting") {
		t.Errorf("Set webhookUrl: %v", err)
	}
	if _, err := c.Get("webhookUrl"); err == nil {
		t.Error("Get webhookUrl succeeded")
	}
	data, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "webhookUrl") {
		t.Errorf("saved file still has webhookUrl:\n%s", data)
	}
	if err := c.Validate(ValidateOptions{SkipPathCheck: true}); err != nil {
		t.Errorf("validate with a legacy value: %v", err)
	}
}
