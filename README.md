<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.svg">
  <img alt="chantier" src="docs/logo-light.svg" height="64">
</picture>

A predictable home directory, `~/.chantier`, for AI agent sessions that don't
belong to any one project. Agent harnesses such as Claude Code and Codex tie a
session's instructions, tools and history to the directory it starts in;
chantier gives the sessions with no obvious place to start a directory of
their own, configured with the instructions, skills, plugins and MCP servers
they should have. It is a short [spec](docs/spec.md), a command that sets the
directory up, checks it, lists and resumes its sessions, and keeps notes to pick
up there later, a TUI that creates, edits and deletes its skills, opens and
deletes its notes, starts sessions from them and opens its instructions, and an
agent plugin that takes notes for it from a session in any other directory.

## Install

Needs Go 1.26 or later:

```bash
go install github.com/chocs-cat/chantier/cmd/chantier@latest
```

That puts `chantier` in `~/go/bin`, unless `GOBIN` or `GOPATH` says otherwise.
The folder must be on the `PATH` your harnesses start with, since the files
chantier writes for them call it by name.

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
Codex, chantier's session hook. Turn off the harnesses you don't use in
`chantier.toml` (see [Configure it](#configure-it)) and run `chantier render`,
then start your first session there and accept the question about trusting the
folder:

```bash
cd ~/.chantier && claude
```

If something doesn't work, `chantier doctor` says what and how to fix it (see
[Check it](#check-it)).

`chantier init` only adds what is missing and never changes a file of yours, so
you can run it again, or in a directory you started by hand. It never commits:
that is up to you.

Set `CHANTIER_HOME` to an absolute path to keep the directory somewhere other
than `~/.chantier`, or pass `--dir <path>` for one run.

### Open it

`chantier` alone, in a terminal, opens a TUI with two tabs. One lists the skills
in the directory, each with its description or with what is wrong with its
`SKILL.md`. The other lists your [notes](#keep-a-note), newest first, each with
its subject, when you added it and the directory you were in. When there is no
directory yet, `chantier` offers to create it, as `chantier init` does. When a
harness lacks chantier's plugin, it offers to install that too (see [Take a note
from any session](#take-a-note-from-any-session)).

| Key | What it does |
|---|---|
| `Tab` | Goes to the other tab |
| `↑` `↓` | Selects a skill or a note |
| `Enter` | Opens the selected skill's `SKILL.md`, or the selected note |
| `n` | Creates a skill, in the skills tab |
| `s` | Starts a session from the selected note, in the harness you choose |
| `d` | Deletes the selected skill or note, once you confirm |
| `a` | Opens `AGENTS.md` |
| `c` | Opens `CLAUDE.md` |
| `/` | Finds a skill by its name, or a note by its subject |
| `?` | Shows every key |
| `q` | Quits |

Files open in your editor: `$VISUAL`, then `$EDITOR`, then `vi`. Either variable
can have arguments, such as `code --wait`. If `AGENTS.md` or `CLAUDE.md` is
missing, quit: `chantier` then prints the command that creates it.

A new skill needs a name, of up to 64 lowercase letters, digits and hyphens, and
a description, of up to 1024 characters. Its `SKILL.md` then opens in your editor
for you to write the instructions.

A session started with `s` runs in the chantier directory, and its first message
asks the agent to read the note and carry on from there. You can choose any
harness enabled in `chantier.toml` whose command is on your `PATH`. When you
leave the session you are back in the list, with the note still there: delete it
once you are done with it.

A deleted skill or note moves to a new folder in
`~/.local/state/chantier/backups/`, and `chantier` prints its path when you quit.
To get it back, move the skill's folder to `.agents/skills/` again, or the note's
file to `notes/`. When it is a symbolic link, only the link is removed. chantier
never empties `backups/`, so clear it yourself when you want to.

In a script, where its input or output isn't a terminal, `chantier` prints the
directory's path instead, whether or not the directory exists:

```bash
cd "$(chantier)"
```

### Configure it

`chantier` opens `AGENTS.md`, `CLAUDE.md`, your skills and your notes in your
editor, and creates and deletes skills (see [Open it](#open-it)); edit `chantier.toml`
yourself.

- `AGENTS.md` holds the instructions every session there gets. Lines for Claude
  Code alone go in `CLAUDE.md`, after its `@AGENTS.md`.
- Skills go in `.agents/skills/<name>/SKILL.md`, with a `name` and a
  `description` in the front matter. Press `n` in the TUI to create one.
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
setting. A chantier that doesn't know a setting refuses the whole file, so on a
machine with an older one, 0.6 or earlier, leave out the `[plugin]` table that
turns off [the plugin's offer](#take-a-note-from-any-session).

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

### Check it

`chantier doctor` checks the directory, the rendered files, that `chantier` is
on the `PATH`, that the variables your servers need are set, and that each
harness trusts the directory:

```console
$ chantier doctor
problem: GITHUB_TOKEN isn't set in the environment of this shell, and the MCP server github needs it: set it in the environment that your harnesses start with
problem: Claude Code doesn't trust the directory yet: run `cd '/Users/you/.chantier' && claude` and accept the question about trusting the folder
note: chantier can't tell whether you approved the servers in .mcp.json in Claude Code, which asks before it first uses them: type /mcp there
2 problems to fix in /Users/you/.chantier
```

A problem needs fixing, and makes the command exit with status 1. A note is
something chantier can't tell, or that needs no fixing. `chantier doctor`
changes nothing itself, and never prints a variable's value.

### Find a session and resume it

`chantier sessions` lists the sessions you started in the directory, in any
harness, newest first. Each is shown with its title, or with the start of your
first message when it has none:

```console
$ chantier sessions
2026-12-21 10:04  claude-code  6f0c2a4e-3b1d-4c57-9a68-0d2f7be51c93  Compare the two billing services
2026-12-20 16:31  codex        019b3c5d-7e21-7f40-8a96-5c1e0f2d7b34  which of my repos still use Go 1.24?
2 sessions are gone, with the transcript deleted: `chantier sessions --all` includes them
```

Harnesses delete old transcripts, and those sessions are left out unless you
pass `--all`, which marks them `(gone)`. `--json` prints the list for scripts,
with the fields the [spec](docs/spec.md#listing-sessions) describes. Titles and
messages come from Claude Code's and Codex's own files; for Antigravity, whose
format isn't documented, only the time and the id are shown.

`chantier sessions resume` reopens one of them in the harness it belongs to,
from whatever directory you are in. Give it the id, or enough of its start to
match only one session:

```bash
chantier sessions resume 6f0c
```

When several sessions match, it lists them and starts nothing.

### Keep a note

`chantier notes add` keeps a note to pick up later in the chantier directory. Run
it from any directory, with the note on standard input:

```console
$ echo "The retry in sync.go hides the first error." | chantier notes add --subject "Fix the sync retry"
/Users/you/.chantier/notes/2026-12-29-fix-the-sync-retry.md
```

Each note is a Markdown file in `notes/`, with the subject, the time and the
directory you were in at its top. Run by an agent in Claude Code, Codex or
Antigravity, the command also records the session. Sessions you start in the
chantier directory can read the notes. `chantier` lists them in its notes tab,
where you can open them, start a session from one with `s`, and delete them (see
[Open it](#open-it)). You can also edit or delete them with any other tool, or
write one by hand, as any `.md` file in `notes/`: without a subject at its top,
it goes by its file's name.

git doesn't ignore `notes/`. If you push the chantier directory somewhere, the
notes you commit go with it, so mind what they say about private work, and never
put a secret in one.

### Take a note from any session

chantier comes with a plugin for Claude Code, Codex and Antigravity, so that you
can ask for a note in any session, in any directory. When you open `chantier` and
a harness lacks it, the TUI asks whether to install it there: `i` installs it,
`m` leaves it for the next time, and `x` stops the question for good, by adding
this to `chantier.toml`:

```toml
[plugin]
offer = false
```

Or install it yourself:

```console
$ chantier plugin install
Claude Code: installed 0.7.0
Codex: installed 0.7.0
Sessions you start from now on have it.
```

Then type `/chantier:note` in Claude Code or `$chantier:note` in Codex, with a
subject and what to note if you like, or ask for a note in your own words. The
agent writes it from the session, shows it to you, and saves it in the chantier
directory once you confirm, with `chantier notes add`. `chantier` must be on the
`PATH` your harness starts with. In Codex's sandbox, the agent asks for your
approval to write outside the project.

The plugin goes into each harness enabled in `chantier.toml` whose command is on
your `PATH`, or into every one it finds there when you have no chantier directory
yet. Name the harnesses to choose others: `chantier plugin install codex`. Run
again, it replaces the version that is there, turns the plugin on if you had
turned it off, and takes the place of one from another marketplace named
`chantier`. The plugin's files are in `~/.local/share/chantier/plugin/`.

After you upgrade chantier, the next `chantier` you open brings the plugin up to
date by itself, in the harnesses enabled in `chantier.toml`. It leaves alone a
newer one, one you turned off and one from elsewhere, and a chantier built from a
checkout updates nothing: run `chantier plugin install` for those.

`chantier plugin` says where the plugin is installed, and changes nothing:

```console
$ chantier plugin
Claude Code: installed, version 0.7.0
Codex: installed, version 0.7.0, turned off
Antigravity: `agy` isn't on the PATH
```

It exits with status 1 when a harness that is there can't say, or can't load the
plugin it has. To remove the plugin, use the harness's own command, such as
`claude plugin uninstall chantier@chantier`.

`chantier --version` prints the version, such as `chantier 0.2.0`.

## Development

`make check` runs golangci-lint (with gofumpt and goimports) and the tests,
as CI does; `make fmt` formats the code.

## License

MIT; see [LICENSE](LICENSE).
