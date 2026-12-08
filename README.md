# gitpulse

[![CI](https://github.com/rfc1180/gitpulse/actions/workflows/ci.yml/badge.svg)](https://github.com/rfc1180/gitpulse/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Instant terminal analytics for any local git repository — zero external dependencies, single binary, fast.

```text
gitpulse  acme-api (main · 90d)

Overview
  Commits      148   (11.4/week)
  Authors      5     (bus factor: 2)
  Changes      +6420 -2190
  Active days  47    (longest streak: 9d)

Activity (13 weeks, peak 22)
  ▂▄▃▆▅█▇▄▆▅▃▇▆  2026-09-07 → 2026-11-30

Churn Hotspots
  internal/router/handlers.go     27 commits  +1140 -490
  internal/store/postgres.go      19 commits  +820 -310
  cmd/server/main.go              12 commits  +210 -95
  api/openapi.yaml                11 commits  +430 -180

Contributors (bus factor: 2)
  Alice Rivera     54 commits   36.5%  +2610 -890
  Marcus Chen      41 commits   27.7%  +1840 -620
  Priya Nair       28 commits   18.9%  +1120 -410
  Devon Brooks     16 commits   10.8%  +590 -190
  Samira Patel      9 commits    6.1%  +260 -80

Stale Branches (>= 30d inactive)
  feat/legacy-webhooks     2026-09-14  85d ago
  chore/docker-cleanup     2026-10-21  48d ago
```

## Install

Requires Go 1.22+ and `git` on `PATH`:

```bash
go install github.com/rfc1180/gitpulse@latest
```

Or build from source:

```bash
git clone https://github.com/rfc1180/gitpulse.git
cd gitpulse
go build -o gitpulse .
```

## Usage

```bash
gitpulse [path] [flags]
```

Analyze the current repository with defaults (last 90 days, top 10 hotspots/contributors, 30-day stale threshold):

```bash
gitpulse
```

Analyze another repository with a custom window or JSON output:

```bash
gitpulse /path/to/repo --since 6m --top 15 --stale-days 45
gitpulse --since all --json | jq '.bus_factor'
```

### Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--since` | `90d` | Time window: `<N>d`, `<N>w`, `<N>m`, `<N>y`, `YYYY-MM-DD`, or `all` |
| `--top` | `10` | Maximum number of churn hotspots and contributors to show |
| `--stale-days` | `30` | Local branches with no commits for at least N days |
| `--json` | `false` | Emit structured JSON report to stdout |
| `--no-color` | `false` | Disable ANSI colors (also respects `NO_COLOR`) |
| `--version` | `false` | Print version and exit |
| `-h`, `--help` | `false` | Show usage |

### Metrics

- **Overview**: commit count (excluding merges), weekly pace, active authors, lines added/deleted, active days, and longest daily commit streak.
- **Activity**: weekly commit trend rendered with Unicode sparkline bars (`▁▂▃▄▅▆▇█`).
- **Churn hotspots**: files modified most frequently in the selected window, ranked by commit count and total line churn.
- **Contributors & bus factor**: top authors by commit share and estimated bus factor (minimum number of authors covering at least 50% of commits).
- **Stale branches**: local branches (`refs/heads/*`) with no commits in `--stale-days` or more days.

### Exit Codes

| Code | Meaning |
| --- | --- |
| `0` | Success (or `--help` / `--version`) |
| `1` | Analysis error (not a git repository, git invocation failure, or I/O error) |
| `2` | Invalid CLI flags or arguments |

## Related

- [patchlens](https://github.com/rfc1180/patchlens) — local & Grok-powered git diff reviewer
- [tokencut](https://github.com/rfc1180/tokencut) — codebase LLM token-weight & context budget profiler

## License

MIT — see [LICENSE](LICENSE).
