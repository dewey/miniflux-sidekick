package killfile

import (
	"os"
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

func TestShippedKillfile(t *testing.T) {
	f, err := os.Open("../../killfile")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rules, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		entry Entry
		want  bool
	}{
		{"datasette release", Entry{
			FeedURL: "https://simonwillison.net/atom/everything/",
			Title:   "datasette-graphql 3.2a0",
			Content: `<p><strong>Release:</strong> <a href="https://github.com/simonw/datasette-graphql/releases/tag/3.2a0">datasette-graphql 3.2a0</a></p>`,
		}, true},
		{"simon article", Entry{
			FeedURL: "https://simonwillison.net/atom/everything/",
			Title:   "Adding GraphQL support to Datasette, and assembling queries with Datasette Agent",
			Content: `<p>I recorded a video about GraphQL.</p>`,
		}, false},
		{"gruber sponsor linked post", Entry{
			FeedURL: "https://daringfireball.net/feeds/main",
			Title:   "Copilot Money",
			Content: `<p>My thanks to Copilot Money for sponsoring this week at DF. Copilot Money brings your spending together.</p>`,
		}, true},
		{"gruber sponsor department post", Entry{
			FeedURL: "https://daringfireball.net/feeds/main",
			Title:   "[Sponsor] Copilot Money",
			Content: `<p>Copilot Money brings your spending together.</p>`,
		}, true},
		{"gruber normal post", Entry{
			FeedURL: "https://daringfireball.net/feeds/main",
			Title:   "Microsoft Took the ‘Copilot+ PC’ Brand Out Behind the Shed",
			Content: `<p>Funny.</p>`,
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, got := Match(rules, tt.entry); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
