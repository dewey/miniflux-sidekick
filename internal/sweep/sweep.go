package sweep

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/dewey/miniflux-sidekick/internal/digest"
	"github.com/dewey/miniflux-sidekick/internal/killfile"
	miniflux "miniflux.app/v2/client"
)

const pageSize = 100

type client interface {
	EntriesContext(ctx context.Context, f *miniflux.Filter) (*miniflux.EntryResultSet, error)
	UpdateEntriesContext(ctx context.Context, ids []int64, status string) error
}

// Options controls a sweep. Entries of feeds with a URL starting with SkipFeed are never touched.
type Options struct {
	DryRun   bool
	SkipFeed string
	Log      *digest.Log
}

// Run marks unread entries that match a rule as read. With DryRun it only logs.
func Run(ctx context.Context, c client, rules []killfile.Rule, o Options) error {
	var ids []int64
	var hits []digest.Hit
	for offset := 0; ; offset += pageSize {
		res, err := c.EntriesContext(ctx, &miniflux.Filter{
			Status:    miniflux.EntryStatusUnread,
			Order:     "id",
			Direction: "asc",
			Limit:     pageSize,
			Offset:    offset,
		})
		if err != nil {
			return err
		}
		for _, e := range res.Entries {
			if strings.HasPrefix(e.Feed.FeedURL, o.SkipFeed) {
				continue
			}
			rule, ok := killfile.Match(rules, killfile.Entry{
				FeedURL: e.Feed.FeedURL,
				Title:   e.Title,
				Content: e.Content,
				URL:     e.URL,
				Author:  e.Author,
				Tags:    e.Tags,
			})
			if !ok {
				continue
			}
			slog.Info("matched", "dry_run", o.DryRun, "entry_id", e.ID, "feed", e.Feed.Title, "title", e.Title, "url", e.URL, "rule", rule)
			ids = append(ids, e.ID)
			hits = append(hits, digest.Hit{Time: time.Now().UTC(), EntryID: e.ID, Feed: e.Feed.Title, Title: e.Title, URL: e.URL, Rule: rule.String()})
		}
		if len(res.Entries) < pageSize {
			break
		}
	}
	if o.DryRun || len(ids) == 0 {
		return nil
	}
	if err := c.UpdateEntriesContext(ctx, ids, miniflux.EntryStatusRead); err != nil {
		return err
	}
	return o.Log.Append(hits)
}
