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
user configures what it supplies. chantier also keeps an index of the
sessions started there, across harnesses, so any of them can be found and
resumed, and holds notes taken in sessions anywhere else, to pick up later.

## The directory

The chantier directory is `~/.chantier`, in the user's home directory. The
`CHANTIER_HOME` environment variable moves it: it must be an absolute path,
and an unset or empty `CHANTIER_HOME` means `~/.chantier`. A relative path is
an error (DEC-6). Every chantier tool honors it, and the `--dir <path>` option of the
`chantier` command overrides it; a relative `--dir` is taken from the current
directory. When `--dir` leads to the same directory as an absolute
`CHANTIER_HOME`, or else as `~/.chantier`, chantier uses that path instead of
the one given (DEC-24). So when `~/.chantier` is a symbolic link, `chantier --dir .` run
from the directory it leads to finds the same render record, and renders the
same commands, as `chantier` alone.

A user starts a session there (`cd ~/.chantier && claude`, or the harness's
own way of opening a folder), and the harness loads it like any project.

The directory is a git repository, which `chantier init` creates (DEC-9). Codex finds
a project's root, and records its trust, by the nearest `.git`, and
Antigravity looks for configuration in parent folders up to the repository
root; the repository keeps both inside the chantier directory. It also puts
the user's configuration under version control. chantier never commits:
what to commit, and whether to push it anywhere, is the user's call.

It holds three kinds of file (DEC-2):

- **Native files**, in a format each harness that reads them already
  understands. The user, or the TUI on the user's behalf, edits them
  directly, and chantier never rewrites them.
- **Rendered files**, where harnesses read the same thing in different
  formats, or where chantier adds entries of its own (its hooks). The user
  declares the content once in `chantier.toml`, and chantier writes each
  harness's file from it (see [Rendering](#rendering)). They are git-ignored,
  since `chantier.toml` is their source.
- **Harness-owned files**, which a harness writes itself. chantier leaves
  them alone and git-ignores them.

```text
~/.chantier/
├── .git/
├── .gitignore                    ignores rendered and harness files   native
├── chantier.toml                 chantier's manifest                  chantier
├── AGENTS.md                     instructions                         native
├── CLAUDE.md                     `@AGENTS.md`, then Claude-only lines native
├── notes/*.md                    notes to pick up later               native
├── .agents/
│   ├── skills/<name>/SKILL.md    skills                               native
│   ├── rules/*.md                Antigravity rules                    native
│   ├── workflows/*.md            Antigravity workflows                native
│   ├── mcp_config.json           Antigravity MCP servers              rendered
│   └── hooks.json                Antigravity hooks                    rendered
├── .claude/
│   ├── skills -> ../.agents/skills                                    native
│   ├── settings.json             Claude Code settings and hooks       rendered
│   ├── settings.local.json       Claude Code's own approvals          harness
│   ├── worktrees/                Claude Code's git worktrees          harness
│   ├── agent-memory-local/       Claude Code subagents' memory        harness
│   ├── agents/*.md               Claude Code subagents                native
│   └── commands/*.md             Claude Code commands                 native
├── .mcp.json                     Claude Code MCP servers              rendered
└── .codex/
    └── config.toml               Codex config, MCP servers and hooks  rendered
```

Every entry but `chantier.toml` and the repository is optional. A file the
layout doesn't list is the user's, and chantier leaves it alone.

The `.gitignore` that `chantier init` writes ignores the rendered files, the
harness files above, and `.chantier-*.tmp`, the temporary files that chantier
can leave beside the ones it was writing when it is cut short. It ignores
nothing else (DEC-21).

### Creating it

