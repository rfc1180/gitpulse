package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const version = "0.2.0"

const usageText = `gitpulse — instant terminal analytics for local git repositories

Usage:
  gitpulse [path] [flags]

Flags:
  --since string       Time window: e.g. 90d, 12w, 6m, 1y, YYYY-MM-DD, or all (default "90d")
  --author string      Filter commits by author name or email substring (case-insensitive)
  --top int            Max churn hotspots and contributors to display (default 10)
  --stale-days int     Mark local branches inactive for N+ days as stale (default 30)
  --format string      Output format: text, json, or md (default "text")
  --json               Output structured JSON report (shorthand for --format json)
  --no-color           Disable ANSI colors (also respects NO_COLOR)
  --version            Print version and exit
  -h, --help           Show this help
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gitpulse", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usageText) }

	since := fs.String("since", "90d", "")
	author := fs.String("author", "", "")
	top := fs.Int("top", 10, "")
	staleDays := fs.Int("stale-days", 30, "")
	format := fs.String("format", "text", "")
	asJSON := fs.Bool("json", false, "")
	noColor := fs.Bool("no-color", false, "")
	showVersion := fs.Bool("version", false, "")

	reordered := reorderArgs(args, map[string]bool{
		"--since": true, "-since": true,
		"--author": true, "-author": true,
		"--top": true, "-top": true,
		"--stale-days": true, "-stale-days": true,
		"--format": true, "-format": true,
	})
	if err := fs.Parse(reordered); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Fprintf(stdout, "gitpulse %s\n", version)
		return 0
	}
	if *top <= 0 {
		fmt.Fprintln(stderr, "gitpulse: --top must be greater than 0")
		return 2
	}
	if *staleDays <= 0 {
		fmt.Fprintln(stderr, "gitpulse: --stale-days must be greater than 0")
		return 2
	}

	outFormat, err := resolveFormat(*format, *asJSON)
	if err != nil {
		fmt.Fprintf(stderr, "gitpulse: %v\n", err)
		return 2
	}

	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "gitpulse: expected at most one repository path")
		return 2
	}

	repoPath := "."
	if fs.NArg() == 1 {
		repoPath = fs.Arg(0)
	}

	rep, err := Analyze(Options{
		Path:      repoPath,
		Since:     *since,
		Author:    *author,
		Top:       *top,
		StaleDays: *staleDays,
	})
	if err != nil {
		fmt.Fprintf(stderr, "gitpulse: %v\n", err)
		return 1
	}

	switch outFormat {
	case "json":
		if err := RenderJSON(stdout, rep); err != nil {
			fmt.Fprintf(stderr, "gitpulse: %v\n", err)
			return 1
		}
	case "md":
		RenderMarkdown(stdout, rep, *staleDays)
	default:
		RenderText(stdout, rep, *staleDays, shouldDisableColor(*noColor))
	}
	return 0
}

func resolveFormat(formatFlag string, asJSON bool) (string, error) {
	f := strings.TrimSpace(strings.ToLower(formatFlag))
	if f == "" {
		f = "text"
	}
	if f == "markdown" {
		f = "md"
	}
	if asJSON {
		if f != "text" && f != "json" {
			return "", fmt.Errorf("cannot combine --json with --format %s", formatFlag)
		}
		return "json", nil
	}
	switch f {
	case "text", "json", "md":
		return f, nil
	default:
		return "", fmt.Errorf("unsupported --format %q (use text, json, or md)", formatFlag)
	}
}

func shouldDisableColor(noColorFlag bool) bool {
	if noColorFlag {
		return true
	}
	if os.Getenv("NO_COLOR") != "" {
		return true
	}
	return strings.EqualFold(os.Getenv("TERM"), "dumb")
}

func reorderArgs(args []string, valueFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			if valueFlags[a] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}
