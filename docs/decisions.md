# Decisions

Settled questions, so they aren't reopened by accident. Each entry says what
was decided and why, and is cited from the docs and the code as `(DEC-n)`.

- An entry is a choice that had real alternatives and that the maintainer
  ruled on. Implementation details (wording, layout, internal structure) are
  not entries: the code and its tests record them.
- Add new entries at the end, numbered one past the greatest existing ID,
  with the month they were settled.
- To change one, discuss it first, then edit the entry in place (don't delete
  it) and add one line: "Changed YYYY-MM: … because …". Update every doc and
  code site that cites it. Never give a changed decision a new ID, and never
  append "clarified" paragraphs: if the wording was unclear, fix the wording.

Each entry has this shape:

```markdown
## DEC-1: <short title> (YYYY-MM)

What was decided and why, in a paragraph or two: the alternatives it rules
out and the reason they lost.

*Where:* the docs that carry the rule, if any.
```

## DEC-1: Go and Bubble Tea for the command and the TUI (2026-12)

chantier is written in Go, with Bubble Tea for the TUI, and ships as one
binary per system, attached to each GitHub release. Python with Textual
(installed with `uv tool install`), Rust with Ratatui, and TypeScript with
Ink were the alternatives; Go gives a single binary that needs no language
runtime on the user's machine.

*Where:* `README.md` (Install), `AGENTS.md`.

## DEC-2: Native files where harnesses agree, rendered files where they don't (2026-12)

The chantier directory holds files in formats the harnesses already read
(`AGENTS.md`, `.agents/skills/`) as native files the user edits, and renders
from `chantier.toml` the files whose formats differ between harnesses (MCP
servers) or that chantier adds to (its hooks). Keeping every file native
would have meant maintaining each MCP server three times, in three formats;
rendering every file would have put chantier between the user and files
every harness already shares.

*Where:* `docs/spec.md` (The directory, Rendering).

## DEC-3: One chantier directory, with room for named ones later (2026-12)

Spec version 1 has a single chantier directory, and reserves `sites/` inside
it for named directories (a `research` one, an `infra` one) in a later
version. Named directories from the start would have added a choice to every
session before there is a need for it.

*Where:* `docs/spec.md` (Reserved names).

## DEC-4: chantier's state lives outside the chantier directory (2026-12)

The render record, the session index and chantier's log live in
`$XDG_STATE_HOME/chantier` (`~/.local/state/chantier`), on macOS too.
Keeping them in a folder inside `~/.chantier` would have put them where every
agent working there can read and load them.

*Where:* `docs/spec.md` (State).

## DEC-5: Secrets are environment references, with a launcher where a harness can't refer to one (2026-12)

No secret is written into `chantier.toml` or a rendered file. A secret is
`{ env = "NAME" }`, rendered in each harness's own reference form; where a
harness has none for a command server (Antigravity, or Codex renaming a
variable), chantier renders the server as `chantier mcp exec <name>`, which
reads the variable at launch. A URL server needing a secret header is skipped
for a harness that can't refer to one. Running every command server through
the launcher was simpler but made every server depend on chantier being on
the `PATH`; references alone would have dropped Antigravity's servers.

*Where:* `docs/spec.md` (Secrets).

## DEC-6: `CHANTIER_HOME` can move the chantier directory (2026-12)

`CHANTIER_HOME`, an absolute path, moves the directory, and `--dir`
overrides it; unset or empty means `~/.chantier`. Always using `~/.chantier`
was more predictable for agents and tools looking for it, but left no way to
relocate it for tests or unusual home layouts; rendered commands pass `--dir`
so they don't depend on the harness's environment.

*Where:* `docs/spec.md` (The directory), `internal/home`.

## DEC-7: chantier indexes sessions in version 1 (2026-12)

chantier records each session started in the chantier directory (harness,
id, start time, transcript) and resumes one with its harness's resume
command. Leaving it for a later version, or to the harnesses for good, was
the alternative: each harness already lists its own sessions per directory,
but none lists another harness's.

*Where:* `docs/spec.md` (Sessions, Commands).

## DEC-8: Sessions are captured by rendered `SessionStart` hooks, so `.claude/settings.json` is rendered (2026-12)

Each harness gets a `SessionStart` hook running `chantier sessions record`,
in its rendered settings. Claude Code's hooks live in `.claude/settings.json`,
so that file is rendered too, and the user's own Claude Code settings move to
`[harnesses.claude-code.settings]` in `chantier.toml`. Shipping the hook in
chantier's Claude Code plugin would have kept `settings.json` native but left
Claude Code sessions unindexed until the plugin exists and is enabled;
reading each harness's session files needs no hooks but depends on private
storage formats that change without notice, and Claude Code prunes them
after 30 days.