`chantier init` creates what is missing of the layout: the directory, the
repository, `.gitignore`, `AGENTS.md`, `CLAUDE.md`, `.agents/skills/`, the
`.claude/skills` symlink and `chantier.toml`. Then it renders, by the rules in
[Rendering](#rendering), and says what to trust (see [Trust](#trust)).

- It never changes what exists (DEC-20): anything already in an entry's place,
  a symbolic link that leads nowhere included, stays as it is. When what is
  there keeps the directory from working as described here (a `CLAUDE.md`
  that doesn't import `AGENTS.md`, a `.claude/skills` that leads elsewhere, a
  `.gitignore` that misses a rendered file), `init` says so and goes on.
- A starter file is created whole or not at all, so an `init` that was
  interrupted can be run again.
- The repository is the chantier directory's own, even inside another one.
  Without `git`, `init` stops before it creates anything, unless the directory
  already has its `.git`.
- When `.agents/` or `.claude/` is a symbolic link or isn't a directory,
  `init` stops before it creates anything, as a render would. The chantier
  directory itself may be a link to a directory.
- `init` never forces a render. When files in the way stop it, what `init`
  created stays, and it fails, naming the files, `chantier render --force`,
  and running `init` again after that for what to trust.

A command that chantier tells the user to run includes `--dir` and the
directory, quoted for the shell, unless the directory is `~/.chantier` and the
command would act there without it. So it can be copied as it is, whatever
`--dir` or `CHANTIER_HOME` said. Text written into a file doesn't name the
directory, which can be moved: a command there works in any chantier directory
when it is run from it (DEC-23).

### Instructions

`AGENTS.md` holds the instructions for every session started here. Codex and
Antigravity read it directly.

`CLAUDE.md` starts with the line `@AGENTS.md`, which makes Claude Code read
the same instructions, and holds any lines for Claude Code alone after it.
Claude Code would read `AGENTS.md` without it, but only in recent versions
and only when no `CLAUDE.md` exists in the directory or above it; the import
works either way (DEC-10). Instructions for one other harness go where that harness
reads them: Antigravity's `.agents/rules/`, for example.

### Skills

Skills live in `.agents/skills/<name>/SKILL.md`, which Codex and Antigravity
read. `.claude/skills` is a relative symlink to `../.agents/skills`, so
Claude Code reads the same skills.

### Harness settings

Each harness's settings file is rendered, because chantier adds its session
hook to it (DEC-8) (see [Sessions](#sessions)) and, for Codex, its MCP servers. The
user's own settings for it live in `chantier.toml`, in a table that is copied
into the file as it is:

| Harness | File | Table in `chantier.toml` |
|---|---|---|
| Claude Code | `.claude/settings.json` | `[harnesses.claude-code.settings]` |
| Codex | `.codex/config.toml` | `[harnesses.codex.config]` |
| Antigravity | `.agents/hooks.json` | `[harnesses.antigravity.hooks]` |

That is where Claude Code's permissions, enabled plugins and the user's own
hooks go. Hooks the user declares come first, and chantier's hook is added
after them. Antigravity's file names each hook, and chantier's is named
`chantier`: a hook the user declares under that name is an error, and so is a
`hooks` or `mcp_servers` table that chantier can't add its own entries to
because it has another type. Claude Code writes the approvals a user gives
during a session to `.claude/settings.local.json`, which chantier doesn't
touch.

Subagents, commands, rules and workflows stay native files in the harness's
own folders.

### MCP servers

MCP servers are declared once, in `chantier.toml`, and rendered for each
harness: `.mcp.json` for Claude Code, `[mcp_servers]` in
`.codex/config.toml` for Codex, and `.agents/mcp_config.json` for
Antigravity. Each harness sees a server under its name in `chantier.toml`.

### Secrets

No secret is written into `chantier.toml` or into a rendered file: an agent
working in the directory can read both (DEC-5). A secret is a reference to an
environment variable, `{ env = "NAME" }`, wherever `chantier.toml` takes a
value for a server's environment, a header or a bearer token.

Each harness gets the reference in the form it understands:

| In `chantier.toml` | Claude Code | Codex | Antigravity |
|---|---|---|---|
| `env.X = { env = "X" }` | `"X": "${X}"` | `env_vars = ["X"]` | launcher |
| `env.X = { env = "Y" }` | `"X": "${Y}"` | launcher | launcher |
| `headers.H = { env = "Y" }` | `"H": "${Y}"` | `env_http_headers` | skipped |
| `bearer = { env = "Y" }` | `Authorization: Bearer ${Y}` | `bearer_token_env_var` | skipped |

- **Launcher:** where a harness can't refer to an environment variable for a
  command server, or can't start one in its `cwd` (Claude Code ignores that
  setting in `.mcp.json`), chantier renders the server as `chantier --dir
  <dir> mcp exec <name>`. The launcher reads the server from `chantier.toml`,
  takes each referenced variable from its own environment, and runs the
  server's command with them, beside the rest of that environment. A variable
  that isn't set stops it with a message naming the variable and the server;
  one set to an empty string counts as set. The server gets the launcher's
  standard input, output and error, and its exit status is the launcher's.
  With a `cwd`, it also gets that directory as `PWD`, unless its `env` sets
  `PWD`. The launcher's own messages go to standard error, since standard
  output carries the protocol. Codex passes a command server only a few basic
  variables, so there the rendered launcher also lists the ones it needs in
  `env_vars`.
- **Skipped:** a URL server whose header or bearer token needs a secret
  can't be rendered for a harness with no way to refer to one. chantier
  leaves it out of that harness's file and says so when it renders. Servers
  that sign in with OAuth need no secret in the configuration.

Claude Code reads some variables as empty in a URL server's headers, so that
a project can't send them anywhere: its own credentials, cloud providers'
and others, such as `NPM_TOKEN`. For those, refer to a variable with a name
of your own.

The variables must be set in the environment the harness starts with: the
shell's for a command-line harness, and the login session's for an app
started from the desktop.

## chantier.toml

The manifest. Only chantier reads it.

```toml
# The spec version this directory follows.
spec = 1

[harnesses]
# The harnesses chantier renders files for: claude-code, codex, antigravity.
enabled = ["claude-code", "codex", "antigravity"]

[sessions]
# Index the sessions started here (the default).
record = true

[plugin]
# Offer chantier's agent plugin in the TUI (the default).
offer = true

# One table per MCP server. A server runs a command or is reached at a URL,
# never both.
[mcp.servers.github]
command = "github-mcp-server"
args = ["stdio"]
env = { GITHUB_TOOLSETS = "repos,issues", GITHUB_PERSONAL_ACCESS_TOKEN = { env = "GITHUB_TOKEN" } }

[mcp.servers.figma]
url = "https://mcp.figma.com/mcp"
bearer = { env = "FIGMA_TOKEN" }
# Only for these harnesses; every enabled harness when left out.
only = ["claude-code", "codex"]

# Copied into .claude/settings.json.
[harnesses.claude-code.settings]
permissions = { allow = ["Bash(git status:*)"] }

# Copied into .codex/config.toml, beside its mcp_servers and hooks.
[harnesses.codex.config]
model_reasoning_effort = "high"
```

- `spec` is required. A chantier that doesn't know the version refuses to
  render rather than guess.
- `enabled` in `[harnesses]` lists the harnesses to render for (DEC-15), and
  defaults to every harness chantier supports. The manifest `chantier init`
  writes names them all, whichever are installed (DEC-14). Here, in a
  server's `only` and in the name of a `[harnesses.<name>]` table, a name
  chantier doesn't know is an error. An empty list means no harness.
- A server's name has only letters, digits, hyphens and underscores, which
  every harness accepts.
- A server has `command` (with optional `args`, `env` and `cwd`) or `url`
  (with optional `headers` and `bearer`). One with both, with neither, or
  with an option of the other kind is an error. `env` and `headers` values
  are strings or environment references. `bearer` is always a reference,
  since a token is a secret, and can't be combined with an `Authorization`
  header.
- `cwd` is the directory the command runs in: an absolute path, or one
  relative to the chantier directory.
- `offer` in a `[plugin]` table, `true` when left out, says whether the TUI
  offers chantier's agent plugin, as [Offering and refreshing
  it](#offering-and-refreshing-it) describes. It changes no rendered file.
- An environment variable's name has only letters, digits and underscores,
  and doesn't start with a digit.
- A string is passed on as it is, so every harness must read it the same way:
  one containing `${`, which only some harnesses expand, is an error in a
  server's table. Use an environment reference instead.
- A key or table the spec doesn't define is an error that names it, and
  nothing is rendered (DEC-13). The tables copied into a harness's file are
  the exception: chantier doesn't check what is in them, except that a server
  declared both there and under `[mcp.servers]` is an error.
- The launcher reads the manifest by the same rules, so an error anywhere in
  it stops the launcher too.

## Rendering

chantier renders on `chantier render` and at the end of `chantier init`. For
each enabled harness it writes that harness's rendered files from the
manifest, and records each file it wrote, with a hash of what it wrote, in
the [state directory](#state). A file that would hold nothing isn't written:
a harness with no server has no MCP file, and one with no settings of the
user's and no session hook has no settings file.

A TOML date, time, infinity or NaN in a table copied into a JSON file is an
error that names the key, since JSON has no such values: nothing is rendered.

A rendered file belongs to chantier only while it is exactly what chantier
last wrote:

- **No record, but the file exists:** it is the user's. chantier stops and
  names the file if the manifest calls for one there, and otherwise leaves it
  alone.
- **Recorded, but changed since:** someone edited it by hand. chantier stops
  and names the file, even when the manifest no longer calls for it.
- **Recorded and unchanged:** chantier rewrites it, or removes it when the
  manifest no longer calls for it (a harness dropped, its last server
  removed).
- **Recorded, but missing:** chantier writes it again, if the manifest still
  calls for it.

A file that already holds exactly what chantier would write never stops it,
recorded or not: chantier records it as its own. So a render that was
interrupted can be run again.

A symbolic link in a rendered file's place is the user's, wherever it points
and whatever it holds: chantier never writes through one. When the folder
a file is to be written to or removed from (`.claude/`, `.codex/` or
`.agents/`) is itself a link, or isn't a directory, chantier stops too
(DEC-17).

chantier checks every file before it writes any: when one stops it, it names
all that would, and changes nothing.

`chantier render --force` goes ahead in the first two cases. It first copies
each file in the way that it is about to overwrite or remove to `backups/` in
the state directory, readable only by the user since the file may hold secrets,
and says where the copy is (DEC-12). It makes every copy before it changes
anything, and if it can't make one, it stops with every file as it was. For a
symbolic link, it copies the file the link points to, then replaces the link
and leaves its target alone. A directory in a rendered file's place stops
chantier even with `--force`, and so does a link that doesn't lead to a file,
a file that chantier can't read, or one whose folder is a link or isn't a
directory (DEC-17). chantier never deletes or overwrites a backup.

JSON has no comments, so the record, not a header in the file, is what marks
a file as rendered. A rendered TOML file also starts with a comment naming
`chantier.toml` as the place to change it.

Rendered commands (the session hook, the launcher) call `chantier` with
`--dir` and the chantier directory's absolute path, so they work whatever
the harness's environment says about `CHANTIER_HOME`. A path containing `${`,
which Claude Code would expand, is an error, and nothing is rendered.

## Sessions

chantier indexes the sessions started in the chantier directory (DEC-7).
With `[sessions] record = true`, it adds a `SessionStart` hook to each
harness's rendered settings that runs `chantier --dir <dir> sessions record
<harness>`, with `<dir>` quoted for the shell that runs it and a timeout of 10
seconds (DEC-19). The harness passes the hook a JSON description of the
session on standard input, and the command appends an entry to the index:

| Harness | Hook in | Session id | Resumed with |
|---|---|---|---|
| Claude Code | `.claude/settings.json` | `session_id` | `claude --resume <id>` |
| Codex | `[hooks]` in `.codex/config.toml` | `session_id` | `codex resume <id>` |
| Antigravity | `.agents/hooks.json` | `conversationId` | `agy -r <id>` |

- The index is `sessions.jsonl` in the state directory, one JSON object a
  line: `harness` (its name in `chantier.toml`), `id`, `dir` (the chantier
  directory), `started` (RFC 3339), and `transcript` (an absolute path) and
  `title` when the harness gives them.
- A session is indexed once, under the time it first started. A resumed or
  compacted session doesn't add an entry, even when its start wasn't
  recorded. Antigravity doesn't say how a session started: if it runs the
  hook for a resumed session whose start wasn't recorded, that session is
  indexed then, under the time it was resumed. A session forked from another
  is a new one.
- Subagent sessions aren't indexed (Antigravity: a `conversationId` other
  than its `rootConversationId`; versions that don't send the latter don't
  mark subagents, so theirs are indexed).
- Whatever adds an entry holds an exclusive `flock` on the index while it
  checks for the session and appends, so sessions starting at once are each
  indexed once (DEC-16). The lock is on the index file itself, so nothing may
  replace that file, by renaming another over it for example: a writer
  waiting for the lock would add its entry to the old one. An entry starts on
  a line of its own, even after a line that was cut short. A line that isn't
  a complete JSON object is skipped, and left as it is.
- `sessions record` prints nothing (Claude Code adds a `SessionStart`
  hook's output to the session's context), never fails the session, and
  returns quickly. A problem goes to chantier's log in the state directory.
- An entry stays in the index when the harness has since deleted the
  session's transcript.

### Listing sessions

`chantier sessions` lists the indexed sessions of the chantier directory in
use, newest first (DEC-28): those whose `dir` is its path, or leads to the same
directory. It changes nothing, and doesn't wait for a session that is being
recorded.

- Codex compresses the transcripts of older sessions with Zstandard, replacing
  each with one at the same path plus `.zst`. chantier reads that file when the
  one the index names isn't there.
- A session is **gone** when its entry has a transcript and neither file is
  there any more. The list leaves those out and says how many; `--all`
  includes them, marked as gone (DEC-29). A session whose entry has no
  transcript, or whose transcript can't be checked, isn't gone.
- A session is shown with its title: the one in its transcript, or else the one
  in the index. In a transcript with several, the latest name the user gave the
  session wins, and then the latest title the harness gave it (DEC-31). Without
  any, the session is shown with the start of the user's first message, leaving
  out text that the harness added (DEC-27).
- Harnesses don't document their transcripts and may change them. When chantier
  can't read one, or doesn't know its format, the session is still listed, with
  what the index says, and the command doesn't fail.
- What chantier reads from a transcript is only printed, never stored. The list
  for people keeps each session's text on one line, without control characters.

`--json` prints the same sessions, in the same order, as one JSON array of
objects, `[]` when there are none, and nothing else on standard output
(DEC-30). The layout without it can change in any version. Each object has:

| Field | Value |
|---|---|
| `harness`, `id`, `dir`, `started` | As in the index. |
| `gone` | `true` or `false`; `true` only appears with `--all`. |
| `transcript` | As in the index, even when only the compressed file is there; left out when the index has none. |
| `title` | The session's title; left out when it has none. |
| `prompt` | The start of the user's first message, only for a session without a `title`; left out when chantier can't tell it. |

A later version may add fields, but doesn't remove one or change its meaning.

### Resuming a session

`chantier sessions resume <id>` finds a session of the same directory by its
id, or by the start of it when only one session matches. An id that is
complete wins over a longer one that starts with it. When none or several
match, it starts nothing and fails, and names the ones that match.

Then it runs the harness's resume command from the table above, in the chantier
directory. The harness takes over the terminal, and its exit status is the
command's. When the harness's command isn't on the `PATH`, chantier fails and
names it. A session that is gone is found too, and its harness is asked to
resume it: a harness may have moved a transcript, and it says so itself when it
can't find the session.

## Notes

A note is something to come back to, taken in a session anywhere and picked up
later in the chantier directory. Each is a Markdown file directly in `notes/`
there (DEC-39), a native file: the user can write, edit and delete notes with
any tool, and chantier never rewrites one. `notes/` may be a symbolic link to a
folder. Sessions started in the chantier directory can read them, so a note
never holds a secret (DEC-5). git doesn't ignore them: whether to commit them,
and where that is pushed, is the user's call, as for the rest of the directory.

A note chantier writes starts with YAML front matter:

| Field | Value |
|---|---|
| `subject` | What the note is about, on one line. |
| `created` | When it was added (RFC 3339). |
| `dir` | The absolute path of the directory it was added from. |
| `harness`, `session` | The harness, by its name in `chantier.toml`, and the id of the session it was added from. Both are left out when chantier can't tell. |

The rest of the file is the note itself. Every field is optional to a reader: a
note without a `subject` goes by its file's name, and one without `created` by
the time the file last changed. A field a reader doesn't know is ignored. A
file's name carries no meaning beyond that.

### Adding a note

`chantier notes add --subject <subject>` reads the note from standard input,
writes it to a new file in `notes/`, and prints the file's path. The file is
readable only by the user, is created whole or not at all, and never replaces
another: two notes with the same subject are two files. `notes/` is created
when it is missing.

The subject is one line of 1 to 200 characters. The command fails, and writes
nothing, on any other subject, on an empty note, when there is no chantier
directory (it names `chantier init`), and when `notes` is something other than
a folder.

The session comes from the variable that the harness sets for the commands it
runs: `CLAUDE_CODE_SESSION_ID`, `CODEX_THREAD_ID` or
`ANTIGRAVITY_CONVERSATION_ID`. When several are set, because one harness was
started from another, chantier can't tell and leaves the session out.

### Starting a session from a note

The TUI starts a session from a note (DEC-40), in a harness the user chooses
among those enabled in `chantier.toml` whose command is on the `PATH`. The
session starts in the chantier directory, with a first message that gives the
note's subject and its file's path, and asks the agent to read the file and
pick it up:

| Harness | Command |
|---|---|
| Claude Code | `claude <message>` |
| Codex | `codex <message>` |
| Antigravity | `agy -i <message>` |

So a note can be of any length, nothing of it but its subject is on a command
line, and the session is listed under that subject until it has a title. It is
indexed like any other (see [Sessions](#sessions)). Starting it changes nothing
in the note, which stays until the user deletes it.

## The plugin

chantier's agent plugin brings chantier to sessions started in any other
directory. It is installed for the user, so every session has it, in Claude
Code, Codex and Antigravity. Its first version has one skill, `note`, for
taking a note (DEC-38): `/chantier:note` in Claude Code, `$chantier:note` in
Codex.

- The agent takes a note only when the user asks for one, by the skill's name
  or in their own words.
- The user may give a subject, and the note's content. Without a subject, the
  agent proposes one.
- The note holds what the user gave, what the session is about, and more detail
  on its last turns, as far as they bear on the subject. It has to make sense
  to someone who hasn't seen the session.
- The agent shows the user the subject and the whole note, and saves it only
  once they confirm. After a change, it shows the note and asks again.
- It leaves out the value of any secret.
- It saves with `chantier notes add`, and in no other way. When `chantier`
  isn't on the `PATH`, or there is no chantier directory, it says so and how to
  fix it, and saves the note nowhere else.

### Installing it

The plugin ships inside the `chantier` command (DEC-42), so its skill always
describes the chantier it came with, and its version is chantier's. chantier
writes it to `$XDG_DATA_HOME/chantier/plugin`, or
`~/.local/share/chantier/plugin` when `XDG_DATA_HOME` is unset, empty or not an
absolute path, on macOS too. That one folder is a plugin that all three
harnesses accept, and a marketplace named `chantier` that holds it. It is
chantier's own: writing it leaves the plugin's files there and nothing else.
One chantier at a time installs or refreshes the plugin: it holds an exclusive
`flock` on `plugin.lock` in the [state directory](#state) from before it reads
which version is there until it is done. chantier installs the plugin from its
folder with each harness's own commands, and never edits a harness's settings
itself:

| Harness | Installed with |
|---|---|
| Claude Code | `claude plugin marketplace add <folder>`, `claude plugin install chantier@chantier` |
| Codex | `codex plugin marketplace add <folder>`, `codex plugin add chantier@chantier` |
| Antigravity | `agy plugin install <folder>` |

`chantier plugin install [<harness>…]` installs the plugin or updates it, and
never asks. Afterwards the harness has this chantier's plugin, turned on,
whatever it had before (DEC-44): one that was turned off, a newer one, or one
from another marketplace named `chantier`. The command says what it turned on or
replaced, as far as the harness tells: Antigravity doesn't say where a plugin
came from. Two cases take a command more: Codex keeps another marketplace of
that name until `codex plugin marketplace remove chantier`, and Antigravity
keeps a plugin turned off until `agy plugin enable chantier`.

Without a harness, it covers each one enabled in `chantier.toml` whose command
is on the `PATH`, or each supported one on the `PATH` when there is no chantier
directory. It fails when that leaves none, or when the directory's
`chantier.toml` can't be read. A harness that is named must be on the `PATH`,
and needn't be enabled. A failure in one harness doesn't stop the others, and
the command then exits with status 1.

`chantier plugin` says, for each supported harness, whether the plugin is
installed, in which version, and whether it is turned off or comes from
elsewhere, and changes nothing. Claude Code reads the plugin from its folder
rather than from a copy, so the version there is the folder's. The command exits
with status 1 when a harness on the `PATH` can't be asked, or has the plugin and
can't load it. To remove the plugin, the user uses the harness's own command.

### Offering and refreshing it

When the TUI starts, it looks for the plugin in the harnesses that `chantier
plugin install` would cover (DEC-43), without holding up the rest of the TUI.

- **Missing** in some: it offers to install it, in one question for all of
  them. The user can accept, decline until the next start, or decline for good,
  which sets `offer = false` in `[plugin]` in `chantier.toml`. With that, the
  TUI doesn't ask, and `chantier plugin install` still works.
- **Older** than this chantier: it refreshes it without asking, whatever
  `offer` says, since the user agreed to the plugin when it was installed. It
  never replaces a newer one, and a development build, whose version isn't a
  release's, refreshes nothing, so two chantiers on one machine don't keep
  replacing each other's.
- **Turned off** by the user, or from another marketplace named `chantier`, as
  far as the harness tells: it leaves it alone, and doesn't offer. It doesn't
  offer either where there is only such a marketplace, without the plugin.

The harnesses share the plugin's folder, and Claude Code reads the plugin there,
so installing it in one harness can change it in another. While the folder holds
a newer version than this chantier's, the TUI neither offers nor refreshes. A
version that can't be compared with this chantier's counts as newer, in the
folder and in a harness.

To save `offer = false`, chantier only adds lines to `chantier.toml`: everything
that was there, comments included, stays as it is, and a symbolic link stays a
link. When it can't add them safely, it changes nothing and says what to add.
Without a `chantier.toml` it can read, the TUI neither offers nor refreshes.

When a harness's command fails, or a harness can't load the plugin it has, the
TUI says so in one line and goes on. It doesn't repair such a plugin by itself:
`chantier plugin install` does.

## Trust

Claude Code asks before it works in a new folder, and Codex and Antigravity
load a directory's project config, MCP servers and hooks only once the user
trusts it. The user trusts the chantier directory once in each harness.
`chantier init` says so, and `chantier doctor` reports trust for each harness
that records it in a file chantier can read (see [Checking it](#checking-it)).

Codex also asks the user to review each hook before it first runs, and again
when the hook's definition changes. Until then it doesn't run chantier's
session hook, and its sessions aren't indexed; `chantier init` says this too.

Claude Code also asks the user to approve the servers in `.mcp.json` before
an interactive session first uses them, apart from trusting the folder.
`chantier init` says this as well. It gives these instructions for each
enabled harness every time it succeeds, since it can't always tell what the
user has already approved (DEC-22).

## Checking it

`chantier doctor` checks the chantier directory and changes nothing, in the
directory, in the state directory or in a harness's own files. It doesn't wait
for a render that is running. It prints what it finds on standard output, of
two kinds:

- A **problem** needs fixing. It names what is wrong and how to fix it, with
  the command to run where there is one.
- A **note** is something chantier can't tell, or that needs no fixing.

It exits with status 1 when there is a problem, and 0 when there is none,
whatever the notes (DEC-25). One problem doesn't hide the others: with a
`chantier.toml` it can't read, it still checks what doesn't depend on it.

These are problems:

- **Layout:** no chantier directory, `chantier.toml` or repository; anything
  that `chantier init` would stop on or say keeps the directory from working
  (see [Creating it](#creating-it)); a rendered file that git doesn't ignore,
  for want of a `.gitignore` too. The other entries are optional, but when
  Claude Code is enabled, an `AGENTS.md` without a `CLAUDE.md` is a problem,
  and so is an `.agents/skills/` without a `.claude/skills`.
- **Rendering:** an error in `chantier.toml` or in the render record, and any
  file that `chantier render` would write, remove or stop on: one changed by
  hand, one that is missing, one from before the last change to
  `chantier.toml`.
- **`PATH`:** no `chantier` on it, since rendered files call it by name.
- **Variables:** one that isn't set, though a server rendered for at least one
  harness refers to it. The problem names the variable and the server.
- **Trust:** an enabled harness whose record can be read, and doesn't say that
  the directory is trusted.

`doctor` sees the `PATH` and the variables of the shell it runs in. A harness
started from the desktop may have others, so a problem with either says where
chantier looked.

Trust is read from the file where each harness records it, and an entry counts
when it has the chantier directory's path, as chantier uses it or with its
symbolic links resolved:

| Harness | File | Trusted when |
|---|---|---|
| Claude Code | `.claude.json` in `$CLAUDE_CONFIG_DIR`, or else in the home directory | `projects["<path>"].hasTrustDialogAccepted` is `true` |
| Codex | `config.toml` in `$CODEX_HOME`, or else in `~/.codex` | `projects."<path>".trust_level` is `"trusted"` |
| Antigravity | `~/.gemini/antigravity-cli/settings.json` | `trustedWorkspaces` lists the path |

A file that is missing, or that chantier can't make sense of, is a note: the
harness may not be installed, since a new manifest enables them all (DEC-14),
or may have changed its format (DEC-26). Antigravity's file is its command line's; the
app keeps its own record, which chantier doesn't read. Two approvals are always
a note where they apply, since chantier can't reliably tell whether they were
given: Codex's review of the session hook, and Claude Code's approval of the
servers in `.mcp.json`. A server left out of a harness's file because of its
secret (see [Secrets](#secrets)) is a note too.

What `doctor` prints never includes the value of a variable, or anything else
from a harness's file.

## State

chantier keeps its own state outside the chantier directory, so agents
working there never see or load it (DEC-4): in `$XDG_STATE_HOME/chantier`, or
`~/.local/state/chantier` when `XDG_STATE_HOME` is unset, empty or not an
absolute path, on macOS too. What chantier creates there is readable only by
the user, since it says what they worked on.

- `render.json`: the render record, a JSON object keyed by the chantier
  directory's absolute path. Each value is an object with an entry per file
  chantier wrote there: its path relative to the directory, with `/`
  separators, and `sha256:` followed by the hash of its contents in lowercase
  hex. chantier stops rather than replace a record it can't read. Renders
  running at once, in the same directory or another, lose none of each
  other's entries: each holds an exclusive `flock` on `render.lock` from
  before it reads the manifest until it is done, and replaces the record in one
  step (DEC-18).
- `render.lock`: an empty file, there only to be locked.
- `plugin.lock`: the same, for installing the agent plugin (see [Installing
  it](#installing-it)).
- `sessions.jsonl`: the session index.
- `backups/`: copies of the files `chantier render --force` replaced, and the
  skills and notes deleted in the TUI. chantier never deletes or overwrites
  one.
- `chantier.log`: problems from commands that must stay silent.

The agent plugin's files aren't state: they are in a folder of their own (see
[Installing it](#installing-it)).

## Commands

| Command | What it does |
|---|---|
| `chantier` | Opens the TUI in a terminal, and prints the chantier directory's path anywhere else, as [The TUI](#the-tui) describes. |
| `chantier init` | Creates what is missing of the chantier directory, as [Creating it](#creating-it) describes, then renders and says what to trust in each harness. It never changes what the user has there, so running it again only puts back what is missing and renders. |
| `chantier render [--force]` | Writes the rendered files from `chantier.toml`, as [Rendering](#rendering) describes. |
| `chantier doctor` | Checks the layout, the rendered files, `chantier` on the `PATH`, the variables that secrets refer to, and trust, as [Checking it](#checking-it) describes, and says what to fix. Exits non-zero when something needs fixing. |
| `chantier sessions [--all] [--json]` | Lists the directory's indexed sessions, newest first, as [Listing sessions](#listing-sessions) describes. |
| `chantier sessions resume <id>` | Resumes a session in the chantier directory with its harness's resume command, as [Resuming a session](#resuming-a-session) describes. A unique prefix of the id is enough. |
| `chantier notes add --subject <subject>` | Adds the note on standard input to the chantier directory and prints its path, as [Adding a note](#adding-a-note) describes. |
| `chantier plugin` | Says in which harnesses chantier's agent plugin is installed, and in which version, as [Installing it](#installing-it) describes. |
| `chantier plugin install [<harness>…]` | Installs or updates the plugin, as [Installing it](#installing-it) describes. |
| `chantier --version` | Prints `chantier` and its version, such as `chantier 0.2.0`, and exits. |

Rendered files call two more, which aren't for users to run:
`chantier sessions record <harness>` (the session hook) and
`chantier mcp exec <name>` (the launcher).

## The TUI

The TUI is a front end to the files and commands above; it does nothing they
don't define. It covers skills and instructions (DEC-11), and notes, in a tab
of their own:

- Lists the skills in `.agents/skills/`, and the notes in `notes/`.
- Opens `AGENTS.md`, `CLAUDE.md`, a skill's `SKILL.md` or a note in the user's
  editor.
- Creates a skill from a name and a description.
- Starts a session from a note.
- Deletes a skill or a note, after the user confirms.
- Offers chantier's agent plugin, and refreshes it (see [Offering and
  refreshing it](#offering-and-refreshing-it)).

MCP servers, harnesses and harness settings are changed in `chantier.toml`,
followed by `chantier render`, until the TUI covers them.

### Opening it

`chantier` opens the TUI when its standard input and output are both a
terminal. Otherwise it prints the chantier directory's path on standard output
and nothing else, whether or not the directory exists, so a script can use it
(DEC-32).

When nothing is at that path, `chantier` offers to create the directory
(DEC-33). If the user accepts, it does what `chantier init` does and lets the
user read what that says, trust included, before it opens the TUI; if `init`
fails, `chantier` fails the same way. If the user declines, it creates nothing
and exits. When something other than a directory is there, a symbolic link that
leads nowhere included, it fails and says so. A directory that is there but
incomplete opens as it is: `chantier init` and `chantier doctor` are what
complete and check it.

### Opening a file

The editor is `$VISUAL`, then `$EDITOR`, then `vi` (DEC-34); an empty variable
counts as unset. The value is a shell command that may have arguments, such as
`code --wait`, and gets the file's path as its last one. The editor takes over
the terminal, and the TUI shows the files as they are once it exits.

When a note is gone by the time the user opens it, or isn't a file, the TUI
opens nothing and says so: an editor would start an empty file in its place.

When `AGENTS.md` or `CLAUDE.md` is missing, the TUI opens nothing and says so.
Once the user quits, `chantier` prints the `chantier init` command that creates
the file with what it needs to hold, on a line of its own below the TUI's
screen: inside it, the command would be broken into lines that can't be copied
as one (DEC-23). It prints nothing if the file is there by then.

### Listing skills

A skill is a folder in `.agents/skills/`, or a symbolic link to one, and is
shown with the name and description from its `SKILL.md`. One whose `SKILL.md`
is missing, can't be read or lacks either is still listed, by its folder's name,
with what is wrong. What a `SKILL.md` says is shown without control characters.

### Creating a skill

The TUI creates `.agents/skills/<name>/SKILL.md`, holding the name and the
description as its front matter, then opens it in the editor for the user to
write the instructions (DEC-36).

- The name follows the [Agent Skills
  standard](https://agentskills.io/specification) (DEC-35): 1 to 64 lowercase
  letters (`a` to `z`), digits and hyphens, with no hyphen at either end and no
  two in a row. The description has 1 to 1024 characters, as the standard says.
  The TUI refuses anything else and says why. Skills that are already there
  aren't held to this.
- When anything in `.agents/skills/` has the name already, the TUI refuses it
  and changes nothing.
- `SKILL.md` is created whole or not at all, and `.agents/skills/` is created
  when it is missing.

### Deleting a skill

Once the user confirms, the TUI moves the skill's whole folder to a new folder in
`backups/` in the [state directory](#state), and says where it is (DEC-37). The
skill leaves `.agents/skills/` only once all of it is in `backups/`: if that
fails, it stays as it was. For a skill that is a symbolic link, the TUI removes
only the link, says where it led, and leaves what it leads to alone.

Once the user quits, `chantier` prints where each skill it deleted is, or where
the link it removed led, on a line of its own below the TUI's screen, so that the
path can be copied as one. When a skill can't be moved in one step, because
`backups/` is on another file system, it is copied there and then removed. If
only the removal fails, the TUI says so, and the copy stays in `backups/`.

The TUI creates and deletes no skill when `.agents/` is a symbolic link or isn't
a directory, as for a render (DEC-17). `.agents/skills/` may itself be a link to
a folder.

### The notes tab

The tab lists every `.md` file in `notes/`, newest first, each with its
subject, when it was added and the directory it came from, without control
characters. A note that can't be read is still listed, by its file's name, with
what is wrong.

Starting a session from a note works as [Starting a session from a
note](#starting-a-session-from-a-note) describes. The harness takes over the
terminal, and the TUI comes back when it exits, with the notes as they are
then. When no enabled harness is on the `PATH`, or `chantier.toml` has an error,
the TUI starts nothing and says why. The same goes for a note that is gone by
then, or isn't a file.

A note is deleted when the user is done with it; there is no other state to
keep (DEC-41). Once they confirm, it moves to `backups/` by the rules in
[Deleting a skill](#deleting-a-skill), those for a symbolic link and for what
`chantier` prints on quitting included.

## Reserved names

Besides `chantier.toml`, chantier reserves a `sites/` directory in the
chantier directory, for named chantier directories in a later version (DEC-3) (a
`research` one and an `infra` one, each with its own tools). Don't use the
name for anything else.
