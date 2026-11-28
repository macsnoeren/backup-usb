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
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var fakePNG = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)

func readFake(name string) ([]byte, error) {
	if name == "img/there.png" {
		return fakePNG, nil
	}
	return nil, os.ErrNotExist
}

func TestRenderElements(t *testing.T) {
	md := "# Title\n\nSome *soft* and **strong** text with `<b>code</b>` and a [link](https://example.org/a?b=1&c=2).\n\n" +
		"## A section\n\n- one\n- two\n  continued\n\n1. first\n2. second\n\n| A | B |\n| --- | --- |\n| `x` | y |\n\n```\n<script>alert(1)</script>\n```\n\n> Note: **careful**\n\n![The window](img/there.png)\n\n## A section\n"
	p, err := render(md, readFake)
	if err != nil {
		t.Fatal(err)
	}
	got := p.body.String()
	for _, want := range []string{
		`<h1 id="title">Title</h1>`, `<em>soft</em>`, `<strong>strong</strong>`, `<code>&lt;b&gt;code&lt;/b&gt;</code>`,
		`<a href="https://example.org/a?b=1&amp;c=2">link</a>`, `<li>two continued</li>`, "<ol>\n<li>first</li>",
		`<th>A</th>`, `<td><code>x</code></td>`, `&lt;script&gt;alert(1)&lt;/script&gt;`, `<blockquote><p>Note: <strong>careful</strong></p></blockquote>`,
		`<img src="data:image/png;base64,`, `<figcaption>The window</figcaption>`, `id="a-section-2"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if len(p.images) != 1 || p.images[0] != "img/there.png" {
		t.Fatalf("images %v", p.images)
	}
}

func TestRenderRefuses(t *testing.T) {
	for _, md := range []string{
		"[x](javascript:alert(1))",
		"[x](file:///etc/passwd)",
		"[x](data:text/html,hi)",
		"![x](img/missing.png)",
		"![x](../secret.png)",
		"![x](img/there.png) and text",
		"```\nno end",
		"#### too deep",
		"an `unmatched code",
		"| a |\n| b |",
	} {
		if _, err := render(md, readFake); err == nil {
			t.Errorf("accepted %q", md)
		}
	}
}

func TestPlaceholder(t *testing.T) {
	dir := t.TempDir()
	md := "![One](img/one.png)\n\n![Two](img/two.png)\n"
	os.MkdirAll(filepath.Join(dir, "img"), 0o750)
	os.WriteFile(filepath.Join(dir, "img", "two.png"), fakePNG, 0o644)
	if err := writePlaceholders(md, dir); err != nil {
		t.Fatal(err)
	}
	one, _ := os.ReadFile(filepath.Join(dir, "img", "one.png"))
	two, _ := os.ReadFile(filepath.Join(dir, "img", "two.png"))
	if !strings.HasPrefix(string(one), "\x89PNG") || string(two) != string(fakePNG) {
		t.Fatal("placeholder missing, or an existing picture replaced")
	}
}

// The real manual: every screenshot exists, no script and no event handler
// anywhere, every heading has an anchor and every #link points to one.
func TestManual(t *testing.T) {
	root := filepath.Join("..", "..", "docs", "manual")
	md, err := os.ReadFile(filepath.Join(root, "manual.md"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := build(string(md), root, "test")
	if err != nil {
		t.Fatal(err)
	}
	page := string(out)
	low := strings.ToLower(page)
	if strings.Contains(low, "<script") || regexp.MustCompile(`\son[a-z]+=`).MatchString(low) || strings.Contains(low, "javascript:") {
		t.Fatal("the manual contains a script")
	}
	ids := map[string]bool{}
	for _, m := range regexp.MustCompile(`<h([1-3])( id="([^"]+)")?>`).FindAllStringSubmatch(page, -1) {
		if m[3] == "" {
			t.Errorf("heading without an anchor: %s", m[0])
		}
		ids[m[3]] = true
	}
	for _, m := range regexp.MustCompile(`href="#([^"]+)"`).FindAllStringSubmatch(page, -1) {
		if !ids[m[1]] {
			t.Errorf("link to #%s, which is not a heading", m[1])
		}
	}
	for _, section := range []string{"installing", "first-time-setup", "daily-use", "several-disks", "a-copy-in-a-local-folder", "restoring-files", "emergency-restore", "keys", "troubleshooting", "exit-codes"} {
		found := false
		for id := range ids {
			found = found || strings.HasSuffix(id, section)
		}
		if !found {
			t.Errorf("no section %q", section)
		}
	}
}
