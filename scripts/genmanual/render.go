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
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"
)

// The manual uses a small part of Markdown: headings (#, ##, ###),
// paragraphs, lists (- and 1.), tables, code blocks (```), quotes (>),
// images on a line of their own, links, `code`, **bold** and *italic*.
// Everything else is text. All text is escaped; the only tags in the output
// are the ones written here, so the HTML has no scripts.

var (
	imageRe   = regexp.MustCompile(`^!\[([^\]]*)\]\((img/[a-z0-9-]{1,64}\.png)\)$`)
	linkRe    = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	boldRe    = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	italicRe  = regexp.MustCompile(`\*([^*\s][^*]*)\*`)
	orderedRe = regexp.MustCompile(`^\d{1,3}\. `)
	slugDrop  = regexp.MustCompile(`[^a-z0-9 -]`)
)

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// heading is one heading, for the contents and the anchor test.
type heading struct {
	level int
	text  string
	id    string
}

// page is the result of rendering.
type page struct {
	body     strings.Builder
	headings []heading
	images   []string
	ids      map[string]bool
	read     func(name string) ([]byte, error)
}

// render turns the manual into the body of the HTML page. read returns the
// bytes of an image such as "img/status-done.png".
func render(md string, read func(name string) ([]byte, error)) (*page, error) {
	p := &page{ids: map[string]bool{}, read: read}
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var para []string
	flush := func() error {
		if len(para) == 0 {
			return nil
		}
		text, err := inline(strings.Join(para, " "))
		para = nil
		if err != nil {
			return err
		}
		p.body.WriteString("<p>" + text + "</p>\n")
		return nil
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			if err := flush(); err != nil {
				return nil, err
			}
		case strings.HasPrefix(trimmed, "```"):
			if err := flush(); err != nil {
				return nil, err
			}
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			if i == len(lines) {
				return nil, errors.New("code block without its closing ```")
			}
			p.body.WriteString("<pre><code>" + html.EscapeString(strings.Join(code, "\n")) + "</code></pre>\n")
		case strings.HasPrefix(trimmed, "#"):
			if err := flush(); err != nil {
				return nil, err
			}
			if err := p.heading(trimmed); err != nil {
				return nil, err
			}
		case strings.HasPrefix(trimmed, "!["):
			if err := flush(); err != nil {
				return nil, err
			}
			if err := p.image(trimmed); err != nil {
				return nil, err
			}
		case strings.HasPrefix(trimmed, "|"):
			if err := flush(); err != nil {
				return nil, err
			}
			var rows []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				rows = append(rows, strings.TrimSpace(lines[i]))
			}
			i--
			if err := p.table(rows); err != nil {
				return nil, err
			}
		case strings.HasPrefix(trimmed, "- ") || orderedRe.MatchString(trimmed):
			if err := flush(); err != nil {
				return nil, err
			}
			ordered := orderedRe.MatchString(trimmed)
			var items []string
			for ; i < len(lines); i++ {
				t := strings.TrimSpace(lines[i])
				switch {
				case !ordered && strings.HasPrefix(t, "- "):
					items = append(items, strings.TrimPrefix(t, "- "))
				case ordered && orderedRe.MatchString(t):
					items = append(items, orderedRe.ReplaceAllString(t, ""))
				case t != "" && len(items) > 0 && strings.HasPrefix(lines[i], "  "):
					items[len(items)-1] += " " + t // continued item
				default:
					goto done
				}
			}
		done:
			i--
			if err := p.list(items, ordered); err != nil {
				return nil, err
			}
		case strings.HasPrefix(trimmed, ">"):
			if err := flush(); err != nil {
				return nil, err
			}
			var quote []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">"); i++ {
				quote = append(quote, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")))
			}
			i--
			text, err := inline(strings.Join(quote, " "))
			if err != nil {
				return nil, err
			}
			p.body.WriteString("<blockquote><p>" + text + "</p></blockquote>\n")
		default:
			para = append(para, trimmed)
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return p, nil
}

// slug makes the anchor of a heading: "2. First-time setup" -> "2-first-time-setup".
func slug(text string) string {
	s := slugDrop.ReplaceAllString(strings.ToLower(text), "")
	s = strings.Join(strings.Fields(s), "-")
	if s == "" {
		s = "section"
	}
	return s
}

