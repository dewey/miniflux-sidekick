package killfile

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
)

var ruleRe = regexp.MustCompile(`^ignore-article\s+"?([^"\s]+)"?\s+"(.+)"$`)

var exprRe = regexp.MustCompile(`^(\w+)\s+(=~|!~|!#|#)\s+(.+)$`)

// Entry is the part of a feed entry that rules can look at.
type Entry struct {
	FeedURL string
	Title   string
	Content string
	URL     string
	Author  string
	Tags    []string
}

// Rule marks matching entries of a feed as read.
type Rule struct {
	feed   string
	attr   string
	negate bool
	re     *regexp.Regexp
	terms  []string
	line   string
}

// Parse reads a killfile. Invalid lines are errors, blank lines and comments are skipped.
func Parse(r io.Reader) ([]Rule, error) {
	var rules []Rule
	s := bufio.NewScanner(r)
	for n := 1; s.Scan(); n++ {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rule, err := parseRule(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		rules = append(rules, rule)
	}
	return rules, s.Err()
}

func parseRule(line string) (Rule, error) {
	m := ruleRe.FindStringSubmatch(line)
	if m == nil {
		return Rule{}, fmt.Errorf("invalid rule %q", line)
	}
	e := exprRe.FindStringSubmatch(m[2])
	if e == nil {
		return Rule{}, fmt.Errorf("invalid filter expression %q", m[2])
	}
	rule := Rule{feed: m[1], attr: e[1], negate: strings.HasPrefix(e[2], "!"), line: line}
	switch rule.attr {
	case "title", "content", "url", "author", "tag":
	default:
		return Rule{}, fmt.Errorf("unknown attribute %q", rule.attr)
	}
	if strings.HasSuffix(e[2], "~") {
		re, err := regexp.Compile(e[3])
		if err != nil {
			return Rule{}, err
		}
		rule.re = re
	} else {
		rule.terms = strings.Split(e[3], ",")
	}
	return rule, nil
}

func (r Rule) String() string { return r.line }

// Matches reports whether the rule applies to the entry's feed and the expression holds.
func (r Rule) Matches(e Entry) bool {
	if r.feed != "*" && !strings.Contains(e.FeedURL, r.feed) {
		return false
	}
	var values []string
	switch r.attr {
	case "title":
		values = []string{e.Title}
	case "content":
		values = []string{e.Content}
	case "url":
		values = []string{e.URL}
	case "author":
		values = []string{e.Author}
	case "tag":
		values = e.Tags
	}
	var hit bool
	for _, v := range values {
		if r.re != nil {
			hit = hit || r.re.MatchString(v)
			continue
		}
		for _, t := range r.terms {
			hit = hit || strings.Contains(v, t)
		}
	}
	return hit != r.negate
}

// Match returns the first rule that matches the entry.
func Match(rules []Rule, e Entry) (Rule, bool) {
	for _, r := range rules {
		if r.Matches(e) {
			return r, true
		}
	}
	return Rule{}, false
}
