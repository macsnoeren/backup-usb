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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCheckCopyPath(t *testing.T) {
	winSrc := []Source{{Tag: "Data", Path: `C:\Data`}, {Tag: "Office", Path: `D:\Shared\Office`}}
	linSrc := []Source{{Tag: "Data", Path: "/home/anna/data"}}
	tests := []struct {
		name    string
		goos    string
		path    string
		sources []Source
		others  []string
		want    string // "" means accepted
	}{
		{"windows ok", "windows", `E:\Copies`, winSrc, nil, ""},
		{"windows ok slashes", "windows", `E:/Copies/USB`, winSrc, nil, ""},
		{"windows long path", "windows", `\\?\E:\Copies`, winSrc, nil, ""},
		{"windows onedrive", "windows", `C:\Users\anna\OneDrive\Backup`, winSrc, nil, ""},
		{"windows sibling of source", "windows", `C:\DataCopy`, winSrc, nil, ""},
		{"windows relative", "windows", `Copies`, winSrc, nil, "not an absolute path"},
		{"windows drive relative", "windows", `E:Copies`, winSrc, nil, "not an absolute path"},
		{"windows rooted without drive", "windows", `\Copies`, winSrc, nil, "not an absolute path"},
		{"windows unc", "windows", `\\server\share\copies`, winSrc, nil, "network"},
		{"windows unc slashes", "windows", `//server/share`, winSrc, nil, "network"},
		{"windows long unc", "windows", `\\?\UNC\server\share`, winSrc, nil, "network"},
		{"windows long unc lower", "windows", `\\?\unc\server\share`, winSrc, nil, "network"},
		{"windows device", "windows", `\\.\PhysicalDrive0`, winSrc, nil, "network"},
		{"windows volume guid", "windows", `\\?\Volume{1234}\x`, winSrc, nil, "network"},
		{"windows stream", "windows", `E:\Copies:hidden`, winSrc, nil, "invalid"},
		{"windows equals source", "windows", `C:\Data`, winSrc, nil, "source folder Data"},
		{"windows equals source case", "windows", `c:\DATA\`, winSrc, nil, "source folder Data"},
		{"windows inside source", "windows", `C:\data\copies`, winSrc, nil, "source folder Data"},
		{"windows inside source dotdot", "windows", `C:\Other\..\Data\x`, winSrc, nil, "source folder Data"},
		{"windows contains source", "windows", `D:\Shared`, winSrc, nil, "source folder Office"},
		{"windows drive root contains source", "windows", `D:\`, winSrc, nil, "source folder Office"},
		{"windows config dir", "windows", `C:\ProgramData\USB Backup`, winSrc, []string{`C:\ProgramData\USB Backup`}, "configuration or log folder"},
		{"windows in log dir", "windows", `C:\ProgramData\USB Backup\logs\x`, winSrc, []string{`C:\ProgramData\USB Backup\logs`}, "configuration or log folder"},
		{"windows around config", "windows", `C:\ProgramData`, winSrc, []string{`C:\ProgramData\USB Backup`}, "configuration or log folder"},
		{"linux ok", "linux", "/mnt/second/copies", linSrc, nil, ""},
		{"linux relative", "linux", "copies", linSrc, nil, "not an absolute path"},
		{"linux windows path", "linux", `E:\Copies`, linSrc, nil, "not an absolute path"},
		{"linux equals source", "linux", "/home/anna/data/", linSrc, nil, "source folder Data"},
		{"linux inside source", "linux", "/home/anna/data/copy", linSrc, nil, "source folder Data"},
		{"linux contains source", "linux", "/home/anna", linSrc, nil, "source folder Data"},
		{"linux root", "linux", "/", linSrc, nil, "source folder Data"},
		{"linux case matters", "linux", "/home/anna/Data", linSrc, nil, ""},
		{"linux similar prefix", "linux", "/home/anna/data2", linSrc, nil, ""},
		{"linux config", "linux", "/etc/usb-backup/copies", linSrc, []string{"/etc/usb-backup"}, "configuration or log folder"},
		{"linux control character", "linux", "/mnt/co\npies", linSrc, nil, "invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckCopyPath(tt.path, tt.goos, tt.sources, tt.others...)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestCopyPathEmptyIsOff(t *testing.T) {
	if err := CheckCopyPath("", "windows", nil); err != nil {
		t.Fatal(err)
	}
	if Defaults().CopyPath != "" || Defaults().CopyKeep != 50 || Defaults().CopyKeepMinDays != 0 {
		t.Fatalf("defaults: %q %d %d", Defaults().CopyPath, Defaults().CopyKeep, Defaults().CopyKeepMinDays)
	}
}

func TestValidateCopySettings(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name   string
		change func(c *Config)
		want   string
	}{
		{"negative keep", func(c *Config) { c.CopyKeep = -1 }, "copyKeep: must be 0 or more"},
		{"negative min days", func(c *Config) { c.CopyKeepMinDays = -1 }, "copyKeepMinDays: must be 0 or more"},
		{"relative", func(c *Config) { c.CopyPath = "copies" }, "copyPath:"},
		{"source", func(c *Config) { c.CopyPath = filepath.Join(c.Sources[0].Path, "copy") }, "copyPath:"},
		{"config dir", func(c *Config) { c.CopyPath = dir }, "copyPath:"},
		{"log dir", func(c *Config) { c.LogPath = filepath.Join(t.TempDir(), "logs"); c.CopyPath = c.LogPath }, "copyPath:"},
	}
	for _, tt := range tests {
		c := validConfig(t)
		tt.change(c)
		err := c.Validate(ValidateOptions{ConfigDir: dir})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
	}
	c := validConfig(t)
	c.CopyPath = filepath.Join(t.TempDir(), "copies")
	if err := c.Validate(ValidateOptions{ConfigDir: dir}); err != nil {
		t.Fatalf("good copy path refused: %v", err)
	}
}

// A symlink must not hide that the copy folder is in a source folder.
func TestCopyPathSymlinkIntoSource(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra rights on Windows")
	}
	c := validConfig(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(c.Sources[0].Path, link); err != nil {
		t.Fatal(err)
	}
	c.CopyPath = filepath.Join(link, "copies")
	if err := c.Validate(ValidateOptions{}); err == nil || !strings.Contains(err.Error(), "source folder") {
		t.Fatalf("err = %v", err)
	}
}
