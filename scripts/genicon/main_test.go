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

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	_ "github.com/macsnoeren/backup-usb/internal/testutil" // -update flag
)

// The committed files must match the drawing ("make icon"). The PNG inside
// depends on the Go version, so only the bitmaps are compared.
func TestIconFilesUpToDate(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("rounding differs per processor")
	}
	all, err := files()
	if err != nil {
		t.Fatal(err)
	}
	imgs, err := images()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 6 {
		t.Fatalf("%d files", len(all))
	}
	for name := range all {
		got, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
		if err != nil {
			t.Error(err)
			continue
		}
		if filepath.Ext(name) == ".png" {
			img, err := png.Decode(bytes.NewReader(got))
			if err != nil || img.Bounds().Dx() != 256 {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		for _, im := range imgs {
			if im.size < 256 && !bytes.Contains(got, im.data) {
				t.Errorf("%s: the %d pixel image differs; run make icon", name, im.size)
			}
		}
	}
}

// rsrcData reads one resource back out of a .syso: the .rsrc section is
// found through the COFF headers, and the directory is walked by type,
// number and language. Offsets in an object are relative to the section.
func rsrcData(t *testing.T, obj []byte, typ, id uint32) []byte {
	t.Helper()
	u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(obj[off:]) }
	if binary.LittleEndian.Uint16(obj[2:]) != 1 || string(obj[20:25]) != ".rsrc" {
		t.Fatal("not one .rsrc section")
	}
	size, raw := u32(20+16), u32(20+20)
	rsrc := obj[raw : raw+size]
	r32 := func(off uint32) uint32 { return binary.LittleEndian.Uint32(rsrc[off:]) }
	// find looks up an entry in the directory at dir and returns its
	// offset field.
	find := func(dir, want uint32, any bool) uint32 {
		n := uint32(binary.LittleEndian.Uint16(rsrc[dir+12:])) + uint32(binary.LittleEndian.Uint16(rsrc[dir+14:]))
		for i := uint32(0); i < n; i++ {
			e := dir + 16 + i*8
			if any || r32(e) == want {
				return r32(e + 4)
			}
		}
		t.Fatalf("resource %d/%d not found", typ, id)
		return 0
	}
	typeDir := find(0, typ, false) &^ 0x80000000
	langDir := find(typeDir, id, false) &^ 0x80000000
	entry := find(langDir, 0, true)
	if entry&0x80000000 != 0 {
		t.Fatal("language directory points to a directory")
	}
	off, n := r32(entry), r32(entry+4)
	return rsrc[off : off+n]
}

// The manifest in every .syso parses as XML and carries the settings the
// window relies on; there is no DPI element (see the manifest's comment).
func TestManifestInSyso(t *testing.T) {
	imgs, err := images()
	if err != nil {
		t.Fatal(err)
	}
	type assemblyIdentity struct {
		Name    string `xml:"name,attr"`
		Version string `xml:"version,attr"`
	}
	var m struct {
		Dependency []assemblyIdentity `xml:"dependency>dependentAssembly>assemblyIdentity"`
		OS         []struct {
			ID string `xml:"Id,attr"`
		} `xml:"compatibility>application>supportedOS"`
		LongPaths string `xml:"application>windowsSettings>longPathAware"`
		DPI       string `xml:"application>windowsSettings>dpiAwareness"`
	}
	for _, arch := range []struct{ machine, reloc uint16 }{{machineAMD64, relocAMD64}, {machineARM64, relocARM64}} {
		obj := syso(resources(imgs), arch.machine, arch.reloc)
		data := rsrcData(t, obj, rtManifest, manifestID)
		if string(data) != manifest {
			t.Fatalf("machine %#x: manifest differs", arch.machine)
		}
		m.Dependency, m.OS = nil, nil
		if err := xml.Unmarshal(data, &m); err != nil {
			t.Fatalf("xml: %v", err)
		}
		if len(m.Dependency) != 1 || m.Dependency[0].Name != "Microsoft.Windows.Common-Controls" || !strings.HasPrefix(m.Dependency[0].Version, "6.") {
			t.Errorf("common controls: %+v", m.Dependency)
		}
		if len(m.OS) != 1 || m.OS[0].ID != "{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}" {
			t.Errorf("supportedOS: %+v", m.OS)
		}
		if m.LongPaths != "true" {
			t.Errorf("longPathAware = %q", m.LongPaths)
		}
		if m.DPI != "" {
			t.Errorf("dpiAwareness present: %q", m.DPI)
		}
		// The icon group is still there, with every image.
		group := rsrcData(t, obj, rtGroupIcon, groupID)
		if n := binary.LittleEndian.Uint16(group[4:]); int(n) != len(imgs) {
			t.Errorf("icon group has %d images, want %d", n, len(imgs))
		}
		if got := rsrcData(t, obj, rtIcon, 1); !bytes.Equal(got, imgs[0].data) {
			t.Error("first icon image differs")
		}
	}
	// The committed files carry the manifest too.
	for _, cmd := range []string{"usb-backup", "usb-backup-cli"} {
		for _, arch := range []string{"amd64", "arm64"} {
			obj, err := os.ReadFile(filepath.Join("..", "..", "cmd", cmd, "icon_windows_"+arch+".syso"))
			if err != nil {
				t.Fatal(err)
			}
			if string(rsrcData(t, obj, rtManifest, manifestID)) != manifest {
				t.Errorf("%s %s: manifest out of date; run make icon", cmd, arch)
			}
		}
	}
}
