package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// indexNames reads the topic names from `wil help index`.
func indexNames(t *testing.T) []string {
	t.Helper()
	code, out, errs := run(t, "", "", "help", "index")
	if code != 0 {
		t.Fatalf("help index: exit %d, stderr %q", code, errs)
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			names = append(names, f[0])
		}
	}
	return names
}

// pageName is a topic's manual page, as SEE ALSO writes it: wil-test(1).
func pageName(t Topic) string {
	return fmt.Sprintf("wil-%s(%d)", t.Name, t.Section)
}

func TestHelpIndexListsTheTopics(t *testing.T) {
	got := strings.Join(indexNames(t), " ")
	if got != "compile build run test vet fmt imports modules exit-status" {
		t.Errorf("help index lists %q", got)
	}
}

func TestEveryWayToAskForATopic(t *testing.T) {
	for _, args := range [][]string{
		{"help", "test"}, {"-help", "test"}, {"-h", "test"}, {"--help", "test"},
		{"test", "-h"}, {"test", "-help"},
	} {
		code, out, errs := run(t, "", "", args...)
		if code != 0 || !strings.HasPrefix(out, "---\ntitle: wil-test\nsection: 1\n") || !strings.Contains(out, "-run PATTERN") {
			t.Errorf("%v: exit %d, stdout %.80q, stderr %q", args, code, out, errs)
		}
	}
}

// Every verb answers -h with its own page, before it reads any argument.
func TestEveryVerbHasItsPage(t *testing.T) {
	for _, verb := range verbs {
		if verb == "help" || verb == "version" || verb == "license" {
			continue
		}
		code, out, errs := run(t, "", "", verb, "-h")
		if code != 0 || !strings.HasPrefix(out, "---\ntitle: wil-"+verb+"\nsection: 1\n") {
			t.Errorf("%s -h: exit %d, stdout %.80q, stderr %q", verb, code, out, errs)
		}
	}
}

func TestEveryVerbIsATopic(t *testing.T) {
	for _, verb := range verbs {
		if verb == "help" || verb == "version" || verb == "license" {
			continue
		}
		found := false
		for _, topic := range Topics {
			if topic.Name == verb && topic.Section == 1 {
				found = true
			}
		}
		if !found {
			t.Errorf("verb %s has no section 1 topic", verb)
		}
	}
}

func TestUnknownOrExtraTopicIsUsage(t *testing.T) {
	for _, args := range [][]string{{"help", "nope"}, {"help", "test", "vet"}, {"-help", "nope"}} {
		code, _, errs := run(t, "", "", args...)
		if code != 2 || !strings.Contains(errs, "help index") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errs)
		}
	}
}

func TestTheMainPageNamesTheIndexAndEveryTopic(t *testing.T) {
	_, page, _ := run(t, "", "", "-help")
	if !strings.Contains(page, "help index") {
		t.Error("the wil(1) page does not mention help index")
	}
	for _, topic := range Topics {
		if !strings.Contains(page, pageName(topic)) {
			t.Errorf("SEE ALSO of the wil(1) page lacks %s", pageName(topic))
		}
	}
}

// Every page a topic names in its text is a page that exists.
func TestTopicsNameOnlyPagesThatExist(t *testing.T) {
	known := map[string]bool{"wil(1)": true}
	for _, topic := range Topics {
		known[pageName(topic)] = true
	}
	ref := regexp.MustCompile(`wil(-[a-z-]+)?\([0-9]\)`)
	pages := []string{helpText}
	for _, topic := range Topics {
		pages = append(pages, topicPage(topic))
	}
	for _, page := range pages {
		page = strings.ReplaceAll(page, "{app_name}", "wil")
		for _, name := range ref.FindAllString(page, -1) {
			if !known[name] {
				t.Errorf("a page names %s, which does not exist", name)
			}
		}
	}
}

// body drops the YAML front matter, which carries the version, the commit
// and the date.
func body(s string) string {
	lines := strings.SplitAfter(s, "\n")
	if len(lines) == 0 || lines[0] != "---\n" {
		return s
	}
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---\n" {
			return strings.Join(lines[i+1:], "")
		}
	}
	return s
}

// The committed pages are what `wil -help` and `wil help TOPIC` say now:
// `make man-pages` writes them.
func TestManPagesAreCurrent(t *testing.T) {
	check := func(file string, args ...string) {
		have, err := os.ReadFile(filepath.Join("..", "..", file))
		if err != nil {
			t.Errorf("%s: %v (run make man-pages)", file, err)
			return
		}
		_, out, _ := run(t, "", "", args...)
		if body(string(have)) != body(out) {
			t.Errorf("%s is out of date: run make man-pages", file)
		}
	}
	check("wil.1.md", "-help")
	var listed []string
	for _, topic := range Topics {
		file := fmt.Sprintf("wil-%s.%d.md", topic.Name, topic.Section)
		listed = append(listed, file)
		check(file, "help", topic.Name)
	}
	onDisk, _ := filepath.Glob(filepath.Join("..", "..", "wil-*.[17].md"))
	for i, p := range onDisk {
		onDisk[i] = filepath.Base(p)
	}
	sort.Strings(onDisk)
	sort.Strings(listed)
	if strings.Join(onDisk, " ") != strings.Join(listed, " ") {
		t.Errorf("wil-*.md pages %v, topics %v", onDisk, listed)
	}
}

// The Makefile's TOPICS_1 and TOPICS_7 lines are what make man-pages loops over.
func TestMakefileTopicsAreTheIndex(t *testing.T) {
	mk, err := os.ReadFile(filepath.Join("..", "..", "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range []int{1, 7} {
		m := regexp.MustCompile(fmt.Sprintf(`(?m)^TOPICS_%d *= *(.*)$`, section)).FindSubmatch(mk)
		if m == nil {
			t.Fatalf("Makefile has no TOPICS_%d line", section)
		}
		var want []string
		for _, topic := range Topics {
			if topic.Section == section {
				want = append(want, topic.Name)
			}
		}
		if got := strings.Join(strings.Fields(string(m[1])), " "); got != strings.Join(want, " ") {
			t.Errorf("Makefile TOPICS_%d = %q, topics %q", section, got, strings.Join(want, " "))
		}
	}
}
