# The chantier spec

Status: draft.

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

## Still to decide

- The directory's layout, and how each harness's files map onto it.
- How the TUI configures it.
- Whether chantier tracks session history or session ids.
