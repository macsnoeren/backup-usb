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

package backupusb_test

import (
	"os"
	"strings"
	"testing"
)

// The manual goes into every installer: the setup (with a start-menu
// entry, removed again by the uninstaller), the .deb and .rpm, the .tar.gz
// with install.sh, and the release archives.
func TestManualInEveryPackage(t *testing.T) {
	for file, wants := range map[string][]string{
		"packaging/windows/usb-backup.nsi": {`File "${DIST}\manual.html"`, `Delete "$INSTDIR\manual.html"`, `"$SMPROGRAMS\${APP} manual.lnk" "$INSTDIR\manual.html"`, `Delete "$SMPROGRAMS\${APP} manual.lnk"`},
		"packaging/linux/nfpm.yaml":        {"src: dist/manual.html\n    dst: /usr/share/doc/usb-backup/manual.html"},
		"packaging/linux/install.sh":       {`install -m 0644 "$here/manual.html" /usr/local/share/doc/usb-backup/manual.html`, "/usr/local/share/doc/usb-backup/manual.html; do"},
		"Makefile":                         {"setup-windows: manual", "packages-linux: build-linux manual", "THIRD-PARTY-NOTICES.txt dist/manual.html"},
		".goreleaser.yaml":                 {"make manual VERSION={{ .Tag }}", "dst: /usr/share/doc/usb-backup/manual.html"},
	} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range wants {
			if !strings.Contains(string(data), w) {
				t.Errorf("%s does not contain %q", file, w)
			}
		}
	}
	data, _ := os.ReadFile(".goreleaser.yaml")
	if n := strings.Count(string(data), "src: dist/manual.html"); n != 3 {
		t.Errorf(".goreleaser.yaml: manual.html in %d places, want the Linux and Windows archives and the packages", n)
	}
}
