package wil_test

import (
	"bytes"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The documentation is a Markdown site published as HTML and as Markdown for
// BonBon browsers and cmarkbrowser (ported from knowledge's site_test.go).
// These tests keep it that way: every page is in the page order, the pages
// link to each other as Markdown, the table of contents lists them, and the
// built HTML points at its Markdown.

// siteNoPublish are the Markdown files that are not website pages.
var siteNoPublish = map[string]bool{"TODO.md": true, "index.md": true}

// siteVar returns the value of a variable set on one line in a make file.
func siteVar(t *testing.T, file, name string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^` + name + ` *= *(.*)$`).FindSubmatch(b)
	if m == nil {
		t.Fatalf("%s has no %s", file, name)
	}
	return strings.TrimSpace(string(m[1]))
}

// sitePageOrder is PAGE_ORDER with its computed parts, the section 1 and
// section 7 manual pages built from TOPICS_1 and TOPICS_7, written out where
// they stand.
func sitePageOrder(t *testing.T) []string {
	t.Helper()
	expr := regexp.MustCompile(`\$\(addprefix wil-,\$\(addsuffix \.([0-9])\.md,\$\(TOPICS_([0-9])\)\)\)`)
	order := expr.ReplaceAllStringFunc(siteVar(t, "website.mak", "PAGE_ORDER"), func(s string) string {
		m := expr.FindStringSubmatch(s)
		if m[1] != m[2] {
			t.Fatalf("PAGE_ORDER gives section %s to TOPICS_%s", m[1], m[2])
		}
		var pages []string
		for _, topic := range strings.Fields(siteVar(t, "website.mak", "TOPICS_"+m[2])) {
			pages = append(pages, "wil-"+topic+"."+m[1]+".md")
		}
		return strings.Join(pages, " ")
	})
	return strings.Fields(order)
}

func sitePublishedPages(t *testing.T) []string {
	t.Helper()
	all, _ := filepath.Glob("*.md")
	var out []string
	for _, f := range all {
		if !siteNoPublish[f] {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func siteReadText(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSiteEveryPublishedPageIsInThePageOrder(t *testing.T) {
	order := append([]string(nil), sitePageOrder(t)...)
	sort.Strings(order)
	if got, want := strings.Join(order, " "), strings.Join(sitePublishedPages(t), " "); got != want {
		t.Errorf("PAGE_ORDER in website.mak\n  %s\nbut the published pages are\n  %s", got, want)
	}
	if o := sitePageOrder(t); o[0] != "README.md" {
		t.Errorf("the home page must come first: %v", o)
	}
}

// TOPICS_1 and TOPICS_7 are written in the Makefile and in website.mak; the
// lists must agree, or a manual page would be built and not published.
func TestSiteTopicsMatchTheMakefile(t *testing.T) {
	for _, name := range []string{"TOPICS_1", "TOPICS_7"} {
		if a, b := siteVar(t, "Makefile", name), siteVar(t, "website.mak", name); a != b {
			t.Errorf("%s differs\n  Makefile:    %s\n  website.mak: %s", name, a, b)
		}
	}
}

// The Markdown is the truth: a page links to another page as .md, and the
// HTML build turns that into .html (links-to-html.lua).
func TestSitePagesLinkToEachOtherAsMarkdown(t *testing.T) {
	link := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	published := map[string]bool{}
	for _, p := range sitePageOrder(t) {
		published[p] = true
	}
	for _, page := range sitePublishedPages(t) {
		for _, m := range link.FindAllStringSubmatch(siteReadText(t, page), -1) {
			dest := m[1]
			if strings.Contains(dest, "://") || strings.HasPrefix(dest, "#") || strings.HasPrefix(dest, "mailto:") {
				continue
			}
			file := strings.SplitN(dest, "#", 2)[0]
			switch {
			case strings.HasSuffix(file, ".html"):
				t.Errorf("%s links to %s: link to the .md page, the HTML build rewrites it", page, dest)
			case strings.HasSuffix(file, ".md") && !published[file] && !siteNoPublish[file]:
				t.Errorf("%s links to %s, which is not a published page", page, dest)
			}
		}
	}
}

// A pandoc "%" title block and JSON front matter show as text in a reader
// that follows CommonMark; YAML front matter is stripped.
func TestSitePagesStartLikeCommonMark(t *testing.T) {
	for _, page := range sitePublishedPages(t) {
		first := strings.SplitN(siteReadText(t, page), "\n", 2)[0]
		if strings.HasPrefix(first, "%") || strings.HasPrefix(first, "{") {
			t.Errorf("%s starts with %q, not YAML front matter or text", page, first)
		}
	}
}

func siteRunToc(t *testing.T) []byte {
	t.Helper()
	args := append([]string{"./toc.bash", siteVar(t, "website.mak", "BASE_URL"), siteVar(t, "website.mak", "PROJECT")}, sitePageOrder(t)...)
	out, err := exec.Command("bash", args...).Output()
	if err != nil {
		t.Fatalf("toc.bash: %v", err)
	}
	return out
}

type siteOutline struct {
	Text string        `xml:"text,attr"`
	URL  string        `xml:"url,attr"`
	Kids []siteOutline `xml:"outline"`
}

func (o siteOutline) leaves() []siteOutline {
	if len(o.Kids) == 0 {
		return []siteOutline{o}
	}
	var out []siteOutline
	for _, k := range o.Kids {
		out = append(out, k.leaves()...)
	}
	return out
}

func TestSiteTocListsThePagesInOrder(t *testing.T) {
	var doc struct {
		Body struct {
			Outlines []siteOutline `xml:"outline"`
		} `xml:"body"`
	}
	if err := xml.Unmarshal(siteRunToc(t), &doc); err != nil {
		t.Fatal(err)
	}
	var got []string
	titles := map[string]string{}
	for _, o := range doc.Body.Outlines {
		for _, l := range o.leaves() {
			got = append(got, l.URL)
			titles[l.URL] = l.Text
		}
	}
	var want []string
	base := siteVar(t, "website.mak", "BASE_URL")
	for _, p := range sitePageOrder(t) {
		if p == "README.md" {
			p = "index.md"
		}
		want = append(want, base+p)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("toc urls\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for url, title := range titles {
		if title == "" || title == "NAME" || strings.Contains(title, "*") || strings.HasSuffix(title, ".md") {
			t.Errorf("%s has the toc title %q: give the page a YAML title or a heading", url, title)
		}
	}
}

// The head's dateModified is the date of the last commit that touched a page,
// so committing the toc changes what a rebuild writes: that one line is left
// out of the comparison, or the test could never pass after a commit.
func TestSiteCommittedTocIsCurrent(t *testing.T) {
	withoutDate := func(s string) string {
		var keep []string
		for _, line := range strings.Split(s, "\n") {
			if !strings.Contains(line, "<dateModified>") {
				keep = append(keep, line)
			}
		}
		return strings.Join(keep, "\n")
	}
	if got, want := withoutDate(siteReadText(t, ".well-known/toc.opml")), withoutDate(string(siteRunToc(t))); got != want {
		t.Errorf(".well-known/toc.opml is out of date: run `make website`")
	}
}

func TestSiteIndexMdIsReadmeAndSiteIsNotJekyll(t *testing.T) {
	if siteReadText(t, "index.md") != siteReadText(t, "README.md") {
		t.Error("index.md differs from README.md: run `make website`")
	}
	if _, err := os.Stat(".nojekyll"); err != nil {
		t.Error("no .nojekyll: GitHub Pages would hide /.well-known/")
	}
}

// Each HTML page names its Markdown, for a reader that finds the HTML first.
func TestSiteHTMLPagesPointAtTheirMarkdown(t *testing.T) {
	for _, md := range sitePageOrder(t) {
		html := strings.TrimSuffix(md, ".md") + ".html"
		want := md
		if md == "README.md" {
			html, want = "index.html", "index.md"
		}
		page := siteReadText(t, html)
		if !strings.Contains(page, `<link rel="alternate" type="text/markdown" href="`+want+`">`) {
			t.Errorf("%s has no alternate link to %s: run `make website`", html, want)
		}
	}
}

func TestSiteLinksToHTMLFilter(t *testing.T) {
	pandoc, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip("no pandoc")
	}
	src := "[a](wil.1.md#exit-status) [b](README.md) [c](https://example.org/x.md) [d](mailto:a@b.c) [e](#top) [f](other.html) [g](/abs.md)\n"
	cmd := exec.Command(pandoc, "--from", "markdown", "--to", "markdown", "--wrap=none", "--lua-filter=links-to-html.lua")
	cmd.Stdin = strings.NewReader(src)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	want := "[a](wil.1.html#exit-status) [b](index.html) [c](https://example.org/x.md) [d](mailto:a@b.c) [e](#top) [f](other.html) [g](/abs.md)"
	if got := strings.TrimSpace(out.String()); got != want {
		t.Errorf("links-to-html.lua\n got %s\nwant %s", got, want)
	}
}
