package sweep

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dewey/miniflux-sidekick/internal/digest"
	"github.com/dewey/miniflux-sidekick/internal/killfile"
	miniflux "miniflux.app/v2/client"
)

type fakeClient struct {
	entries []*miniflux.Entry
	updated []int64
}

func (f *fakeClient) EntriesContext(_ context.Context, flt *miniflux.Filter) (*miniflux.EntryResultSet, error) {
	end := min(flt.Offset+flt.Limit, len(f.entries))
	return &miniflux.EntryResultSet{Entries: f.entries[min(flt.Offset, end):end]}, nil
}

func (f *fakeClient) UpdateEntriesContext(_ context.Context, ids []int64, _ string) error {
	f.updated = append(f.updated, ids...)
	return nil
}

func TestRun(t *testing.T) {
	rules, err := killfile.Parse(strings.NewReader(`ignore-article * "title =~ ^Sponsor"`))
	if err != nil {
		t.Fatal(err)
	}
	feed := &miniflux.Feed{FeedURL: "https://a.com/feed"}
	skipped := &miniflux.Feed{FeedURL: "https://skip.example/feed.xml"}
	entries := []*miniflux.Entry{{ID: 1000, Title: "Sponsor digest", Feed: skipped}}
	for i := range 250 {
		title := "Post"
		if i%50 == 0 {
			title = "Sponsor: x"
		}
		entries = append(entries, &miniflux.Entry{ID: int64(i), Title: title, Feed: feed})
	}

	tests := []struct {
		name   string
		dryRun bool
		want   int
	}{
		{"marks across pages", false, 5},
		{"dry run changes nothing", true, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &fakeClient{entries: entries}
			log := digest.NewLog(filepath.Join(t.TempDir(), "state"))
			if err := Run(t.Context(), c, rules, Options{DryRun: tt.dryRun, SkipFeed: "https://skip.example", Log: log}); err != nil {
				t.Fatal(err)
			}
			if len(c.updated) != tt.want {
				t.Errorf("updated %d entries, want %d", len(c.updated), tt.want)
			}
			hits, err := log.Load()
			if err != nil {
				t.Fatal(err)
			}
			if len(hits) != tt.want {
				t.Errorf("logged %d hits, want %d", len(hits), tt.want)
			}
		})
	}
}
