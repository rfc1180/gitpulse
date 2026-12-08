package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gitCmd(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}

func commitFile(t *testing.T, dir, relPath, content, author, email string, when time.Time) {
	t.Helper()
	full := filepath.Join(dir, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
	gitCmd(t, dir, nil, "add", relPath)
	ts := when.UTC().Format(time.RFC3339)
	env := []string{
		"GIT_AUTHOR_NAME=" + author,
		"GIT_AUTHOR_EMAIL=" + email,
		"GIT_AUTHOR_DATE=" + ts,
		"GIT_COMMITTER_NAME=" + author,
		"GIT_COMMITTER_EMAIL=" + email,
		"GIT_COMMITTER_DATE=" + ts,
	}
	gitCmd(t, dir, env, "commit", "-m", "update "+relPath)
}

func setupFixtureRepo(t *testing.T, now time.Time) string {
	t.Helper()
	dir := t.TempDir()
	gitCmd(t, dir, nil, "init", "-b", "main")

	// Stale branch created 45 days ago
	commitFile(t, dir, "legacy.txt", "v1\n", "Charlie", "charlie@example.com", now.AddDate(0, 0, -45))
	gitCmd(t, dir, nil, "checkout", "-b", "old-feature")
	commitFile(t, dir, "legacy.txt", "v1\nv2\n", "Charlie", "charlie@example.com", now.AddDate(0, 0, -40))

	// Back to main with recent commits across 3 consecutive days (streak = 3)
	gitCmd(t, dir, nil, "checkout", "main")
	commitFile(t, dir, "core.go", "package app\nfunc A() {}\n", "Alice", "alice@example.com", now.AddDate(0, 0, -10))
	commitFile(t, dir, "core.go", "package app\nfunc A() {}\nfunc B() {}\n", "Alice", "alice@example.com", now.AddDate(0, 0, -9))
	commitFile(t, dir, "util.go", "package app\nfunc U() {}\n", "Bob", "bob@example.com", now.AddDate(0, 0, -8))
	commitFile(t, dir, "core.go", "package app\nfunc A() {}\nfunc B() {}\nfunc C() {}\n", "Alice", "alice@example.com", now.AddDate(0, 0, -2))
	return dir
}

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	got, err := ParseSince("all", now)
	if err != nil || !got.IsZero() {
		t.Fatalf("all: got (%v, %v), want zero time", got, err)
	}
	got, err = ParseSince("30d", now)
	if err != nil || got.Format("2006-01-02") != "2026-05-16" {
		t.Fatalf("30d: got (%v, %v)", got, err)
	}
	got, err = ParseSince("2w", now)
	if err != nil || got.Format("2006-01-02") != "2026-06-01" {
		t.Fatalf("2w: got (%v, %v)", got, err)
	}
	got, err = ParseSince("2026-01-10", now)
	if err != nil || got.Format("2006-01-02") != "2026-01-10" {
		t.Fatalf("iso date: got (%v, %v)", got, err)
	}
	if _, err := ParseSince("bogus", now); err == nil {
		t.Fatal("expected error for invalid --since")
	}
}

func TestSparkline(t *testing.T) {
	if got := Sparkline(nil); got != "" {
		t.Fatalf("empty sparkline = %q", got)
	}
	got := Sparkline([]int{0, 1, 4, 8})
	runes := []rune(got)
	if len(runes) != 4 || runes[0] != '▁' || runes[3] != '█' {
		t.Fatalf("unexpected sparkline %q", got)
	}
}

func TestAnalyzeFixtureRepo(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	dir := setupFixtureRepo(t, now)

	rep, err := Analyze(Options{
		Path:      dir,
		Since:     "30d",
		Top:       5,
		StaleDays: 30,
		Now:       now,
	})
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	if rep.Branch != "main" {
		t.Errorf("Branch = %q, want main", rep.Branch)
	}
	if rep.Overview.TotalCommits != 4 {
		t.Errorf("TotalCommits = %d, want 4", rep.Overview.TotalCommits)
	}
	if rep.Overview.ActiveAuthors != 2 {
		t.Errorf("ActiveAuthors = %d, want 2", rep.Overview.ActiveAuthors)
	}
	if rep.Overview.ActiveDays != 4 {
		t.Errorf("ActiveDays = %d, want 4", rep.Overview.ActiveDays)
	}
	if rep.Overview.LongestStreak != 3 {
		t.Errorf("LongestStreak = %d, want 3", rep.Overview.LongestStreak)
	}
	if rep.BusFactor != 1 {
		t.Errorf("BusFactor = %d, want 1 (Alice has 3/4 commits)", rep.BusFactor)
	}
	if len(rep.Hotspots) != 2 || rep.Hotspots[0].Path != "core.go" || rep.Hotspots[0].Commits != 3 {
		t.Errorf("unexpected hotspots: %+v", rep.Hotspots)
	}
	if len(rep.Contributors) != 2 || rep.Contributors[0].Name != "Alice" || rep.Contributors[0].SharePct != 75.0 {
		t.Errorf("unexpected contributors: %+v", rep.Contributors)
	}
	if len(rep.StaleBranches) != 1 || rep.StaleBranches[0].Name != "old-feature" {
		t.Errorf("unexpected stale branches: %+v", rep.StaleBranches)
	}
	if len(rep.Weekly) < 4 {
		t.Errorf("expected >= 4 weekly buckets, got %d", len(rep.Weekly))
	}
}