*Where:* `docs/spec.md` (Harness settings, Sessions).

## DEC-9: `chantier init` makes the chantier directory a git repository (2026-12)

Codex finds a project's root, and records its trust, by the nearest `.git`,
and Antigravity looks for configuration up to the repository root, so a
repository at `~/.chantier` keeps both inside it; it also versions the
configuration. Leaving the repository to the user, or having none, let a
`.git` higher up (a home directory under git) become the root. chantier never
commits.

*Where:* `docs/spec.md` (The directory, Commands).

## DEC-10: `CLAUDE.md` imports `AGENTS.md` (2026-12)

chantier creates a `CLAUDE.md` whose first line is `@AGENTS.md`. Claude Code
reads `AGENTS.md` on its own only in recent versions, and only when no
`CLAUDE.md` exists in the directory or above it; the import works in every
case.

*Where:* `docs/spec.md` (Instructions).

## DEC-11: The TUI's first version configures skills and instructions only (2026-12)

The first TUI lists, opens, creates and deletes skills, and opens `AGENTS.md`
and `CLAUDE.md` in the user's editor. MCP servers, harnesses and sessions
were candidates for the first version too; they are edited in
`chantier.toml` and used through the commands until the TUI covers them.

*Where:* `docs/spec.md` (The TUI).

## DEC-12: `chantier render --force` backs up what it replaces (2026-12)

`--force` takes over any file in the way of a rendered one, whether the user
wrote it or edited chantier's, and first copies it to `backups/` in the state
directory. Refusing to touch a file chantier never wrote was safer but left
the user to move it by hand when adopting an existing directory; overwriting
without a copy could lose a file git ignores. The copies stay out of the
chantier directory because they may hold secrets and agents read it (DEC-4,
DEC-5).

*Where:* `docs/spec.md` (Rendering, State).

## DEC-13: An unknown setting in `chantier.toml` is an error (2026-12)

chantier names a key it doesn't recognize and renders nothing. Warning and
carrying on was more forgiving between versions, but a misspelled `only`
would give a server to every harness with just a warning. The tables copied
into a harness's own file aren't checked, since the harness defines them.

*Where:* `docs/spec.md` (chantier.toml).

## DEC-14: `chantier init` turns on every supported harness (2026-12)

A new `chantier.toml` lists every harness chantier supports, installed or
not, so `init` gives the same result on every machine and a harness installed
later works at once. Listing only the installed ones avoided unused files but
could miss a harness installed only as a desktop app.

*Where:* `docs/spec.md` (chantier.toml).

## DEC-15: `chantier.toml` lists the harnesses in `[harnesses]` as `enabled` (2026-12)

The harnesses chantier renders for are `enabled = [...]` in `[harnesses]`,
beside each harness's own table (`[harnesses.codex.config]`). The spec first
had a top-level `harnesses = [...]` as well as those tables, which TOML
doesn't allow: a key is a list or a table. Keeping the list and renaming the
tables to `[harness.<name>]` would have left two names that are easy to mix
up; giving the list another name, such as `render`, would have split the
harness settings between two places. Added 2026-12-21 in #19.

*Where:* `docs/spec.md` (chantier.toml), `internal/manifest`.

## DEC-16: The session index is locked with `flock` on the index itself (2026-12)

Whatever adds a session holds an exclusive `flock` on `sessions.jsonl` while
it checks for the session and appends it, so sessions starting at once are
each indexed once. A separate lock file would have let the index be replaced
by a rename, but adds a second file to the contract, and nothing rewrites the
index. A lock marked by a file's existence goes stale when its holder dies;
the system releases a `flock`. Appending without a lock would have left every
reader to drop duplicates, and made starting a new line after one cut short a
race. The cost: nothing may replace the index file, and a session hook that
can't get the lock in time logs the problem and leaves the session out. In
use since #15; added 2026-12-21 in #19.

*Where:* `docs/spec.md` (Sessions), `internal/sessions`.

## DEC-17: Not even `--force` goes through a linked folder, or replaces a link to no file (2026-12)

When `.claude/`, `.codex/` or `.agents/` is a symbolic link or isn't a
directory, rendering stops, `--force` included, and so does `chantier init`.
Following the link could write into another configuration, such as
`~/.codex`; replacing it with a folder would take every file behind it out of
the chantier directory. A link in a rendered file's place that doesn't lead
to a file stops `--force` too: removing it would leave nothing in `backups/`
to go back to, against DEC-12. The cost is that the user moves these away by
hand. In use since #21; confirmed 2026-12-21.

