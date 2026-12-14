package digest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

const weeks = 12

// Hit is one entry that was marked as read.
type Hit struct {
	Time    time.Time `json:"time"`
	EntryID int64     `json:"entry_id"`
	Feed    string    `json:"feed"`
	Title   string    `json:"title"`
	URL     string    `json:"url"`
	Rule    string    `json:"rule"`
}

// Log is an append-only JSON lines file of hits.
type Log struct {
	mu   sync.Mutex
	path string
}

func NewLog(path string) *Log { return &Log{path: path} }

func (l *Log) Append(hits []Hit) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for _, h := range hits {
		if err = enc.Encode(h); err != nil {
			f.Close()
			return err
		}
	}
	return f.Close()
}

func (l *Log) Load() ([]Hit, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.Open(l.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var hits []Hit
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		var h Hit
		if err = json.Unmarshal(s.Bytes(), &h); err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	return hits, s.Err()
}

type jsonFeed struct {
	Version     string     `json:"version"`
	Title       string     `json:"title"`
	HomePageURL string     `json:"home_page_url"`
	FeedURL     string     `json:"feed_url"`
	Items       []jsonItem `json:"items"`
}

type jsonItem struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	URL           string `json:"url"`
	ContentHTML   string `json:"content_html"`
	DatePublished string `json:"date_published"`
}

// WriteFeed renders one JSON Feed item per completed ISO week. The current week is left out
// so items never change after Miniflux has fetched them.
func WriteFeed(w io.Writer, hits []Hit, baseURL string, now time.Time) error {
	byWeek := map[string][]Hit{}
	for _, h := range hits {
		y, wk := h.Time.UTC().ISOWeek()
		key := fmt.Sprintf("%d-W%02d", y, wk)
		byWeek[key] = append(byWeek[key], h)
	}
	cy, cw := now.UTC().ISOWeek()
	current := fmt.Sprintf("%d-W%02d", cy, cw)
	keys := make([]string, 0, len(byWeek))
	for k := range byWeek {
		if k != current {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	slices.Reverse(keys)
	keys = keys[:min(len(keys), weeks)]

	feed := jsonFeed{
		Version:     "https://jsonfeed.org/version/1.1",
		Title:       "Filtered by miniflux-sidekick",
		HomePageURL: baseURL + "/",
		FeedURL:     baseURL + "/feed.json",
		Items:       []jsonItem{},
	}
	for _, k := range keys {
		hs := byWeek[k]
		slices.SortFunc(hs, func(a, b Hit) int { return a.Time.Compare(b.Time) })
		feed.Items = append(feed.Items, jsonItem{
			ID:            baseURL + "/feed/" + k,
			Title:         fmt.Sprintf("%d filtered posts in %s", len(hs), k),
			URL:           baseURL + "/",
			ContentHTML:   render(hs),
			DatePublished: hs[len(hs)-1].Time.UTC().Format(time.RFC3339),
		})
	}
	return json.NewEncoder(w).Encode(feed)
}

func render(hits []Hit) string {
	byRule := map[string][]Hit{}
	var rules []string
	for _, h := range hits {
		if _, ok := byRule[h.Rule]; !ok {
			rules = append(rules, h.Rule)
		}
		byRule[h.Rule] = append(byRule[h.Rule], h)
	}
	var b strings.Builder
	for _, r := range rules {
		fmt.Fprintf(&b, "<h3><code>%s</code></h3><ul>", html.EscapeString(r))
		for _, h := range byRule[r] {
			fmt.Fprintf(&b, `<li><a href="%s">%s</a> (%s)</li>`, html.EscapeString(h.URL), html.EscapeString(h.Title), html.EscapeString(h.Feed))
		}
		b.WriteString("</ul>")
	}
	return b.String()
}
