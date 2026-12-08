# Contributing to gitpulse

Thanks for your interest in contributing to `gitpulse`!

## Philosophy

- **Zero external dependencies**: keep `go.mod` dependency-free using only the Go standard library and `git`.
- **Fast and readable**: prefer small, clear functions and crisp terminal/Markdown/JSON output.
- **Deterministic tests**: test against temporary local git repositories created with `t.TempDir()`.

## Development Setup

Requirements:

- Go 1.22+
- `git` on `PATH`

Clone the repository and run checks locally:

```bash
git clone https://github.com/rfc1180/gitpulse.git
cd gitpulse
go vet ./...
go test -race -v ./...
```

Build a local binary:

```bash
go build -o gitpulse .
./gitpulse --version
```

## Making Changes

1. Open an issue first for larger features or breaking CLI changes.
2. Keep pull requests focused and atomic.
3. Add or update unit and CLI tests in `gitpulse_test.go` for any behavior change.
4. Update `README.md` (and `examples/sample-report.md` if Markdown output changes) when adding flags or output fields.
5. Ensure `go vet ./...` and `go test -race -v ./...` pass before submitting your PR.

## Commit Style

Use concise [Conventional Commits](https://www.conventionalcommits.org/) prefixes such as `feat:`, `fix:`, `test:`, `docs:`, or `chore:`.
