package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const version = "0.1.0"

const usageText = `gitpulse — instant terminal analytics for local git repositories

Usage:
  gitpulse [path] [flags]

Flags:
  --since string       Time window: e.g. 90d, 12w, 6m, 1y, YYYY-MM-DD, or all (default "90d")
  --top int            Max churn hotspots and contributors to display (default 10)
  --stale-days int     Mark local branches inactive for N+ days as stale (default 30)
  --json               Output structured JSON report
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
	top := fs.Int("top", 10, "")
	staleDays := fs.Int("stale-days", 30, "")
	asJSON := fs.Bool("json", false, "")
	noColor := fs.Bool("no-color", false, "")
	showVersion := fs.Bool("version", false, "")

	reordered := reorderArgs(args, map[string]bool{
		"--since": true, "-since": true,
		"--top": true, "-top": true,
		"--stale-days": true, "-stale-days": true,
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
		Top:       *top,
		StaleDays: *staleDays,
	})
	if err != nil {
		fmt.Fprintf(stderr, "gitpulse: %v\n", err)
		return 1
	}

	if *asJSON {
		if err := RenderJSON(stdout, rep); err != nil {
			fmt.Fprintf(stderr, "gitpulse: %v\n", err)
			return 1
		}
		return 0
	}

	disableColor := *noColor || os.Getenv("NO_COLOR") != ""
	RenderText(stdout, rep, *staleDays, disableColor)
	return 0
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