func TestAnalyzeEmptyRepo(t *testing.T) {
	dir := t.TempDir()
	gitCmd(t, dir, nil, "init", "-b", "main")

	rep, err := Analyze(Options{Path: dir, Since: "90d", Top: 10, StaleDays: 30})
	if err != nil {
		t.Fatalf("Analyze empty repo failed: %v", err)
	}
	if rep.Overview.TotalCommits != 0 || rep.BusFactor != 0 {
		t.Errorf("expected zero metrics for empty repo, got %+v", rep.Overview)
	}
}

func TestCLIRunTextAndJSON(t *testing.T) {
	now := time.Now().UTC()
	dir := setupFixtureRepo(t, now)

	// Text mode with positional path before flags
	var out, errBuf bytes.Buffer
	code := run([]string{dir, "--since", "30d", "--no-color"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("text run exit %d: %s", code, errBuf.String())
	}
	text := out.String()
	for _, want := range []string{"gitpulse", "Overview", "Activity", "Churn Hotspots", "core.go", "Contributors", "Alice", "Stale Branches", "old-feature"} {
		if !strings.Contains(text, want) {
			t.Errorf("text output missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "\033[") {
		t.Errorf("--no-color output contained ANSI escape codes")
	}

	// JSON mode
	out.Reset()
	errBuf.Reset()
	code = run([]string{"--json", "--since", "30d", dir}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("json run exit %d: %s", code, errBuf.String())
	}
	var decoded Report
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, out.String())
	}
	if decoded.Overview.TotalCommits != 4 {
		t.Errorf("JSON TotalCommits = %d, want 4", decoded.Overview.TotalCommits)
	}

	// Non-git directory returns exit code 1
	out.Reset()
	errBuf.Reset()
	if code := run([]string{t.TempDir()}, &out, &errBuf); code != 1 {
		t.Errorf("non-git dir exit = %d, want 1", code)
	}

	// Invalid flag returns exit code 2
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--top", "0", dir}, &out, &errBuf); code != 2 {
		t.Errorf("invalid --top exit = %d, want 2", code)
	}
}

func TestAnalyzeAuthorFilter(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	dir := setupFixtureRepo(t, now)

	// Case-insensitive name substring
	rep, err := Analyze(Options{
		Path:      dir,
		Since:     "30d",
		Author:    "ali",
		Top:       5,
		StaleDays: 30,
		Now:       now,
	})
	if err != nil {
		t.Fatalf("Analyze --author ali failed: %v", err)
	}
	if rep.AuthorFilter != "ali" {
		t.Errorf("AuthorFilter = %q, want ali", rep.AuthorFilter)
	}
	if rep.Overview.TotalCommits != 3 || rep.Overview.ActiveAuthors != 1 {
		t.Errorf("unexpected overview for alice: %+v", rep.Overview)
	}
	if len(rep.Hotspots) != 1 || rep.Hotspots[0].Path != "core.go" {
		t.Errorf("unexpected hotspots for alice: %+v", rep.Hotspots)
	}
	if len(rep.Contributors) != 1 || rep.Contributors[0].Name != "Alice" || rep.Contributors[0].SharePct != 100.0 {
		t.Errorf("unexpected contributors for alice: %+v", rep.Contributors)
	}

	// Email substring
	repBob, err := Analyze(Options{
		Path:      dir,
		Since:     "30d",
		Author:    "bob@example.com",
		Top:       5,
		StaleDays: 30,
		Now:       now,
	})
	if err != nil {
		t.Fatalf("Analyze --author email failed: %v", err)
	}
	if repBob.Overview.TotalCommits != 1 || len(repBob.Hotspots) != 1 || repBob.Hotspots[0].Path != "util.go" {
		t.Errorf("unexpected report for bob email: %+v", repBob)
	}

	// Unmatched author
	repNone, err := Analyze(Options{
		Path:      dir,
		Since:     "30d",
		Author:    "nonexistent",
		Top:       5,
		StaleDays: 30,
		Now:       now,
	})
	if err != nil {
		t.Fatalf("Analyze --author nonexistent failed: %v", err)
	}
	if repNone.Overview.TotalCommits != 0 || repNone.Overview.ActiveAuthors != 0 || repNone.BusFactor != 0 {
		t.Errorf("expected zero metrics for unmatched author, got %+v", repNone.Overview)
	}
}

func TestRenderMarkdown(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	dir := setupFixtureRepo(t, now)

	rep, err := Analyze(Options{
		Path:      dir,
		Since:     "30d",
		Author:    "Alice",
		Top:       5,
		StaleDays: 30,
		Now:       now,
	})
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	var buf bytes.Buffer
	RenderMarkdown(&buf, rep, 30)
	md := buf.String()

	for _, want := range []string{
		"# gitpulse:",
		"Branch: `main`",
		"Window: `30d`",
		"Author: `Alice`",
		"## Overview",
		"| Commits | **3**",
		"## Activity",
		"## Churn Hotspots",
		"| `core.go` | 3 |",
		"## Contributors (bus factor: 1)",
		"| Alice | 3 | 100.0% |",
		"## Stale Branches (>= 30d inactive)",
		"| `old-feature` |",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown output missing %q:\n%s", want, md)
		}
	}

	// Empty report renders graceful _None._ placeholders
	emptyRep := &Report{Repo: "empty|repo", Branch: "main", Window: "90d"}
	buf.Reset()
	RenderMarkdown(&buf, emptyRep, 30)
	emptyMD := buf.String()
	if !strings.Contains(emptyMD, "# gitpulse: empty\\|repo") {
		t.Errorf("expected escaped pipe in repo title:\n%s", emptyMD)
	}
	if strings.Count(emptyMD, "_None._") != 3 {
		t.Errorf("expected 3 _None._ sections in empty markdown, got %d:\n%s", strings.Count(emptyMD, "_None._"), emptyMD)
	}
}

