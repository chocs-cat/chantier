# Working in the chantier directory

This directory is where agent sessions start when they belong to no one
project. It holds configuration, not a project. The work itself is usually
elsewhere: before changing anything in a repository, read that repository's
own instructions.

To change the MCP servers, hooks or harness settings used here, edit
`chantier.toml`, then run `chantier --dir . render` from this directory. Don't
edit the files it renders.
Skills go in `.agents/skills/<name>/SKILL.md`.

`notes/` holds the user's notes, taken in sessions elsewhere to pick up later,
each a Markdown file. Read one when the user refers to it. Never put a secret in
one.
