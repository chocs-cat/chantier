# chantier

Instructions for coding agents. Codex reads this file; Claude Code reads it
through `CLAUDE.md`'s `@AGENTS.md` import.

chantier gives AI agent sessions that belong to no one project a predictable
directory to start in, `~/.chantier`, which supplies the instructions, skills,
plugins and MCP servers configured for such sessions. The repo holds the spec
(`docs/spec.md`), a Go TUI (Bubble Tea) that configures the directory, and
later an agent plugin that follows the spec. README.md covers usage.

## Commands

- `make check`: everything CI checks. Run it before every push.
- `make fmt`: format with gofumpt and goimports.
- `go test -race ./internal/home`: one package, for the loop while working.

## Workflow

- One branch and pull request per change. Don't commit to `master` directly.
- CI must pass before a merge; don't bypass a failing required check (no
  `gh pr merge --admin`).
- CI runs `make check` on Linux with Go 1.26 and 1.27; change the matrix in
  `[repokit.ci]` in `.agents/repokit.toml`, and keep it small: a job needs a
  reason there.
- Keep README.md and `docs/spec.md` in step with any behavior change, in the
  same pull request.

## Conventions

- The spec leads: a behavior the TUI or the plugin adds is written into
  `docs/spec.md` first, so other tools can implement chantier from it alone.
- `go.mod`'s `go` line is the oldest supported Go version (1.26). Don't use
  language or library features newer than it.
- golangci-lint is pinned as a `go.mod` tool; run it with `go tool
  golangci-lint`, not a globally installed copy.
- `.agents/skills/` holds skills for developing chantier. The agent plugin
  chantier ships is product code and goes in a folder of its own.

## Releases

Releases are automated with release-please, from Conventional Commits. To
cut one, use repokit's release skill (`repokit:release`): it reviews the
release pull request against its commits, merges it on the maintainer's
go-ahead, and verifies what that publishes.

- **Conventional Commits** for commit messages and pull request titles (CI
  checks titles): `feat:`, `fix:`, `perf:`, `docs:`, `refactor:`, `test:`,
  `ci:`, `build:`, `chore:`, with a scope where useful (`fix(tui): …`). The
  type decides the version bump and the changelog entry, so choose it for the
  user-visible effect: `feat` → minor, `fix` and `perf` → patch, `feat!` or a
  `BREAKING CHANGE:` footer → major (minor while below 1.0). The other types
  release nothing on their own. Pull requests are squash-merged, so the title
  is the commit release-please reads.
- Don't edit versions or `CHANGELOG.md`; release-please owns them. It keeps a
  release pull request open, and merging it tags `vX.Y.Z` and creates the
  GitHub release, then GoReleaser (`.goreleaser.yaml`) attaches darwin and
  linux binaries to it. That merge is the maintainer's call.
- To force a version, add a `Release-As: X.Y.Z` footer to a commit. To fix the
  type or wording of an already-merged pull request, add a
  `BEGIN_COMMIT_OVERRIDE` … `END_COMMIT_OVERRIDE` block with the corrected
  message to its body before the release pull request merges.
- Never move or delete a pushed release tag. A bad release is fixed forward.

## Roadmap: GitHub Issues

The roadmap is the issue list on `chocs-cat/chantier`. Keep it current:

- **File ideas as issues, don't just mention them.** When you or the user
  come up with a feature, a follow-up, a bug, or a loose end you won't handle
  now, create an issue without asking first. Unplanned thoughts get the
  `idea` label; add an area label (`spec`, `tui`, `plugin`, `docs`,
  `release`) and a type label (`bug`, `enhancement`, `question`) where one
  fits.
- Before starting work, look for an existing issue and reference it. Close
  issues from the pull request that resolves them (`Fixes #12` in its body).
- Comment on an issue when you learn something that matters to whoever picks
  it up next.
