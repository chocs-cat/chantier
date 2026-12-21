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

### Configure it

There is no command to set the directory up yet, so create it by hand (`git
init ~/.chantier`: Codex and Antigravity look for the repository) and write a
`chantier.toml` in it. The file declares the MCP servers, and any settings of
your own, once for every harness:

```toml
spec = 1

[harnesses]
# Leave out the ones you don't use; all three when the list is missing.
enabled = ["claude-code", "codex", "antigravity"]

# A server that runs a command. GITHUB_TOKEN is read from your environment.
[mcp.servers.github]
command = "github-mcp-server"
args = ["stdio"]
env = { GITHUB_PERSONAL_ACCESS_TOKEN = { env = "GITHUB_TOKEN" } }

# A server at a URL, for some of the harnesses.
[mcp.servers.figma]
url = "https://mcp.figma.com/mcp"
bearer = { env = "FIGMA_TOKEN" }
only = ["claude-code", "codex"]

# Your own Claude Code settings. Codex's go in [harnesses.codex.config].
[harnesses.claude-code.settings]
permissions = { allow = ["Bash(git status:*)"] }
```

Never put a secret in the file: refer to an environment variable with
`{ env = "NAME" }`. The [spec](docs/spec.md#chantiertoml) describes every
setting.

### Render it

`chantier render` writes each harness's own files from `chantier.toml`:

```console
$ chantier render
wrote /Users/you/.chantier/.claude/settings.json
wrote /Users/you/.chantier/.mcp.json
wrote /Users/you/.chantier/.codex/config.toml
wrote /Users/you/.chantier/.agents/hooks.json
wrote /Users/you/.chantier/.agents/mcp_config.json
```

Run it again after each change to `chantier.toml`; it also removes the files
no longer needed. Change `chantier.toml`, not the rendered files: when you have
edited one, or already had a file of your own in its place, `chantier render`
names it and changes nothing. Move what you want to keep to `chantier.toml`,
then run `chantier render --force`. It replaces those files, after copying each
to `~/.local/state/chantier/backups/`, and prints where the copy is.

The rendered files also add a hook that records the sessions you start in the
directory. Set `record = false` in a `[sessions]` table to leave it out. The
hook, and some servers that need a secret, run `chantier`, so it must be on the
`PATH` your harness starts with.

`chantier --version` prints the version, such as `chantier 0.2.0`.

## Development

`make check` runs golangci-lint (with gofumpt and goimports) and the tests,
as CI does; `make fmt` formats the code.

## License

MIT; see [LICENSE](LICENSE).
