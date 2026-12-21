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

Set the directory up with `chantier init`. It needs `git`, since the directory
is a repository of its own:

```console
$ chantier init
created /Users/you/.chantier
created /Users/you/.chantier/.git
created /Users/you/.chantier/.gitignore
created /Users/you/.chantier/AGENTS.md
created /Users/you/.chantier/CLAUDE.md
created /Users/you/.chantier/.agents/skills
created /Users/you/.chantier/.claude/skills
created /Users/you/.chantier/chantier.toml
wrote /Users/you/.chantier/.claude/settings.json
wrote /Users/you/.chantier/.codex/config.toml
wrote /Users/you/.chantier/.agents/hooks.json
```

It then says what to approve in each harness: trusting the directory and, for
Codex, chantier's session hook. After that, start a session there:

```bash
cd ~/.chantier && claude
```

`chantier init` only adds what is missing and never changes a file of yours, so
you can run it again, or in a directory you started by hand. It never commits:
that is up to you.

Set `CHANTIER_HOME` to an absolute path to keep the directory somewhere other
than `~/.chantier`, or pass `--dir <path>` for one run. `chantier` alone prints
where it is.

### Configure it

- `AGENTS.md` holds the instructions every session there gets. Lines for Claude
  Code alone go in `CLAUDE.md`, after its `@AGENTS.md`.
- Skills go in `.agents/skills/<name>/SKILL.md`.
- `chantier.toml` declares the MCP servers, and any settings of your own, once
  for every harness:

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
