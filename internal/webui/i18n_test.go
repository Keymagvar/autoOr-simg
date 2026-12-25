package webui

import (
	"regexp"
	"slices"
	"testing"
)

// Every text exists in every language, with the same placeholders.
func TestTranslationsAreComplete(t *testing.T) {
	b, err := webFS.ReadFile("web/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	langs := regexp.MustCompile(`(?ms)^  ([a-z]{2}): \{\n(.*?)^  \},`).FindAllStringSubmatch(string(b), -1)
	if len(langs) != 10 || langs[0][1] != "en" {
		t.Fatalf("%d languages", len(langs))
	}
	entry := regexp.MustCompile("(?ms)^    '([a-z_.]+)': (.*?),$")
	param := regexp.MustCompile(`p\.\w+`)
	read := func(body string) map[string][]string {
		m := map[string][]string{}
		for _, e := range entry.FindAllStringSubmatch(body, -1) {
			ps := param.FindAllString(e[2], -1)
			slices.Sort(ps)
			m[e[1]] = slices.Compact(ps)
		}
		return m
	}
	en := read(langs[0][2])
	if len(en) < 180 {
		t.Fatalf("only %d English texts found", len(en))
	}
	for _, l := range langs[1:] {
		m := read(l[2])
		for k, ps := range en {
			if got, ok := m[k]; !ok {
				t.Errorf("%s: %s is not translated", l[1], k)
			} else if !slices.Equal(got, ps) {
				t.Errorf("%s: %s has %v, want %v", l[1], k, got, ps)
			}
		}
		for k := range m {
			if _, ok := en[k]; !ok {
				t.Errorf("%s: %s no longer exists", l[1], k)
			}
		}
	}
}