func (p *page) heading(line string) error {
	level := len(line) - len(strings.TrimLeft(line, "#"))
	text := strings.TrimSpace(line[level:])
	if level > 3 || text == "" {
		return fmt.Errorf("unsupported heading %q", line)
	}
	id := slug(text)
	for n := 2; p.ids[id]; n++ {
		id = fmt.Sprintf("%s-%d", slug(text), n)
	}
	p.ids[id] = true
	h, err := inline(text)
	if err != nil {
		return err
	}
	p.headings = append(p.headings, heading{level: level, text: text, id: id})
	fmt.Fprintf(&p.body, "<h%d id=\"%s\">%s</h%d>\n", level, id, h, level)
	return nil
}

func (p *page) image(line string) error {
	m := imageRe.FindStringSubmatch(line)
	if m == nil {
		return fmt.Errorf("image %q: only ![text](img/name.png) on a line of its own", line)
	}
	data, err := p.read(m[2])
	if err != nil {
		return fmt.Errorf("image %s: %w", m[2], err)
	}
	if !bytes.HasPrefix(data, pngMagic) {
		return fmt.Errorf("image %s is not a PNG file", m[2])
	}
	p.images = append(p.images, m[2])
	alt := html.EscapeString(m[1])
	fmt.Fprintf(&p.body, "<figure><img src=\"data:image/png;base64,%s\" alt=\"%s\"><figcaption>%s</figcaption></figure>\n",
		base64.StdEncoding.EncodeToString(data), alt, alt)
	return nil
}

func cells(row string) []string {
	row = strings.TrimSuffix(strings.TrimPrefix(row, "|"), "|")
	out := strings.Split(row, "|")
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}

func (p *page) table(rows []string) error {
	if len(rows) < 2 || !strings.Contains(rows[1], "---") {
		return fmt.Errorf("table without a header line: %q", rows[0])
	}
	p.body.WriteString("<table>\n<thead><tr>")
	for _, c := range cells(rows[0]) {
		t, err := inline(c)
		if err != nil {
			return err
		}
		p.body.WriteString("<th>" + t + "</th>")
	}
	p.body.WriteString("</tr></thead>\n<tbody>\n")
	for _, r := range rows[2:] {
		p.body.WriteString("<tr>")
		for _, c := range cells(r) {
			t, err := inline(c)
			if err != nil {
				return err
			}
			p.body.WriteString("<td>" + t + "</td>")
		}
		p.body.WriteString("</tr>\n")
	}
	p.body.WriteString("</tbody>\n</table>\n")
	return nil
}

func (p *page) list(items []string, ordered bool) error {
	tag := "ul"
	if ordered {
		tag = "ol"
	}
	p.body.WriteString("<" + tag + ">\n")
	for _, it := range items {
		t, err := inline(it)
		if err != nil {
			return err
		}
		p.body.WriteString("<li>" + t + "</li>\n")
	}
	p.body.WriteString("</" + tag + ">\n")
	return nil
}

// inline formats a line: `code`, links, **bold** and *italic*. Text is
// escaped first; a link may only go to https://, http:// or an anchor.
func inline(s string) (string, error) {
	parts := strings.Split(s, "`")
	if len(parts)%2 == 0 {
		return "", fmt.Errorf("unmatched ` in %q", s)
	}
	var b strings.Builder
	for i, part := range parts {
		if i%2 == 1 {
			b.WriteString("<code>" + html.EscapeString(part) + "</code>")
			continue
		}
		t := html.EscapeString(part)
		var lerr error
		t = linkRe.ReplaceAllStringFunc(t, func(m string) string {
			sub := linkRe.FindStringSubmatch(m)
			url := html.UnescapeString(sub[2])
			allowed := strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "#")
			if !allowed || strings.ContainsAny(url, "\"'<>") {
				lerr = fmt.Errorf("link %q: only http(s) and #anchors", url)
				return m
			}
			return "<a href=\"" + html.EscapeString(url) + "\">" + sub[1] + "</a>"
		})
		if lerr != nil {
			return "", lerr
		}
		t = boldRe.ReplaceAllString(t, "<strong>$1</strong>")
		t = italicRe.ReplaceAllString(t, "<em>$1</em>")
		b.WriteString(t)
	}
	return b.String(), nil
}
