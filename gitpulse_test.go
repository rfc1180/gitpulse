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
