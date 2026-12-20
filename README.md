<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.svg">
  <img alt="chantier" src="docs/logo-light.svg" height="64">
</picture>

A predictable home directory, `~/.chantier`, for AI agent sessions that don't
belong to any one project. Agent harnesses such as Claude Code and Codex tie a
session's instructions, tools and history to the directory it starts in;
chantier gives the sessions with no obvious place to start a directory of
their own, configured with the instructions, skills, plugins and MCP servers
they should have. It is a short [spec](docs/spec.md), a TUI to configure the
directory, and in time an agent plugin that follows the spec.

## Install

Needs Go 1.26 or later:

```bash
go install github.com/chocs-cat/chantier/cmd/chantier@latest
```

## Usage

The chantier directory is `~/.chantier`. Set `CHANTIER_HOME` to an absolute
path to move it, or pass `--dir <path>` for one run. For now `chantier`
prints where the directory is:

```console
$ chantier
/Users/you/.chantier
$ CHANTIER_HOME=/srv/chantier chantier
/srv/chantier
```

`chantier --version` prints the version, such as `chantier 0.2.0`.

## Development

`make check` runs golangci-lint (with gofumpt and goimports) and the tests,
as CI does; `make fmt` formats the code.

## License

MIT; see [LICENSE](LICENSE).