func TestCLIRunAuthorFormatAndNoColor(t *testing.T) {
	now := time.Now().UTC()
	dir := setupFixtureRepo(t, now)

	// --format md with --author
	var out, errBuf bytes.Buffer
	code := run([]string{dir, "--since", "30d", "--author", "alice", "--format", "md"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("md run exit %d: %s", code, errBuf.String())
	}
	md := out.String()
	for _, want := range []string{"# gitpulse:", "Author: `alice`", "## Churn Hotspots", "| `core.go` | 3 |", "| Alice | 3 |"} {
		if !strings.Contains(md, want) {
			t.Errorf("md CLI output missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "Bob") {
		t.Errorf("md CLI output should exclude Bob when filtered by alice:\n%s", md)
	}

	// --format markdown alias
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--format", "markdown", "--since", "30d", dir}, &out, &errBuf); code != 0 {
		t.Fatalf("markdown alias exit %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "## Overview") {
		t.Errorf("markdown alias missing Overview section")
	}

	// --format json
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--format", "json", "--author", "bob", "--since", "30d", dir}, &out, &errBuf); code != 0 {
		t.Fatalf("format json exit %d: %s", code, errBuf.String())
	}
	var decoded Report
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	if decoded.AuthorFilter != "bob" || decoded.Overview.TotalCommits != 1 {
		t.Errorf("unexpected filtered JSON report: %+v", decoded)
	}

	// Invalid --format returns exit code 2
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--format", "xml", dir}, &out, &errBuf); code != 2 {
		t.Errorf("invalid --format exit = %d, want 2", code)
	}

	// Conflicting --json and --format md returns exit code 2
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--json", "--format", "md", dir}, &out, &errBuf); code != 2 {
		t.Errorf("conflicting --json --format md exit = %d, want 2", code)
	}

	// NO_COLOR disables ANSI escape codes in text mode
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "xterm-256color")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{dir, "--since", "30d", "--author", "alice"}, &out, &errBuf); code != 0 {
		t.Fatalf("NO_COLOR run exit %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), "\033[") {
		t.Errorf("NO_COLOR=1 output contained ANSI escape codes")
	}
	if !strings.Contains(out.String(), "author: alice") {
		t.Errorf("text output missing author filter header:\n%s", out.String())
	}

	// TERM=dumb disables ANSI escape codes even when NO_COLOR is unset
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{dir, "--since", "30d"}, &out, &errBuf); code != 0 {
		t.Fatalf("TERM=dumb run exit %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), "\033[") {
		t.Errorf("TERM=dumb output contained ANSI escape codes")
	}

	// Color enabled when NO_COLOR is unset and TERM is xterm-256color
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{dir, "--since", "30d"}, &out, &errBuf); code != 0 {
		t.Fatalf("color run exit %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "\033[") {
		t.Errorf("expected ANSI escape codes when NO_COLOR is empty and TERM=xterm-256color")
	}
}