*Where:* `docs/spec.md` (Rendering, Creating it), `internal/render`,
`internal/scaffold`.

## DEC-18: Renders take turns on a lock file of their own (2026-12)

A render holds an exclusive `flock` on `render.lock` in the state directory
from before it reads the manifest until it is done. Without a lock, two
renders at once could lose each other's entries in the record, and chantier
would then take its own files for the user's. Locking the record itself, as
the session index is (DEC-16), doesn't work, because every render replaces it
by a rename. One lock serves every chantier directory, since they share the
record: a lock for each would let them overwrite each other's entries. In use
since #21; confirmed 2026-12-21.

*Where:* `docs/spec.md` (State), `internal/render`.

## DEC-19: The session hook has a timeout of 10 seconds (2026-12)

chantier sets the hook's timeout itself, to 10 seconds in every harness.
Leaving it out would leave each harness's own default, which differ and can
hold a session's start for much longer; a much shorter one could cut the hook
off while it waits for the index's lock (DEC-16). Changing the number, like
any change to the hook, makes Codex ask each user to review it again, so it
stays as it is without a strong reason. In use since #21; confirmed
2026-12-21.

*Where:* `docs/spec.md` (Sessions), `internal/render`.

## DEC-20: `chantier init` adds what is missing and never changes what is there (2026-12)

Anything already in an entry's place stays, and when it keeps the directory
from working, `init` says so and goes on. Repairing it (adding the import to
a `CLAUDE.md`, lines to a `.gitignore`) would have meant editing the user's
own files; failing would have kept a user from adopting a directory a piece
at a time. For the same reason `init` never forces a render: files in the way
make it fail and name `chantier render --force`, which the user runs knowing
what it replaces.

What `init` can't work without (`git` when there is no repository yet, real
`.agents/` and `.claude/` folders) stops it before it creates anything, and a
starter file appears whole or not at all, so a stopped or interrupted run
never leaves a partial file in an entry's place and can be run again. Going on without `git` was
the alternative, but gives a directory whose root harnesses can't find
(DEC-9). Settled in #25; confirmed 2026-12-21.

*Where:* `docs/spec.md` (Creating it), `internal/scaffold`.

## DEC-21: The starter `.gitignore` is a fixed list (2026-12)

It ignores the files chantier renders, whichever harnesses are enabled, those
a harness writes for itself, and the temporary files of a render cut short,
and nothing else. Ignoring whole folders (`.claude/`, `.codex/`) was shorter,
and would cover files harnesses add later, but would hide the user's own
subagents, commands and rules from git. Listing only the enabled harnesses'
files would have made the list wrong after a change to `chantier.toml`, since
`init` never edits the file again (DEC-20). Settled in #25; confirmed
2026-12-21.

*Where:* `docs/spec.md` (The directory), `internal/scaffold`.

## DEC-22: `chantier init` says what to approve on every successful run (2026-12)

For each enabled harness, `init` says how to trust the directory, how to have
Codex run the session hook, and that Claude Code asks separately about the
servers in `.mcp.json`. Printing only what isn't approved yet would be
shorter, but not every harness records its approvals where chantier can read
them, and staying silent by mistake leaves a hook or a server that never
runs. chantier approves nothing on the user's behalf. Settled in #25;
confirmed 2026-12-21.

*Where:* `docs/spec.md` (Trust), `cmd/chantier`.

## DEC-23: Commands chantier prints name the directory, and those it writes into files don't (2026-12)

A command chantier tells the user to run includes `--dir` and the directory,
unless that is `~/.chantier` and the plain command would act there. Always
printing the short form would act on another directory when `--dir` or
`CHANTIER_HOME` had chosen this one; always printing the long one would
clutter the usual case. A command written into a starter file is
`chantier --dir . render`, run from the directory: a path there would be
wrong once the directory moves, and a plain `chantier render` could act on
another one. Settled in #26; confirmed 2026-12-21.

*Where:* `docs/spec.md` (Creating it), `internal/home`.

## DEC-24: `--dir` uses the directory's usual path when it leads there (2026-12)

When `--dir` leads to the same directory as `CHANTIER_HOME`, or else as
`~/.chantier`, through a link for example, chantier uses that path. The render
record and the rendered commands hold the path, so taking `--dir` as given
would have let one directory go by two, and made the command in the starter
files (DEC-23) fail when `~/.chantier` is a symbolic link. Settled in #26;
confirmed 2026-12-21.

*Where:* `docs/spec.md` (The directory), `internal/home`.

## DEC-25: `chantier doctor` fails on whatever a render would change (2026-12)

