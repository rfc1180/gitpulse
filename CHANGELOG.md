# Changelog

All notable changes to `gitpulse` are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.2.0] - 2026-12-08

### Added

- `--author <substring>` flag to filter commits by author name or email (case-insensitive).
- `--format <text|json|md>` flag, including GitHub-flavored Markdown report export (`--format md` / `--format markdown`) ready for PRs and standups.
- `author_filter` field in JSON output when `--author` is set.
- `TERM=dumb` detection alongside `NO_COLOR` and `--no-color` for disabling ANSI color output.
- Sample Markdown report in [`examples/sample-report.md`](examples/sample-report.md).
- `CHANGELOG.md`, `CONTRIBUTING.md`, and GitHub issue templates.

### Changed

- `--json` is now a shorthand for `--format json` and returns exit code `2` if combined with a conflicting `--format` value.

## [0.1.0] - 2026-12-08

### Added

- Initial release of `gitpulse` with zero external dependencies.
- Repository overview metrics: total commits, weekly pace, active authors, lines added/deleted, active days, and longest daily streak.
- Weekly commit activity sparklines (`▁▂▃▄▅▆▇█`).
- File churn hotspots, contributor breakdown with bus factor calculation, and stale branch detection.
- Structured JSON output (`--json`), `--since`, `--top`, `--stale-days`, and `--no-color` flags.
- Automated CI and multi-platform GitHub Release workflows.
