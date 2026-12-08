package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

var sparkBlocks = []rune("▁▂▃▄▅▆▇█")

type palette struct {
	bold, dim, cyan, green, red, yellow, reset string
}

func makePalette(noColor bool) palette {
	if noColor {
		return palette{}
	}
	return palette{
		bold: "\033[1m", dim: "\033[2m", cyan: "\033[36m",
		green: "\033[32m", red: "\033[31m", yellow: "\033[33m", reset: "\033[0m",
	}
}

func Sparkline(values []int) string {
	if len(values) == 0 {
		return ""
	}
	maxVal := 0
	for _, v := range values {
		if v > maxVal {
			maxVal = v
		}
	}
	var b strings.Builder
	for _, v := range values {
		if v <= 0 || maxVal == 0 {
			b.WriteRune(sparkBlocks[0])
			continue
		}
		idx := (v * (len(sparkBlocks) - 1)) / maxVal
		if idx == 0 {
			idx = 1
		}
		b.WriteRune(sparkBlocks[idx])
	}
	return b.String()
}

func RenderJSON(w io.Writer, rep *Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

func RenderText(w io.Writer, rep *Report, staleDays int, noColor bool) {
	p, ov := makePalette(noColor), rep.Overview

	meta := fmt.Sprintf("%s · %s", rep.Branch, rep.Window)
	if rep.AuthorFilter != "" {
		meta += fmt.Sprintf(" · author: %s", rep.AuthorFilter)
	}
	fmt.Fprintf(w, "%sgitpulse%s  %s%s%s %s(%s)%s\n\n",
		p.bold+p.cyan, p.reset, p.bold, rep.Repo, p.reset, p.dim, meta, p.reset)

	fmt.Fprintf(w, "%sOverview%s\n", p.bold, p.reset)
	fmt.Fprintf(w, "  Commits      %s%d%s   %s(%.1f/week)%s\n", p.bold, ov.TotalCommits, p.reset, p.dim, ov.CommitsPerWeek, p.reset)
	fmt.Fprintf(w, "  Authors      %s%d%s   %s(bus factor: %d)%s\n", p.bold, ov.ActiveAuthors, p.reset, p.dim, rep.BusFactor, p.reset)
	fmt.Fprintf(w, "  Changes      %s+%d%s %s-%d%s\n", p.green, ov.LinesAdded, p.reset, p.red, ov.LinesDeleted, p.reset)
	fmt.Fprintf(w, "  Active days  %s%d%s   %s(longest streak: %dd)%s\n", p.bold, ov.ActiveDays, p.reset, p.dim, ov.LongestStreak, p.reset)

	if len(rep.Weekly) > 0 {
		vals, peak := make([]int, len(rep.Weekly)), 0
		for i, b := range rep.Weekly {
			vals[i] = b.Commits
			if b.Commits > peak {
				peak = b.Commits
			}
		}
		fmt.Fprintf(w, "\n%sActivity%s %s(%d weeks, peak %d)%s\n", p.bold, p.reset, p.dim, len(rep.Weekly), peak, p.reset)
		fmt.Fprintf(w, "  %s%s%s  %s%s → %s%s\n", p.cyan, Sparkline(vals), p.reset, p.dim, rep.Weekly[0].WeekStart, rep.Weekly[len(rep.Weekly)-1].WeekStart, p.reset)
	}

	fmt.Fprintf(w, "\n%sChurn Hotspots%s\n", p.bold, p.reset)
	if len(rep.Hotspots) == 0 {
		fmt.Fprintf(w, "  %snone%s\n", p.dim, p.reset)
	} else {
		wCol := colWidth(len(rep.Hotspots), 48, func(i int) int { return len(rep.Hotspots[i].Path) })
		for _, h := range rep.Hotspots {
			fmt.Fprintf(w, "  %-*s  %3d %-7s  %s+%d%s %s-%d%s\n",
				wCol, truncate(h.Path, wCol, true), h.Commits, plural(h.Commits, "commit"),
				p.green, h.Added, p.reset, p.red, h.Deleted, p.reset)
		}
	}

	fmt.Fprintf(w, "\n%sContributors%s %s(bus factor: %d)%s\n", p.bold, p.reset, p.dim, rep.BusFactor, p.reset)
	if len(rep.Contributors) == 0 {
		fmt.Fprintf(w, "  %snone%s\n", p.dim, p.reset)
	} else {
		wCol := colWidth(len(rep.Contributors), 28, func(i int) int { return len(rep.Contributors[i].Name) })
		for _, c := range rep.Contributors {
			fmt.Fprintf(w, "  %-*s  %3d %-7s  %5.1f%%  %s+%d%s %s-%d%s\n",
				wCol, truncate(c.Name, wCol, false), c.Commits, plural(c.Commits, "commit"), c.SharePct,
				p.green, c.Added, p.reset, p.red, c.Deleted, p.reset)
		}
	}

	fmt.Fprintf(w, "\n%sStale Branches%s %s(>= %dd inactive)%s\n", p.bold, p.reset, p.dim, staleDays, p.reset)
	if len(rep.StaleBranches) == 0 {
		fmt.Fprintf(w, "  %snone%s\n", p.dim, p.reset)
	} else {
		wCol := colWidth(len(rep.StaleBranches), 36, func(i int) int { return len(rep.StaleBranches[i].Name) })
		for _, sb := range rep.StaleBranches {
			mark := " "
			if sb.Current {
				mark = "*"
			}
			fmt.Fprintf(w, "  %s%-*s%s %s  %s  %s%dd ago%s\n",
				p.yellow, wCol, truncate(sb.Name, wCol, false), p.reset, mark, sb.LastCommit, p.dim, sb.DaysInactive, p.reset)
		}
	}
}

func RenderMarkdown(w io.Writer, rep *Report, staleDays int) {
	ov := rep.Overview

	fmt.Fprintf(w, "# gitpulse: %s\n\n", escapeMD(rep.Repo))
	meta := fmt.Sprintf("Branch: `%s` · Window: `%s`", escapeMD(rep.Branch), escapeMD(rep.Window))
	if rep.AuthorFilter != "" {
		meta += fmt.Sprintf(" · Author: `%s`", escapeMD(rep.AuthorFilter))
	}
	fmt.Fprintf(w, "> %s\n\n", meta)

	fmt.Fprintln(w, "## Overview")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Metric | Value |")
	fmt.Fprintln(w, "| --- | --- |")
	fmt.Fprintf(w, "| Commits | **%d** (%.1f/week) |\n", ov.TotalCommits, ov.CommitsPerWeek)
	fmt.Fprintf(w, "| Active authors | **%d** (bus factor: %d) |\n", ov.ActiveAuthors, rep.BusFactor)
	fmt.Fprintf(w, "| Line changes | `+%d` / `-%d` |\n", ov.LinesAdded, ov.LinesDeleted)
	fmt.Fprintf(w, "| Active days | **%d** (longest streak: %dd) |\n", ov.ActiveDays, ov.LongestStreak)

	if len(rep.Weekly) > 0 {
		vals, peak := make([]int, len(rep.Weekly)), 0
		for i, b := range rep.Weekly {
			vals[i] = b.Commits
			if b.Commits > peak {
				peak = b.Commits
			}
		}
		fmt.Fprintf(w, "\n## Activity\n\n`%s` (%d weeks, peak %d, %s → %s)\n",
			Sparkline(vals), len(rep.Weekly), peak, rep.Weekly[0].WeekStart, rep.Weekly[len(rep.Weekly)-1].WeekStart)
	}

	fmt.Fprintln(w, "\n## Churn Hotspots")
	fmt.Fprintln(w)
	if len(rep.Hotspots) == 0 {
		fmt.Fprintln(w, "_None._")
	} else {
		fmt.Fprintln(w, "| File | Commits | Added | Deleted |")
		fmt.Fprintln(w, "| --- | ---: | ---: | ---: |")
		for _, h := range rep.Hotspots {
			fmt.Fprintf(w, "| `%s` | %d | +%d | -%d |\n", escapeMD(h.Path), h.Commits, h.Added, h.Deleted)
		}
	}

	fmt.Fprintf(w, "\n## Contributors (bus factor: %d)\n\n", rep.BusFactor)
	if len(rep.Contributors) == 0 {
		fmt.Fprintln(w, "_None._")
	} else {
		fmt.Fprintln(w, "| Author | Commits | Share | Added | Deleted |")
		fmt.Fprintln(w, "| --- | ---: | ---: | ---: | ---: |")
		for _, c := range rep.Contributors {
			fmt.Fprintf(w, "| %s | %d | %.1f%% | +%d | -%d |\n", escapeMD(c.Name), c.Commits, c.SharePct, c.Added, c.Deleted)
		}
	}

	fmt.Fprintf(w, "\n## Stale Branches (>= %dd inactive)\n\n", staleDays)
	if len(rep.StaleBranches) == 0 {
		fmt.Fprintln(w, "_None._")
	} else {
		fmt.Fprintln(w, "| Branch | Last Commit | Inactive | Current |")
		fmt.Fprintln(w, "| --- | --- | ---: | :---: |")
		for _, sb := range rep.StaleBranches {
			cur := ""
			if sb.Current {
				cur = "*"
			}
			fmt.Fprintf(w, "| `%s` | %s | %dd | %s |\n", escapeMD(sb.Name), sb.LastCommit, sb.DaysInactive, cur)
		}
	}
}

func escapeMD(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "`", "'")
	return s
}

func colWidth(n, limit int, fn func(int) int) int {
	w := 0
	for i := 0; i < n; i++ {
		if l := fn(i); l > w {
			w = l
		}
	}
	if w > limit {
		return limit
	}
	return w
}

func truncate(s string, max int, left bool) string {
	if len(s) <= max || max < 4 {
		return s
	}
	if left {
		return "..." + s[len(s)-(max-3):]
	}
	return s[:max-3] + "..."
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}