`doctor` exits with status 1 for a problem, and never for a note. Any file
`chantier render` would write, remove or stop on is a problem, even one that
is only out of date: as a note, it would leave a harness running an old
configuration while `doctor` reported success. `doctor` only reports: it fixes
nothing itself, and doesn't wait for a render that is running. Settled in #27;
confirmed 2026-12-21.

*Where:* `docs/spec.md` (Checking it), `cmd/chantier`.

## DEC-26: `chantier doctor` reads trust from each harness's own file (2026-12)

An enabled harness whose record can be read and doesn't trust the directory is
a problem, and so is a record with no entry for trust at all. A record that is
missing or can't be understood is a note: `init` enables every harness,
installed or not (DEC-14), so a problem there would make `doctor` fail for
good on a machine without all three. Making trust always a note would have
hidden the likeliest reason a harness ignores the directory. The cost is
depending on files the harnesses may change.

Codex's review of the session hook and Claude Code's approval of the servers
in `.mcp.json` are always notes: chantier can't read them reliably, and a
wrong "approved" would hide a hook or a server that never runs. Settled in #27
and #28; confirmed 2026-12-21.

*Where:* `docs/spec.md` (Checking it), `internal/trust`, `cmd/chantier`.

## DEC-27: `chantier sessions` reads titles and first messages from transcripts (2026-12)

The list shows a session's title from its harness's transcript, or else the
start of the user's first message. The index rarely has a title, since Claude
Code writes one only after the session hook has run, and a list of times and
ids doesn't let anyone recognize a session. Transcripts are private formats
that change without notice, which is why sessions aren't captured from them
(DEC-8); here a change only costs a title, and the session is still listed.
Reading titles alone, and never the user's messages, would have left sessions
without a title unrecognizable.

*Where:* `docs/spec.md` (Listing sessions).

## DEC-28: `chantier sessions` covers the chantier directory in use (2026-12)

The index holds the sessions of every chantier directory, but the list and
`resume` cover only the one in use, like every other command; `--dir` gives
another's. Listing them all, with the directory shown, would have mixed
directories that a user keeps apart on purpose.

*Where:* `docs/spec.md` (Listing sessions, Resuming a session).

## DEC-29: Sessions that are gone are hidden unless asked for (2026-12)

A session whose transcript no longer exists is left out of the list, which says
how many it left out; `--all` shows them, marked. Always showing them, as the
spec first said, would have let entries that most likely can't be resumed pile
up, since harnesses delete old transcripts and the index keeps every entry.

*Where:* `docs/spec.md` (Listing sessions).

## DEC-30: `chantier sessions` has a `--json` output from the start (2026-12)

Scripts and the planned agent plugin get the list as JSON, whose fields are a
contract: a later version may add some, but not remove one or change its
meaning. Waiting until something needed it would have kept the fields free to
change, but left scripts to parse a layout meant for people.

*Where:* `docs/spec.md` (Listing sessions).

## DEC-31: A session's name from the user wins over a later automatic title (2026-12)

Claude Code keeps the name a user gives a session (`/rename`) and the titles it
makes up itself as separate records in the transcript, and can write an
automatic one again after the user's. `chantier sessions` shows the user's
latest name, and the latest automatic title only when there is none. Showing
whichever came last, as the spec first said, was simpler, but would have hidden
names that users chose. Added 2026-12-23 in #45.

*Where:* `docs/spec.md` (Listing sessions), `internal/sessions`.

## DEC-32: `chantier` alone prints the directory's path outside a terminal (2026-12)

In a terminal `chantier` opens the TUI; when its input or output isn't one, it
prints the chantier directory's path, as it did before there was a TUI. Failing
there and adding a `chantier path` command would have given each command one
meaning, but broken scripts that use the path today; having both would have
added a command for something the TUI shows. Added 2026-12-25.

*Where:* `docs/spec.md` (The TUI, Commands).

## DEC-33: `chantier` offers to create a missing directory (2026-12)

When there is no chantier directory, `chantier` in a terminal asks whether to
create it, and on a yes does what `chantier init` does before it opens the TUI.
Naming `chantier init` and stopping was simpler and kept creating the directory
to one command, but made a first use take a step more. Added 2026-12-25.

*Where:* `docs/spec.md` (The TUI).

## DEC-34: The TUI falls back to `vi` (2026-12)

With neither `$VISUAL` nor `$EDITOR` set, the TUI opens files in `vi`, as git
does. Opening nothing and asking for `$EDITOR` would have spared users who
don't know `vi`, but left the TUI unable to edit until they set it. Added
2026-12-25.

*Where:* `docs/spec.md` (The TUI).

## DEC-35: New skills are named by the Agent Skills standard (2026-12)

