---
name: note
description: Take a note for later with chantier, which keeps it in the user's chantier directory. Use only when the user asks for a note to be taken or kept for later ("take a note", "note this for later", "make a chantier note of that"), or names this skill. Never take or offer one unasked, and don't use this for a file, a comment, a commit message or a reminder the user wants somewhere else.
argument-hint: "[subject] [what to note]"
---

# Take a note

Draft a note from this session, show it to the user, and save it once they
confirm. The user picks it up later in a new session, in their chantier
directory: whoever reads it then hasn't seen this one.

## 1. Draft it

- **Subject:** one line of 1 to 200 characters that says what to come back to.
  Use the user's, as they wrote it. If they gave none, propose one.
- **Note**, in Markdown:
  - what the user gave to note, all of it, in their words, without the words that
    only ask for a note;
  - what this session is about, as far as the subject needs it;
  - more detail on the last few turns, as far as they bear on the subject: what
    was found, tried and decided, and what is left to do.

Write what makes sense on its own: absolute paths, full names, links, exact
commands and errors, and no "as discussed above". Leave out what doesn't bear on
the subject, and remarks about the note itself or how it was taken. A short note
is fine when there is little to say. Don't look into anything new for it, unless
the user asks.

Never put the value of a secret in it (a password, a token, a key, a URL with
one in it), even one the user gave: name it, and say where it is kept if you know.
chantier records the time, the directory and the session by itself.

## 2. Show it and ask

Show the subject and the whole note, exactly as they would be saved, in your
message to the user, and ask whether to save it. Then stop and wait for the
answer. Asking for the note isn't a confirmation: the user hasn't seen it yet.

- **Yes:** save it.
- **A change:** make it, show the subject and the whole note again, and ask
  again.
- **No:** save nothing, and say so.

If nobody can answer, as in a session that runs unattended, don't save it.

## 3. Save it

Run this, with the subject and the note in place of the two marked lines and
everything else as it is. Quoted this way, the shell changes nothing in them, so
don't escape anything. If a line of the note is `CHANTIER_NOTE` itself, use
another word in both places.

```sh
IFS= read -r subject <<'CHANTIER_SUBJECT'
<the subject>
CHANTIER_SUBJECT
chantier notes add --subject "$subject" <<'CHANTIER_NOTE'
<the note>
CHANTIER_NOTE
```

Run it from the directory the session works in: chantier records that too. It
prints the path of the note's file: tell the user it is saved, and where.

## If it can't be saved

Save the note with `chantier notes add` and in no other way: never write the file
yourself, or keep the note anywhere else. It is still in the conversation, so
save it again once the problem is fixed.

- **The sandbox doesn't let the command write to the chantier directory**
  ("operation not permitted", "read-only file system", "permission denied",
  "denied by sandbox", "can't create temp file for here document"): ask
  the user for the access it needs, by running the same command again with a
  request to run it outside the sandbox. If you can't ask that way, or they
  refuse, say that the note isn't saved, and why.
- **`chantier` isn't found:** say that it has to be installed and on the `PATH`
  that this harness starts with, as
  https://github.com/chocs-cat/chantier#install describes.
- **Anything else,** such as no chantier directory: tell the user what the
  command said. It names the command that fixes it, where there is one: give
  that one as it is, and let the user decide to run it.
