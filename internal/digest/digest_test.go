package digest

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogRoundTrip(t *testing.T) {
	l := NewLog(filepath.Join(t.TempDir(), "state"))
	want := Hit{Time: time.Unix(1700000000, 0).UTC(), EntryID: 1, Title: "a", Rule: "r"}
	if err := l.Append([]Hit{want}); err != nil {
		t.Fatal(err)
	}
	got, err := l.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestWriteFeedSkipsCurrentWeek(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	hits := []Hit{
		{Time: time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC), Title: "last <week>", URL: "https://a.com/x", Rule: `* "title =~ x"`},
		{Time: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), Title: "this week"},
	}
	var buf bytes.Buffer
	if err := WriteFeed(&buf, hits, "https://s.example", now); err != nil {
		t.Fatal(err)
	}
	var feed jsonFeed
	if err := json.Unmarshal(buf.Bytes(), &feed); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if len(feed.Items) != 1 || feed.Items[0].Title != "1 filtered posts in 2026-W50" {
		t.Errorf("missing last week entry:\n%s", out)
	}
	if strings.Contains(out, "this week") || strings.Contains(out, "2026-W51") {
		t.Errorf("current week must not be listed:\n%s", out)
	}
	if !strings.Contains(feed.Items[0].ContentHTML, "last &lt;week&gt;") {
		t.Errorf("title not escaped:\n%s", feed.Items[0].ContentHTML)
	}
}