The TUI creates a skill only under a name the standard allows, and refuses any
other with the reason. Converting a name (`My Skill` to `my-skill`) was
friendlier, but gives a skill a name the user didn't type; allowing any folder
name, since Claude Code is looser than the standard, could give a skill that
another harness ignores. Added 2026-12-25.

*Where:* `docs/spec.md` (The TUI).

## DEC-36: A new skill opens in the editor (2026-12)

After it creates a skill, the TUI opens its `SKILL.md`, which has a name and a
description but no instructions yet. Going back to the list was quicker for
creating several, but left each skill unfinished. Added 2026-12-25.

*Where:* `docs/spec.md` (The TUI).

## DEC-37: A skill deleted in the TUI is kept in `backups/` (2026-12)

Deleting moves the skill to `backups/` in the state directory, where
`chantier render --force` puts what it replaces (DEC-12). chantier never
commits (DEC-9), so git may not have the skill, and deleting it for good would
have left the confirmation as the only safeguard. The cost is that deleted
skills stay there until the user clears them. Added 2026-12-25.

*Where:* `docs/spec.md` (The TUI, State).

## DEC-38: The agent plugin takes notes for chantier from any session (2026-12)

The plugin's first version has one skill, which drafts a note from the session
it is used in and saves it to the chantier directory once the user confirms it.
Letting an agent change chantier's configuration or find past sessions from
anywhere was the wider alternative, and a plugin only for sessions inside the
chantier directory the narrower one: its `AGENTS.md` already covers those.
Reading past sessions is left for later (#65). Saving without asking would have
been quicker, but a note is written by the agent and later starts a session.
Added 2026-12-29.

*Where:* `docs/spec.md` (The plugin).

## DEC-39: Notes are files in `notes/`, which git doesn't ignore (2026-12)

A note is a Markdown file of the user's in the chantier directory, like a
skill, so agents there and any editor can read it. Keeping notes in the state
directory (DEC-4) would have hidden them from the sessions meant to pick them
up. Ignoring `notes/` would have kept the context of private projects from
being committed by mistake, but also kept notes out of the user's own backup
and sync. The cost is that a user who pushes the directory has to mind what the
notes say. Added 2026-12-29.

*Where:* `docs/spec.md` (Notes).

## DEC-40: The TUI starts a session from a note (2026-12)

The user picks a note and a harness, and the TUI starts a session in the
chantier directory on it. Only listing and opening notes was less to build, but
left the user to start the session and point it at the note by hand. Added
2026-12-29.

*Where:* `docs/spec.md` (Starting a session from a note, The notes tab).

## DEC-41: A finished note is deleted (2026-12)

There is no "done" state: the list holds what is still waiting, and a deleted
note goes to `backups/`, as a deleted skill does (DEC-37). Marking notes done
and hiding them would have kept a history, for one more state to manage. Added
2026-12-29.

*Where:* `docs/spec.md` (The notes tab, State).

## DEC-42: The agent plugin ships in the `chantier` command (2026-12)

`chantier plugin install` writes the plugin's files to a folder and installs
them from there into Claude Code, Codex and Antigravity, with each harness's
own commands. Making the repository a plugin marketplace needed almost no code,
but its skill could describe commands the installed chantier doesn't have;
offering both would have meant two ways to maintain, and two copies for a user
of both. Leaving Antigravity out was considered, but one folder works in all
three. Added 2026-12-29.

*Where:* `docs/spec.md` (Installing it).

## DEC-43: The TUI offers the plugin and refreshes it (2026-12)

The TUI asks whether to install the plugin where it is missing, and brings an
older one up to date without asking. Leaving both to a command the user runs,
with `chantier doctor` pointing to it, was simpler, but let the skill go stale
after an upgrade. "Don't ask again" is saved in `chantier.toml`, as `offer =
false` in `[plugin]`, the only change chantier makes to that file itself: in
the state directory the choice would have been hidden, and made again on each
machine. Added 2026-12-29.

*Where:* `docs/spec.md` (Offering and refreshing it, chantier.toml).

## DEC-44: `chantier plugin install` turns the plugin on and replaces any other (2026-12)

After it, each harness it covered has this chantier's plugin, turned on, even
where the user had turned it off or had one from another marketplace named
`chantier`; the command says so. Leaving a plugin off was the alternative, but
Codex can't update one without turning it on, so it would have kept an old
version there. Refusing to replace another marketplace's would have left the
user to remove it by hand after asking for chantier's. The TUI, which acts
without being asked, still leaves both alone (DEC-43). Added 2026-12-30.

*Where:* `docs/spec.md` (Installing it).
