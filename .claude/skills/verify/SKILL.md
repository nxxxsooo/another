---
name: verify
description: Verify a change to another end to end, above all the /ref picker in OpenCode Desktop, its TUI and the CLI, against an isolated OpenCode with synthetic sessions. Use after changing /ref, session watching, the OpenCode integration, or before saying any of them works.
---

# Verify another

[`sandbox.py`](sandbox.py) runs everything in `$TMPDIR/another-verify`: two OpenCode servers, a second Desktop instance, synthetic sessions, and the integration installed from `./bin/another`. Your own OpenCode, its service and its sessions stay untouched; never restart them to test. Needs macOS, OpenCode Desktop, the `opencode` CLI and Python 3.

`/ref` design and expected behaviour: [docs/ref-and-watch.md](../../../docs/ref-and-watch.md). Test and install rules: [AGENTS.md](../../../AGENTS.md).

## Desktop `/ref`

From the repository root:

```sh
S=.claude/skills/verify/sandbox.py
make build && python3 $S up && python3 $S check
python3 $S down          # always, also after a failure
```

`up` opens one Desktop window without taking focus. After any code change run `down`, `make build`, `up`: the running app keeps the old plugin files.

A working build prints `PASS` for every step and ends with `OK`. A broken one stops at the first `FAIL` with what was missing and a screenshot (`failure.png`). Read the screenshot, and `app.log` and `a.log` beside it.

| `check` step | What correct looks like |
| --- | --- |
| plugin offered, accepted | Desktop asks to enable "another sessions" with `server-write` only |
| second server connected | added through Settings → Server |
| `/ref` opens | this project's OpenCode and Claude sessions; not the current one, not other projects |
| All projects, second server | the scope select adds other directories; lists the other server's sessions under its name, with nothing installed there |
| project select | under All projects, one project leaves only its directory's sessions |
| comment step | names target and source; previews the excerpt's first lines |
| `/ref <words>` | only sessions whose messages match |
| eye button | toggles Watch / Stop watching |
| Attach | a quote card labelled `<provider> · <title>` in the composer; nothing sent |

For behaviour your change adds, drive the same window and add the step to `check`:

```sh
python3 $S screen                 # everything drawn, as role | text | label | key
python3 $S click "Attach"         # by key, label or text
python3 $S type "/ref "           # composer and OpenCode's own fields
python3 $S key Enter cmd
python3 $S snap /tmp/shot.png
```

**Needs a person** (when the change touches it): fields inside the `/ref` dialog take no focus in a background window, so typing cannot be driven there. After `check`, ask the user to click the sandbox window, run `/ref`, and confirm: typing filters the list; ↑↓ moves; ⌘Enter searches messages; Shift+Enter quotes at once; Enter opens the comment step, Esc goes back with the filter kept, and ⌘Enter puts the typed comment into the composer beside the quote.

The user's own Desktop is theirs to restart: it keeps the old picker until they quit, reopen and enable the plugin again ([docs/ref-and-watch.md](../../../docs/ref-and-watch.md), "OpenCode Desktop").

## TUI and CLI

With the sandbox up:

```sh
python3 $S run another list                     # CLI, this build
python3 $S run another index update             # after adding sessions; /ref reads the cache
tmux new-session -d -s av -x 200 -y 45 "python3 $S run another"    # another's TUI
tmux new-session -d -s oc -x 200 -y 45 "python3 $S run opencode"   # OpenCode TUI: type "/ref ", Enter
tmux capture-pane -p -t oc
```

Kill the tmux sessions before `down`. Unit tests of the plugin: `npm test && npm run typecheck` in `integrations/opencode2-sessions`.
