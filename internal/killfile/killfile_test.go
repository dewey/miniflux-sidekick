package killfile

import (
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	const src = `
# comment
ignore-article "https://example.com" "title =~ \[Sponsor\]"
ignore-article "https://xkcd.com/atom.xml" "title # Lunar,Moon"
ignore-article * "url =~ /linked/.*copilot"
ignore-article * "tag !# keep"
`
	rules, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 4 {
		t.Fatalf("got %d rules, want 4", len(rules))
	}
	tests := []struct {
		name  string
		entry Entry
		want  bool
	}{
		{"regex hit", Entry{FeedURL: "https://example.com/feed", Title: "[Sponsor] x", Tags: []string{"keep"}}, true},
		{"regex on other feed", Entry{FeedURL: "https://other.com/feed", Title: "[Sponsor] x", Tags: []string{"keep"}}, false},
		{"terms hit", Entry{FeedURL: "https://xkcd.com/atom.xml", Title: "Moon", Tags: []string{"keep"}}, true},
		{"terms miss", Entry{FeedURL: "https://xkcd.com/atom.xml", Title: "Sun", Tags: []string{"keep"}}, false},
		{"wildcard url", Entry{FeedURL: "https://a.com", URL: "https://df.com/linked/2026/12/12/copilot-money", Tags: []string{"keep"}}, true},
		{"negated tag", Entry{FeedURL: "https://a.com", Tags: []string{"other"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got := Match(rules, tt.entry)
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	for _, src := range []string{
		`ignore-article * "title =~ ("`,
		`ignore-article * "bogus =~ x"`,
		`nonsense`,
	} {
		if _, err := Parse(strings.NewReader(src)); err == nil {
			t.Errorf("want error for %q", src)
		}
	}
}
