package main

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Options struct {
	Path      string
	Since     string
	Author    string
	Top       int
	StaleDays int
	Now       time.Time
}

type Report struct {
	Repo          string        `json:"repo"`
	Branch        string        `json:"branch"`
	Window        string        `json:"window"`
	AuthorFilter  string        `json:"author_filter,omitempty"`
	GeneratedAt   time.Time     `json:"generated_at"`
	Overview      Overview      `json:"overview"`
	Weekly        []WeekBucket  `json:"weekly"`
	Hotspots      []FileChurn   `json:"hotspots"`
	Contributors  []Contributor `json:"contributors"`
	BusFactor     int           `json:"bus_factor"`
	StaleBranches []StaleBranch `json:"stale_branches"`
}

type Overview struct {
	TotalCommits   int     `json:"total_commits"`
	ActiveAuthors  int     `json:"active_authors"`
	LinesAdded     int     `json:"lines_added"`
	LinesDeleted   int     `json:"lines_deleted"`
	ActiveDays     int     `json:"active_days"`
	LongestStreak  int     `json:"longest_streak_days"`
	CommitsPerWeek float64 `json:"commits_per_week"`
}

type WeekBucket struct {
	WeekStart string `json:"week_start"`
	Commits   int    `json:"commits"`
}

type FileChurn struct {
	Path    string `json:"path"`
	Commits int    `json:"commits"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
}

type Contributor struct {
	Name     string  `json:"name"`
	Commits  int     `json:"commits"`
	SharePct float64 `json:"share_pct"`
	Added    int     `json:"added"`
	Deleted  int     `json:"deleted"`
}

type StaleBranch struct {
	Name         string `json:"name"`
	LastCommit   string `json:"last_commit"`
	DaysInactive int    `json:"days_inactive"`
	Current      bool   `json:"current"`
}

func ParseSince(spec string, now time.Time) (time.Time, error) {
	s := strings.TrimSpace(strings.ToLower(spec))
	if s == "" || s == "all" {
		return time.Time{}, nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.UTC(), nil
	}
	if len(s) < 2 {
		return time.Time{}, fmt.Errorf("invalid --since %q (use 90d, 12w, 6m, 1y, YYYY-MM-DD, or all)", spec)
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n <= 0 {
		return time.Time{}, fmt.Errorf("invalid --since %q (expected positive integer + d/w/m/y)", spec)
	}
	switch s[len(s)-1] {
	case 'd':
		return now.AddDate(0, 0, -n), nil
	case 'w':
		return now.AddDate(0, 0, -n*7), nil
	case 'm':
		return now.AddDate(0, -n, 0), nil
	case 'y':
		return now.AddDate(-n, 0, 0), nil
	default:
		return time.Time{}, fmt.Errorf("invalid --since unit %q (supported: d, w, m, y)", s[len(s)-1:])
	}
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", errors.New(msg)
		}
		return "", err
	}
	return out.String(), nil
}

func Analyze(opts Options) (*Report, error) {
	now := opts.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if opts.Path == "" {
		opts.Path = "."
	}
	if opts.Top <= 0 {
		opts.Top = 10
	}
	if opts.StaleDays <= 0 {
		opts.StaleDays = 30
	}
	sinceTime, err := ParseSince(opts.Since, now)
	if err != nil {
		return nil, err
	}
	topLevel, err := runGit(opts.Path, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("not a git repository: %w", err)
	}
	repoRoot, window := strings.TrimSpace(topLevel), strings.TrimSpace(opts.Since)
	if window == "" {
		window = "all"
	}
	authorFilter := strings.TrimSpace(opts.Author)
	rep := &Report{
		Repo: filepath.Base(repoRoot), Branch: detectBranch(repoRoot),
		Window: window, AuthorFilter: authorFilter, GeneratedAt: now,
		Weekly: []WeekBucket{}, Hotspots: []FileChurn{},
		Contributors: []Contributor{}, StaleBranches: []StaleBranch{},
	}
	if _, err := runGit(repoRoot, "rev-parse", "--verify", "HEAD"); err != nil {
		return rep, nil
	}
	logArgs := []string{"log", "--no-merges", "--numstat", "--format=%x1e%H%x1f%an%x1f%at%x1f%ae"}
	if !sinceTime.IsZero() {
		logArgs = append(logArgs, "--since="+sinceTime.Format(time.RFC3339))
	}
	rawLog, err := runGit(repoRoot, logArgs...)
	if err != nil {
		return nil, fmt.Errorf("git log failed: %w", err)
	}
	parseCommits(rep, rawLog, sinceTime, now, opts.Top, authorFilter)
	if rep.StaleBranches, err = findStaleBranches(repoRoot, now, opts.StaleDays); err != nil {
		return nil, err
	}
	return rep, nil
}

func detectBranch(repoRoot string) string {
	for _, args := range [][]string{{"rev-parse", "--abbrev-ref", "HEAD"}, {"symbolic-ref", "--short", "HEAD"}} {
		if out, err := runGit(repoRoot, args...); err == nil {
			if b := strings.TrimSpace(out); b != "" {
				return b
			}
		}
	}
	return "HEAD"
}

func parseCommits(rep *Report, raw string, sinceTime, now time.Time, top int, authorFilter string) {
	days := map[string]struct{}{}
	weekCounts := map[string]int{}
	files := map[string]*FileChurn{}
	authors := map[string]*Contributor{}
	var earliest time.Time
	authorNeedle := strings.ToLower(strings.TrimSpace(authorFilter))

	for _, rec := range strings.Split(raw, "\x1e") {
		if rec = strings.TrimSpace(rec); rec == "" {
			continue
		}
		lines := strings.Split(rec, "\n")
		parts := strings.Split(lines[0], "\x1f")
		if len(parts) < 3 {
			continue
		}
		author := strings.TrimSpace(parts[1])
		if author == "" {
			author = "unknown"
		}
		email := ""
		if len(parts) >= 4 {
			email = strings.TrimSpace(parts[3])
		}
		if authorNeedle != "" &&
			!strings.Contains(strings.ToLower(author), authorNeedle) &&
			!strings.Contains(strings.ToLower(email), authorNeedle) {
			continue
		}
		unixSec, err := strconv.ParseInt(strings.TrimSpace(parts[2]), 10, 64)
		if err != nil {
			continue
		}
		ts := time.Unix(unixSec, 0).UTC()
		if earliest.IsZero() || ts.Before(earliest) {
			earliest = ts
		}

		rep.Overview.TotalCommits++
		days[ts.Format("2006-01-02")] = struct{}{}
		weekCounts[mondayUTC(ts).Format("2006-01-02")]++

		c := authors[author]
		if c == nil {
			c = &Contributor{Name: author}
			authors[author] = c
		}
		c.Commits++

		for _, line := range lines[1:] {
			fields := strings.Split(line, "\t")
			if len(fields) < 3 {
				continue
			}
			added, _ := strconv.Atoi(fields[0])
			deleted, _ := strconv.Atoi(fields[1])
			path := strings.TrimSpace(fields[2])
			if path == "" {
				continue
			}
			rep.Overview.LinesAdded += added
			rep.Overview.LinesDeleted += deleted
			c.Added += added
			c.Deleted += deleted

			fc := files[path]
			if fc == nil {
				fc = &FileChurn{Path: path}
				files[path] = fc
			}
			fc.Commits++
			fc.Added += added
			fc.Deleted += deleted
		}
	}

	rep.Overview.ActiveAuthors = len(authors)
	rep.Overview.ActiveDays = len(days)
	rep.Overview.LongestStreak = longestStreak(days)
	rep.Weekly = buildWeeklyBuckets(weekCounts, sinceTime, earliest, now)
	if len(rep.Weekly) > 0 {
		rep.Overview.CommitsPerWeek = math.Round((float64(rep.Overview.TotalCommits)/float64(len(rep.Weekly)))*10) / 10
	}

	hotspots := make([]FileChurn, 0, len(files))
	for _, fc := range files {
		hotspots = append(hotspots, *fc)
	}
	sort.Slice(hotspots, func(i, j int) bool {
		if hotspots[i].Commits != hotspots[j].Commits {
			return hotspots[i].Commits > hotspots[j].Commits
		}
		if ci, cj := hotspots[i].Added+hotspots[i].Deleted, hotspots[j].Added+hotspots[j].Deleted; ci != cj {
			return ci > cj
		}
		return hotspots[i].Path < hotspots[j].Path
	})
	if len(hotspots) > top {
		hotspots = hotspots[:top]
	}
	rep.Hotspots = hotspots

	contribs := make([]Contributor, 0, len(authors))
	for _, a := range authors {
		if rep.Overview.TotalCommits > 0 {
			a.SharePct = math.Round((float64(a.Commits)*1000)/float64(rep.Overview.TotalCommits)) / 10
		}
		contribs = append(contribs, *a)
	}
	sort.Slice(contribs, func(i, j int) bool {
		if contribs[i].Commits != contribs[j].Commits {
			return contribs[i].Commits > contribs[j].Commits
		}
		return contribs[i].Name < contribs[j].Name
	})
	rep.BusFactor = computeBusFactor(contribs, rep.Overview.TotalCommits)
	if len(contribs) > top {
		contribs = contribs[:top]
	}
	rep.Contributors = contribs
}

func mondayUTC(t time.Time) time.Time {
	t = t.UTC()
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(wd - 1))
}

func buildWeeklyBuckets(counts map[string]int, sinceTime, earliest, now time.Time) []WeekBucket {
	end := mondayUTC(now)
	var start time.Time
	switch {
	case !sinceTime.IsZero():
		start = mondayUTC(sinceTime)
	case !earliest.IsZero():
		start = mondayUTC(earliest)
	default:
		return []WeekBucket{}
	}
	if maxStart := end.AddDate(0, 0, -25*7); start.Before(maxStart) {
		start = maxStart
	}
	var buckets []WeekBucket
	for cur := start; !cur.After(end); cur = cur.AddDate(0, 0, 7) {
		key := cur.Format("2006-01-02")
		buckets = append(buckets, WeekBucket{WeekStart: key, Commits: counts[key]})
	}
	return buckets
}

func longestStreak(days map[string]struct{}) int {
	if len(days) == 0 {
		return 0
	}
	sorted := make([]time.Time, 0, len(days))
	for d := range days {
		if t, err := time.Parse("2006-01-02", d); err == nil {
			sorted = append(sorted, t)
		}
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Before(sorted[j]) })
	best, cur := 1, 1
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Sub(sorted[i-1]) == 24*time.Hour {
			if cur++; cur > best {
				best = cur
			}
		} else {
			cur = 1
		}
	}
	return best
}

func computeBusFactor(sorted []Contributor, total int) int {
	if total == 0 || len(sorted) == 0 {
		return 0
	}
	threshold := (total + 1) / 2
	for i, acc := 0, 0; i < len(sorted); i++ {
		if acc += sorted[i].Commits; acc >= threshold {
			return i + 1
		}
	}
	return len(sorted)
}

func findStaleBranches(repoRoot string, now time.Time, staleDays int) ([]StaleBranch, error) {
	out, err := runGit(repoRoot, "for-each-ref", "--format=%(HEAD)%09%(refname:short)%09%(committerdate:unix)", "refs/heads/")
	if err != nil {
		return nil, fmt.Errorf("git for-each-ref failed: %w", err)
	}
	var stale []StaleBranch
	for _, line := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			continue
		}
		unixSec, err := strconv.ParseInt(strings.TrimSpace(fields[2]), 10, 64)
		if err != nil {
			continue
		}
		ts := time.Unix(unixSec, 0).UTC()
		if days := int(now.Sub(ts).Hours() / 24); days >= staleDays {
			stale = append(stale, StaleBranch{
				Name: fields[1], LastCommit: ts.Format("2006-01-02"),
				DaysInactive: days, Current: strings.TrimSpace(fields[0]) == "*",
			})
		}
	}
	sort.Slice(stale, func(i, j int) bool {
		if stale[i].DaysInactive != stale[j].DaysInactive {
			return stale[i].DaysInactive > stale[j].DaysInactive
		}
		return stale[i].Name < stale[j].Name
	})
	return stale, nil
}
