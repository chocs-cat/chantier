# The chantier spec

Status: draft. Spec version 1.

## The problem

Agent harnesses (Claude Code, Codex, Antigravity and others) tie a session to
the directory it starts in: they load that directory's instructions, skills,
plugins and MCP servers, and they save the session's history under it. Many
sessions belong to no one project: work across several repositories, a side
task that only needs some tools, a question. Started in a random project's
directory, such a session picks up instructions that don't apply and mixes
its history into that project's.

## The idea

A predictable directory for those sessions, `~/.chantier`, that harnesses
treat as a project. It supplies the instructions, context, skills, plugins
and MCP servers to use for sessions with no obvious place to start, and the
user configures what it supplies.

## The directory

The chantier directory is `~/.chantier`, in the user's home directory. A user
starts a session there (`cd ~/.chantier && claude`, or the harness's own way
of opening a folder), and the harness loads it like any project.

It holds two kinds of file:

- **Native files**, in a format each harness that reads them already
  understands. The user, or the TUI on the user's behalf, edits them
  directly, and chantier never rewrites them.
- **Rendered files**, where harnesses read the same thing in different
  formats. The user declares it once in `chantier.toml`, and chantier writes
  each harness's file from that declaration (see [Rendering](#rendering)).

```text
~/.chantier/
├── chantier.toml                 chantier's manifest                  chantier
├── AGENTS.md                     instructions                         native
├── CLAUDE.md                     optional; first line `@AGENTS.md`    native
├── .agents/
│   ├── skills/<name>/SKILL.md    skills                               native
│   ├── rules/*.md                Antigravity rules                    native
│   ├── workflows/*.md            Antigravity workflows                native
│   └── mcp_config.json           Antigravity MCP servers              rendered
├── .claude/
│   ├── skills -> ../.agents/skills                                    native
│   ├── settings.json             Claude Code settings and plugins     native
│   ├── agents/*.md               Claude Code subagents                native
│   └── commands/*.md             Claude Code commands                 native
├── .mcp.json                     Claude Code MCP servers              rendered
└── .codex/
    └── config.toml               Codex project config                 rendered
```

Every entry but `chantier.toml` is optional. A file the layout doesn't list
is the user's, and chantier leaves it alone.

### Instructions

`AGENTS.md` holds the instructions for every session started here. Codex and
Antigravity read it, and Claude Code reads it directly when no `CLAUDE.md`
exists in the directory or above it.

chantier doesn't create a `CLAUDE.md`. A user who wants lines for Claude Code
alone adds one whose first line is `@AGENTS.md`, so Claude Code still reads
the shared instructions. Instructions for one harness otherwise go where that
harness reads them: Antigravity's `.agents/rules/`, for example.

### Skills

Skills live in `.agents/skills/<name>/SKILL.md`, which Codex and Antigravity
read. `.claude/skills` is a relative symlink to `../.agents/skills`, so
Claude Code reads the same skills. chantier creates the symlink when it
creates the directory, and puts it back if it is missing.

### Harness settings and plugins

Settings that only one harness has stay in that harness's own file, written
natively: Claude Code's permissions, hooks and enabled plugins in
`.claude/settings.json`, and its subagents and commands in `.claude/agents/`
and `.claude/commands/`. The exception is Codex's `.codex/config.toml`,
which is rendered because it also holds Codex's MCP servers; its other keys
come from `[harnesses.codex.config]` in `chantier.toml`.

### MCP servers

MCP servers are declared once, in `chantier.toml`, and rendered for each
harness: `.mcp.json` for Claude Code, `[mcp_servers]` in
`.codex/config.toml` for Codex, and `.agents/mcp_config.json` for
Antigravity.

## chantier.toml

The manifest. Only chantier reads it.

```toml
# The spec version this directory follows.
spec = 1

# The harnesses chantier renders files for: claude-code, codex, antigravity.
harnesses = ["claude-code", "codex", "antigravity"]

# One table per MCP server. A server runs a command (stdio) or is reached at
# a URL, never both.
[mcp.servers.github]
command = "github-mcp-server"
args = ["stdio"]
env = { GITHUB_TOOLSETS = "repos,issues" }

[mcp.servers.docs]
url = "https://example.com/mcp"
# Only for these harnesses; every harness in `harnesses` when left out.
only = ["claude-code"]

# Keys written as they are into .codex/config.toml, beside its mcp_servers.
[harnesses.codex.config]
model_reasoning_effort = "high"
```

- `spec` is required. A chantier that doesn't know the version refuses to
  render rather than guess.
- `harnesses` defaults to every harness chantier supports.
- A server's name is the key every harness sees it under.

## Rendering

chantier renders whenever `chantier.toml` changes through the TUI, and on
`chantier render`. For each harness in `harnesses` it writes that harness's
rendered files from the manifest, and records each file it wrote, with a
hash of what it wrote, in the [state directory](#state).

A rendered file belongs to chantier only while it is exactly what chantier
last wrote:

- **No record, but the file exists:** it is the user's. chantier stops,
  says so, and writes nothing over it.
- **Recorded, but changed since:** someone edited it by hand. chantier stops
  and names the file; `chantier render --force` overwrites it.
- **Recorded and unchanged:** chantier rewrites it, or removes it when the
  manifest no longer calls for it (a harness dropped, its last server
  removed).

JSON has no comments, so the record, not a header in the file, is what marks
a file as rendered. A rendered TOML file also starts with a comment naming
`chantier.toml` as the place to change it.

## Trust

Codex and Antigravity load a directory's project config, MCP servers
included, only once the user trusts the directory, and Claude Code asks
before it works in a new folder. The user trusts `~/.chantier` once in each
harness, and the TUI says so after the first render.

## State

chantier keeps its own state outside the chantier directory, so agents
working there never see or load it: in `$XDG_STATE_HOME/chantier`, or
`~/.local/state/chantier` when `XDG_STATE_HOME` is unset, on macOS too. The
render record is `render.json` there. Session history and session ids, if
chantier tracks them, go there as well.

## Reserved names

Besides `chantier.toml`, chantier reserves a `sites/` directory in the
chantier directory, for named chantier directories in a later version (a
`research` one and an `infra` one, each with its own tools). Don't use the
name for anything else.

## Still to decide

- How secrets (API keys, tokens) reach MCP servers without being written
  into `chantier.toml` or the rendered files.
- Whether `CHANTIER_HOME` can move the chantier directory.
- How the TUI configures the directory.
- Whether chantier tracks session history or session ids.
