<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/another-motion-static.jpg">
    <img src="docs/assets/another-motion.gif" width="100%" alt="another — a native coding-agent session manager; its purple and green mark briefly splits into neon channels before returning intact">
  </picture>
</p>

<p align="center">
  <a href="README.md">简体中文</a> · <strong>English</strong>
</p>

<p align="center">
  <a href="https://github.com/nxxxsooo/another/releases"><img src="https://img.shields.io/github/v/release/nxxxsooo/another?style=flat-square&color=6B50FF" alt="Latest release"></a>
  <a href="https://github.com/nxxxsooo/another/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/nxxxsooo/another/ci.yml?branch=main&style=flat-square&label=build&color=29D398" alt="Build status"></a>
</p>

<p align="center">
  Every coding-agent session, in one place — and in any agent.
</p>

<p align="center">
  <img src="docs/assets/tui-preview.svg" width="100%" alt="another TUI showing sessions from several coding agents and the target picker">
</p>

Every coding agent keeps its own history, in its own format, in its own
corner of the disk. `another` reads all of them into one local list: find a
session by what was said in it, resume it in the agent that recorded it,
rename, archive, or clean it up there, and @-mention it from whichever agent
you are working in now, so an earlier decision does not have to be explained
twice.

And when the model runs out of quota, or the work turns out to want a
different one, `another` carries the session itself into the other agent's own
store, so you open it there and keep going instead of pasting a summary.

## Features

- **One list for every agent:** browse, search, preview, resume, rename, archive, delete, and relocate sessions from all of them.
- **@ mentions across agents:** bring a past session from any agent into the one you are using — Claude Code and Qwen Code list them in `@`, OpenCode through `@another`. Opt-in per agent.
- **Readable sessions:** `another context` prints a bounded Markdown excerpt for an agent to read; `another export --format markdown` writes the whole transcript.
- **Titles that keep up:** automatic titles follow the session as it moves on; a title you set yourself is never touched.
- **Native migration:** carries a session into another agent's own format — not a pasted summary.
- **Fourteen agents:** Pi, Codex, Claude Code, Cursor, OpenCode, CommandCode, CodeM, Hermes, Qwen Code, Antigravity, Crush, OMP (oh-my-pi), Doubao, and Grok Build.
- **Project-aware:** starts with the current Git project and combines sessions from its main worktree and every registered linked worktree; press `f` to see all projects, or `g` to group the list by date or by worktree.
- **English or Chinese:** the interface follows your terminal's locale by default, or is pinned in setup; the title language is a separate setting.
- **Verified migration:** reloads every write, compares a content digest, rolls back on mismatch, and never mutates the source.
- **Local index:** the private SQLite index (under `~/.cache/another/`, `%LOCALAPPDATA%\another` on Windows) skips unchanged sessions on re-scan. Every list and search, `/ref` and `@` mentions included, first catches up with the agents' stores on this machine, so titles, new sessions, moves and deletes are current. Most providers read native local stores; opt-in Doubao support reads its cloud service and requires a signed-in macOS desktop client or Doubao CLI, and network access.
- **Duplicate-source reconciliation:** when one session ID remains in both an old and a new project directory, the message-bearing transcript wins over a newer empty state snapshot, keeping its title, path, and count aligned with native resume.

## Install

macOS and Linux:

```bash
# Homebrew
brew trust nxxxsooo/tap
brew install nxxxsooo/tap/another

# Install script
curl -fsSL https://mjshao.fun/another/install.sh | bash && export PATH="$HOME/.local/bin:$PATH"
```

Windows (PowerShell):

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://mjshao.fun/another/install.ps1 | iex"
```

The Windows script installs `another.exe` to `%LOCALAPPDATA%\another` and adds it to the user `PATH`; restart the terminal afterwards.

Script installs try to add the shell alias `a='another'`. Homebrew, manual, and source installs do this on the first interactive launch of `another`, outside Homebrew's temporary-HOME install sandbox. An existing command, function, or alias with that name is left alone, and repeat installs do not append duplicates. Bash, Zsh, Fish, and PowerShell are supported; open a new shell to use the alias. Run `another aliases install` to retry explicitly; PowerShell 7 users can pass `--shell pwsh`.

For local development, `make install` installs `another-dev` and tries to add both `a-dev` and `adev`, each pointing to `another-dev`. Conflicting names are skipped independently; `a` stays reserved for the released binary.

Homebrew 6 requires third-party taps to be trusted before it will load them, and
refuses the install otherwise. Older versions load the tap directly and treat
`brew trust` as an unknown command; skip that line on those.

When the default directory is missing from `PATH`, the install script persists
it in the current shell's startup file (`~/.zshrc` for zsh). The trailing
`export` also makes it available in the current terminal; that part must run in
the shell which launched the installer because a child process cannot change
its parent, whether the terminal is local or reached over SSH.

<details>
<summary><strong>Install fails with <code>undefined method 'run'</code></strong></summary>

The cask clears the download's quarantine attribute through `postflight_steps`,
which needs Homebrew 6.0.16 or newer. This error means the local Homebrew is
older:

```text
Error: Cask 'another' definition is invalid: undefined method 'run' for an instance of Homebrew::InstallSteps::DSL
```

Usually it is not a missing upgrade but a stuck one. If `brew update` has been
printing `Could not 'git stash' in /opt/homebrew`, it fetches the new version
and then aborts the merge, leaving the source behind — official casks fail the
same way with `undefined method 'command_wrapper'`. Check that
`/opt/homebrew` (`/usr/local/Homebrew` on Intel) holds no local changes worth
keeping, then reset and upgrade:

```bash
cd /opt/homebrew
git status
git reset --hard origin/HEAD
brew update
brew install nxxxsooo/tap/another
```

A tap you have already trusted stays trusted; no need to repeat `brew trust`.

</details>

<details>
<summary><strong>From source</strong></summary>

Go 1.25+:

```bash
go install github.com/nxxxsooo/another/cmd/another@latest
```

</details>

<details>
<summary><strong>Manual download</strong></summary>

Grab a `darwin`/`linux` `amd64`/`arm64` tarball — or a `windows` `amd64`/`arm64` zip — from [Releases](https://github.com/nxxxsooo/another/releases), verify it against `checksums.txt`, and put the binary on your `PATH`:

```bash
shasum -a 256 -c checksums.txt --ignore-missing
tar -xzf another_*_darwin_arm64.tar.gz
install -m 755 another ~/.local/bin/another
```

On Windows, extract `another_*_windows_amd64.zip` and place `another.exe` somewhere on `PATH` (the install script uses `%LOCALAPPDATA%\another`).

</details>

With `~/.local/bin` or your Go bin directory on `PATH`, run:

```bash
another
```

The first run opens a Charmtone setup screen. The top of the first page picks the interface language with `←→`: **Auto** (the default, which follows the terminal's locale), **English**, or **中文**. The page redraws as you press, so a wrong choice is visible immediately instead of after saving. Use `↑↓` to move, `Space` to enable or disable an agent, and `Shift+↑↓` to order agents across the source picker, target picker, and `providers` output, then press `Enter` to continue. The page offers the six continuously tested agents plus Crush, OMP, and CodeM in one flat list, with nothing selected on first run. Cursor, CommandCode, and Hermes appear only when already enabled in a saved configuration, so existing users can still turn them off. The second page picks an optional agent for AI title suggestions; it defaults to off. OpenCode, Pi, Antigravity, Qwen Code, Claude Code, Crush, OMP, and Grok Build each get a title adapter row when enabled. Press the row's key to allow another to install the adapter. The row shows the target file and its current state. Run `another setup` any time to change these choices.

Ghostty over SSH usually forwards `TERM=xterm-ghostty` without forwarding
`COLORTERM`. From `v0.13.3`, another recognizes that environment directly and
keeps the full-color interface while continuing to honor `NO_COLOR`.

From `v0.15.6`, the browser and setup recheck terminal dimensions and resend the full frame
every two seconds to repair stale cells and missed resizes, without clearing
the screen first. When the terminal supports focus reporting, returning to the
window immediately clears and redraws it; periodic redraws pause while it is
unfocused. Resuming the process also repairs the screen immediately. `Ctrl+L`
forces a redraw while preserving your input, selection, and open dialog.
Redrawing does not rescan sessions or refresh the index; use `s` for a data refresh.

### Update

```bash
brew upgrade another                     # Homebrew
curl -fsSL https://mjshao.fun/another/install.sh | bash && export PATH="$HOME/.local/bin:$PATH"  # script
go install github.com/nxxxsooo/another/cmd/another@latest                                      # source
```

On Windows the installer equivalent is (`another update` runs it for you when it can tell how you installed):

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://mjshao.fun/another/install.ps1 | iex"
```

You can also run `another update`; another chooses Homebrew, the install script, or source-update instructions from the running binary's location. Installed binaries do not follow the repository automatically.

## Use the TUI

```text
Enter     resume the selected session in its native agent
H         open the selected local OpenCode session in Herdr; keep another running
→         migrate the selected session to another agent
←         choose a source agent
↑ / ↓     move through sessions or picker items
Space     preview the conversation
f         switch between the current project and all projects
r         rename in the source agent's native title store; with sessions marked, retitle the whole set
Ctrl+L    redraw the screen without resetting your input or selection
Tab       accept the AI title suggestion, when one is configured and arrives
m         fork or move the session into another project directory
a         archive the current session (the whole marked set when there is one); press a again to archive the next
x / X     toggle one mark / mark a range or toggle the current page
d         delete after an explicit confirmation (the whole marked set when there is one)
u         undo the latest archive or reversible delete; Esc dismisses the offer
h         open the action history — what another archived, renamed or deleted, newest first; enter reverses one
/         search titles and normalized conversation text (`path:folder text` narrows to that subtree)
t / T     narrow / widen the window: 90 days → 30 → 7 → 3 → 48h → 24h → all time (rolling, by last message; the header always names it)
s         refresh the local index
Esc       close a picker or dismiss transient state
q         quit
```

From `v0.20.0`, rename and delete sit on `r` and `d`, and refresh moved to `s`. The earlier `Ctrl+R`, `Ctrl+D`, and `Ctrl+T` still work.

With `hc` and a running Herdr window, `●` marks an exact native OpenCode session ID reported by a live local terminal (checked at startup and on `s`). Uppercase `H` rechecks and focuses that terminal; you may still need to switch its internal OpenCode tab. If no live match exists, it opens the saved native session in a new tab in the active local space, or the first local space when the active space is remote. Missing tools, unavailable probes, and ambiguous matches report an error rather than launching a duplicate. Remote terminals and other agents are excluded; `Enter` is unchanged. No settings or hooks are installed.

When ghost-complete runs inside Herdr, resuming with `Enter` makes Herdr show the session's project folder. To return to the shell's own folder after the agent exits, add this line to `~/.zshrc` below the block that loads ghost-complete's shell integration:

```sh
(( $+functions[_gc_chpwd] )) && add-zsh-hook precmd _gc_chpwd
```

The interface language and the title language are separate settings, and their `auto` means different things: the interface follows the terminal's locale (`LC_ALL` → `LC_MESSAGES` → `LANG`, where a `zh` tag selects Chinese and everything else selects English), while a title follows the session it names. The CLI's `--help`, flag descriptions, and error messages stay English. The bridge sentence written into Pi when a migrated conversation ends on an assistant turn follows the interface language, and both wordings are recognized and stripped when the session is read back.

While the TUI runs it sets the terminal title to `another`, or `another setup` on the setup screen. On exit the title goes back to the working directory, and handing the terminal to another agent names that agent instead, so the tab always says what is actually running in it.

In command mode, full-width keys such as `ａ`, `／`, and `？` work as shortcuts. Text fields keep the characters you type.

On macOS, the TUI selects an ASCII keyboard layout when it starts, when you leave a text field, and when the terminal reports that it regained focus. Switch to your IME manually if you want it in a text field. The TUI restores the original input source on exit, including when it opens a session in another agent.

On Linux, `c` copies the resume command through `xclip`, `xsel`, or `wl-clipboard`. A headless box usually has none of them; another then says the clipboard is unavailable instead of reporting a copy that did not happen, and the command stays on screen to select by hand.

Migration shows the exact resume command first. Press `Enter` to hand the terminal to the target agent, `c` to copy the command, or `Esc` to keep browsing.

The TUI opens where you are: a Git repository reads as the repository plus every registered linked worktree, and a plain directory reads as itself and everything under it — the projects inside it are part of that one line of work. The header always shows the active scope (`this project` or `this tree`), and search keeps that scope; `f` toggles between here and all projects. A directory holding no session of its own stays empty rather than silently switching global. At the same window width, switching scope keeps the target button in place, with the session count centered in its reserved area.

One project is not one directory. When the listed sessions really do span several — worktrees, a monorepo's subtrees — a directory column appears: a chip in the path's own color, like the agent's, carrying the part of the path below the project root (`.worktrees/delete-undo`, `packages/api`, and the root's own name for a session that started there) so the shared prefix never costs the title its width. Column widths depend on the terminal alone, never on what is loaded: changing scope, filtering by agent, or paging leaves every column where it was, and a title or path that does not fit is cut with an ellipsis. A directory that no longer exists keeps its path and loses its color. With every session in one directory the column stays away. Under all projects the column reads a whole path instead: it is read against your home directory and keeps the last three segments, and when the column is narrower than that it drops the longest middle segments first — usually a generic name like `projects` — so the project's own name and the layer that owns it survive. Both the base and the count are settings; see Configuration and index.

Press `g` to cycle three views of that list: ungrouped, by date, by worktree. The footer names the one it landed on. Grouping is a view of the page already loaded — no reload, and the session under the cursor stays under it — and the cursor never rests on an open heading. A list holding one group is left ungrouped: a single band over everything names what every row already shares.

Press `z` to fold the group the cursor is in: its sessions go away, the band stays where it was and goes on saying how many it holds, with a `▸` in the gutter, and the cursor comes to rest on that band, drawn in the same column every other row uses so it stays visible. `z` again opens it and the cursor returns to the first session in the group. A fold is remembered by the group itself, so a walk through the grouping modes comes back to the same band still closed. Every group may be closed — a list of bands is a view of what is there — and the keys bound to a session (open, preview, retitle, delete) then do nothing rather than reaching for one that is not on screen.

By date, the list is banded into today, yesterday, earlier this week, earlier this month, and older. The bands are calendar days rather than 24-hour windows: 23:50 last night and 00:10 this morning are twenty minutes apart and belong to different days, which is the distinction "yesterday" is asked about. With the band carrying the day, the time column answers only what the band does not — how long ago inside today (`7m`, `13h`), the clock inside yesterday (`22:17`), the date further back (`Aug 1`). The column keeps its full width, so pressing `g` changes what the cells say and never where the title starts; only a phone-width terminal narrows it.

By worktree, each tree gets a heading in its own color, carrying the tree's name and how many sessions it holds, with its sessions beneath it; a session recorded in a subdirectory counts for the tree it sits in rather than starting a group of its own. Trees are ordered by their newest session, so the work you just left is still at the top, and inside a tree the order stays by recency. There the directory column keeps its place but drops what the heading already said: a session at its tree leaves the cell blank, and one below it shows only the part that differs, such as the `internal/tui` it actually ran in. Date bands leave that column alone, because a band of time says when, not where. All three views share one grid: switching between them moves no column.

The footer carries only the keys every session uses, ending in `?`. That opens the full keymap, filtered to what the selected agent can natively do — an agent without an archive is never offered one. On a terminal too short to hold the whole thing it scrolls rather than dropping keys.

On a terminal narrower than 64 columns — a phone reaching a machine over SSH — the rows give the title the cells the other columns can spare. With one agent selected the agent chip goes, since the header already names it; the message count drops its unit; under date bands the `MMDD｜` prefix goes, since the band places the session in time. The footer then spells out the selected session's full title over two lines, prefix included. Wider terminals keep the layout described above.

## @ mentions

Turn on `<agent> session @ mentions` on the second setup page, or run
`another integrations install claude-code opencode qwen --kind recall`. another
then registers its own MCP server (`another mcp`) with that agent, and the
agent reads this project's sessions — from every agent another indexes —
through it:

- **Claude Code** and **Qwen Code** list the most recent sessions of the
  project directly in their `@` picker. Pick one and the agent receives a
  bounded excerpt: the title, agent, and dates, then the opening and closing
  turns of the conversation (at most 24,000 characters).
- **OpenCode V2** lists skills but not MCP resources in its `@` picker
  ([anomalyco/opencode#61071](https://github.com/anomalyco/opencode/issues/61071)),
  so another also installs an `another` skill: `@another the webhook retry
  session` has the agent find that session and read the same excerpt.

OpenCode's recall integration also installs another's **`/ref` menu**. Press
`Enter` to open one optional multiline comment/send dialog: Enter sends,
Shift+Enter inserts a newline, Escape cancels. `Alt+P` cycles providers;
`Ctrl+A` switches between this project and all projects; across all projects,
`Alt+O` searches the projects and narrows to one, including its subdirectories.
`/ref <keywords>` searches message text as well as titles; `/ref --all [keywords]` starts widened.
The current session is hidden. References in a new
conversation wait for your first message; existing conversations continue.
With OpenCode's native slash completion, bare `/ref` first accepts the command;
press Enter again to open it, or type `/ref ` with a trailing space before Enter.
Install or refresh this menu after upgrading with
`another integrations install opencode --kind recall`.
`●` marks sessions currently busy according to OpenCode itself; `Ctrl+W`
watches or unwatches an OpenCode session, whether idle or busy. `盯` marks
members supervised by the current conversation. Any OpenCode session on the
connected shared server can be watched; other agents can only be referenced.
Cross-project watching asks permission first. The server plugin stores groups
in its plugin storage for that server instance, surviving TUI/plugin reloads,
and delivers queued watch cards on busy-to-idle, permission/question waits,
and errors. Cards are reports, not user instructions, and point to
`another context <id> --provider opencode --all` to read the member's content.
Deleted supervisors and members are pruned. Watching needs no Herdr or open
terminal; standalone OpenCode servers have separate watch groups and events.
See [the reference/watch design](docs/ref-and-watch.md) for keys and delivery details.

OpenCode Desktop has `/ref` too: a searchable list with a this-project/all-projects
scope, a provider filter, a project filter across projects, `●` for running sessions, and an eye button that
watches or unwatches an OpenCode session. Enter in the filter quotes the
highlighted session; ⌘Enter or **Search messages** runs a full-text search. The
pick opens a comment step headed by that conversation's current title, with its turns in a preview that opens at the latest (⌘Enter attaches, Esc goes back); Shift+Enter, or a row's quote button, quotes without a comment; the quote lands
above the composer, your comment is inserted into it and the composer takes focus;
nothing is sent until you send your own message. When Desktop is connected to other
OpenCode servers, the scope select lists them too: choose one to quote its
conversations, with nothing to install there. Full-text search and watching stay
on the conversation's own server. In Desktop, `/ref` needs an
existing conversation, and Desktop asks you to enable the another sessions plugin
the first time it loads.

When you continue recalled work from a different directory, the recall skill
moves the current OpenCode session to the excerpt's original `Project:` directory
and reads its `AGENTS.md` before continuing. Other agents ask you to `cd` there
and restart. If continuing the work versus consulting it is unclear, it asks first.

The server is scoped to the project it starts in — the repository and its
worktrees, or the directory and what is below it — and a session from any
other project reads as not found. It is read-only and offers no tools;
watching does not expand MCP scope.
Claude Code registers it through its own `claude mcp add --scope user`;
OpenCode and Qwen Code get one entry in their configuration file, written
without disturbing comments, order, or formatting, and removed exactly by
`another integrations remove --kind recall`. Whatever you mention is sent to
the model the agent uses.

The same excerpt is available on the command line:

```bash
another context <session-id>                       # bounded Markdown excerpt
another export <session-id> --format markdown -o - # the whole transcript
```

## Relocate

Same agent, different working directory: a worktree you just created, a repository that moved, or work that belonged in the project next door all along. Press `m` and type the target directory — the box suggests this repository's worktrees, completes the path you are typing, and offers directories you have recently worked in; `↑↓` highlights one and `→` or `Enter` puts it in the box. `Tab` chooses between two readings:

- **Move** (the default): the session itself changes directory, and the old one no longer has it.
- **Fork:** the original stays where it is, and the target directory gains a session you can continue.

The CLI defaults to move; pass `--fork` to keep the original. Existing `--move` calls still work, but `--move` and `--fork` cannot be combined. The TUI opens on move every time unless any selected session cannot move, in which case only fork is offered.

This is not a migration. Migration rewrites the conversation through a portable format, and tool calls and reasoning are dropped in that step. Relocation runs each agent's own native operation and keeps the content intact: OpenCode V2 calls the official `fork` and `move` endpoints, and Pi copies its own session file line for line, rewriting only the `id` and `cwd` in the header. An agent with no verified native contract reports the action as unsupported rather than passing a rewrite off as a move.

Every relocation is read back before it is reported: OpenCode V2 compares the directory in the session's own row, Pi compares a content digest. An OpenCode V2 session that is mid-turn takes the move into its own queue and applies it when the running turn ends; another reports that move as queued rather than failed, and the list shows the new directory once it lands. Move deletes the original only after the new file verifies, and a fork that cannot be created leaves nothing behind in the source directory. By default the target directory has to exist — a mistyped path should fail immediately instead of producing a session that points at nothing. When the directory genuinely is not there yet (a worktree you are about to open), press `Enter` a second time in the TUI to create it, or pass `--create` on the command line.

Once anything is marked, `m` to relocate, `a` to archive, `d` to delete, `r` to retitle, `c` to copy resume commands, and `→` to carry to another agent all act on the marked set. Mark a session with `x`, move the cursor, and press `X` to add the range, including both ends. The cursor becomes the new anchor; without a visible anchor on a different row, `X` marks or clears the current page. Press `m` to relocate the set: sessions whose agent cannot relocate are skipped and counted before you confirm. Each session still goes through its own native operation, so one failure does not stop the rest; failed rows keep their marks, and another `m` retries only those. The command-line form is `another relocate <id> <id>... --to-dir <path>`.

## Agents

Released OpenCode V2 and retained V1 history share one `opencode` provider. another writes new migrations to released V2 by default while continuing to read the V1 `session` schema and `opencode2.db` files left by early side-by-side installations. Lists, filters, and setup show one OpenCode; resume, rename, archive, relocate, and delete dispatch according to each session's real store and capabilities. Existing `opencode2`, `open-code-2`, and `o2` configuration values map to `opencode` without moving or rewriting an agent-owned database.

OpenCode V2 sessions must finish their current turn before you can archive them. Children of archived sessions stay hidden from the default list.

The continuously tested set is **Pi, OpenCode, Claude Code, Codex, Antigravity, and Qwen Code**; these six enter every release regression pass. Crush, OMP (oh-my-pi), and CodeM are offered in setup and covered by automated tests, without promising a full end-to-end maintainer check on every release. Grok Build is a compatibility adapter too. `grok` CLI/TUI sessions, in both the public build's `sessions/` layout and the unified build's `agent-host/` one, support browse, search, preview, resume, rename, delete, and migration both ways; desktop app sessions live in a separate store and support browse, search, preview, and migration out only; archive is supported for neither. Cursor, CommandCode, and Hermes keep their adapters for existing configurations, but setup no longer offers them to new users. First-run setup does not auto-select agents from detected binaries or stale local data; the user chooses what another indexes and exposes.

From `v0.15.8`, an agent data-root environment variable (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `QWEN_HOME`, …) that points directly inside the system temp tree falls back to the real user home. Tools that sandbox one agent run — a memory plugin launching Claude Code to tidy sessions is the known case — use a throwaway temp directory as the agent's home, your settings and hooks copied in with it; when such a session ends, another invoked from inside that hook inherited the sandbox as the real root, which replaced the whole session list with the tool's own machine sessions and left rows that could not be deleted. A sandbox directory is no longer taken for a real data root; deliberate relocations through these variables keep working, and a list polluted by earlier runs is restored by one `another index rebuild`.

The session list marks each agent with a fixed-width color chip. Agent names differ by up to nine characters, and set as words they leave a ragged column where a short name reads as a lesser agent and every row starts its title somewhere else. The source and target pickers show the chip next to the full name, which is where this table is read from.

| Agent | Provider ID | List tag | Native resume | Rename | Archive | Relocate | Delete |
|---|---|:---:|---|:---:|:---:|:---:|:---:|
| Pi | `pi` | `PI` | `pi --session <file>` | ✓ | — | ✓ | ✓ |
| Codex | `codex` | `CDX` | `codex resume <id>` | ✓ | ✓ | — | ✓ |
| Claude Code | `claude-code` | `CLA` | `claude --resume <id>` | ✓ | — | — | ✓ |
| Cursor | `cursor` | `CUR` | `cursor-agent --resume <id>` | — | — | — | ✓ |
| OpenCode | `opencode` | `OPC` | `opencode --session <id>`; old isolated stores retain `opencode2` | ✓ | ✓ | V2 sessions | ✓ |
| CommandCode | `commandcode` | `CMD` | `commandcode --resume <id>` | — | — | — | ✓ |
| CodeM | `codem` | `CDM` | `codem --resume <id>` | ✓ | ✓ | — | ✓ |
| Hermes | `hermes` | `HRM` | `hermes --resume <id>` | — | ✓ | — | ✓ |
| Qwen Code | `qwen` | `QWN` | `qwen --resume <id>` | ✓ | ✓ | — | ✓ |
| Antigravity | `agy` | `AGY` | `agy --conversation <id>` | ✓ | — | — | ✓ |
| Crush | `crush` | `CRS` | `crush --session <id>` | ✓ | — | — | ✓ |
| OMP | `omp` | `OMP` | `omp --resume <id>` | ✓ | — | — | ✓ |
| Doubao | `doubao` | `DOU` | `doubao --resume <id>` | ✓ | ✓ | — | ✓ |
| Grok Build | `grok` | `GRK` | `grok --resume <id>` | CLI sessions | — | — | CLI sessions |

Doubao is an opt-in, cloud-backed compatibility provider for shared desktop Work and CLI sessions. With a desktop client it authenticates through the macOS desktop profile; on a CLI-only machine it goes through the signed-in CLI (no archive in that mode). Resume requires the CLI. Native cloud rename, archive, and permanent delete are supported, and CLI sessions read working directories from `doubao --list --all --json`. For automatic naming in both clients, configure a title model, then run `another title-policy doubao --enable --background`. The listener reacts to native turn-completion log events, without periodic polling. See [Doubao setup and limitations](docs/providers.md#doubao).

A dash means that agent has no verified native contract for the operation. Rename, archive, relocate, and delete change the corresponding agent's native state rather than an another-only marker; `another` shows only operations the selected agent actually supports and does not keep private state that disappears on refresh.

CodeM looks sessions up by a hash of the literal working directory. When a directory moves or an old path becomes a symlink, another uses CodeM's own `LINCO_SESSIONS_ROOT` to give it a resume bridge exposing only the original project-hash directory. No JSONL is copied or moved, and a same-ID session in another project is never exposed to CodeM.

Per-agent behavior worth knowing before you rely on it — which deletes can be taken back, Codex's native titles and its subagent threads, child sessions, and sessions whose directory is gone — is in [`docs/providers.md`](docs/providers.md).

Check the local installation:

```bash
another providers
another providers doctor
```

## AI title suggestions

`v0.30.2` gives single and bulk rename the same failure details: an empty reply, a reply outside the title format, or the command’s exit status and diagnostic. An explicit `KEEP` leaves automatic naming alone and tells you the model chose to keep the title during a manual review.

`v0.30.1` restores OpenCode V2 title suggestions on Windows when `opencode` or `opencode2` resolves to a `.cmd` launcher. The complete prompt travels through stdin, preserving the launcher’s configuration. Batch review counts empty or invalid suggestions as failed and shows the reason; a valid suggestion matching the current title is unchanged.

`v0.15.9` fixes missing title suggestions when Qwen Code is selected on Windows. The complete prompt now travels through stdin, avoiding npm's `qwen.cmd` truncating the title rules and session content at the first newline. Your configured account and model are reused; run `another update` to upgrade.

When setup names an agent, `r` opens the rename box on the original title and asks that agent, in the background, for one title using another's own fixed contract: `MMDD｜动作｜对象 状态` in Chinese or `MMDD｜Action｜object state` in English, such as `1210｜Fix｜Go2 403`. It does not depend on a Skill. The date comes from the indexed creation time converted to `Asia/Shanghai`, never from the model. The model does not read the whole session: the opening messages set the intent and the last few say what the session turned out to be, while the middle never reaches the prompt; per-message and total caps keep the prompt small. Suggestions that miss the contract, arrive after the box closes, or fail outright are discarded without touching what you typed. The agent runs in a throwaway directory, so your project's own instructions never reach it.

The second setup page picks the agent and the language; `Enter` opens a third page for the model. That list comes from the agent's own CLI (`pi --list-models`, `agy models`), typing filters it, the first row leaves the choice to the CLI, and the last row still accepts a name typed by hand. From `v0.15.7`, OpenCode is asked through its own server (`/api/model`) — the catalog its `/models` command shows inside the client, custom providers from your `opencode.json(c)` included — and falls back to `opencode models` on a build without that endpoint. That subcommand was the old source, and it has to resolve a catalog for the directory it was started in: another probes from a throwaway temporary directory, so what came back was the half-resolved state — nothing, then all of models.dev, with your own providers never reached. Claude Code and Qwen Code have no listing subcommand, but their headless control protocols return the catalog available to the current configuration; another sends only control requests, with no prompt or model call. Codex exposes nothing to ask, so it goes straight to typing with the reason shown — a guessed list of model IDs would only fail later, at rename time.

The second setup page picks the title language with `←→`, independently of the interface language on page one: **Auto** (default), **English**, or **中文**. Auto uses Chinese when the first meaningful user message contains a Han character and English otherwise. The date and `｜` separator are identical in every language, and the nine actions map one to one: 设计/Design, 构建/Build, 迭代/Iterate, 修复/Fix, 维护/Maint, 发布/Ship, 文档/Doc, 提问/Ask, 检查/Check. Exactly two words follow the action: the object is the concrete artifact being worked on, and the state is the word that tells this session apart from others on the same object; when one word is not enough, two are joined into one. A title this short stays readable in a narrow sidebar.

A batch delete offers no single-step undo — the one-step offer restores a single session, and one row coming back without its neighbours is not the state you had. Each session another can snapshot, however, is listed in the action history (`h`) and can be restored from there one at a time while its bytes are kept; the confirmation states the count before anything is deleted. The history keeps the newest fifty deletes for thirty days: past that a delete stays listed but is marked no longer recoverable, and its bytes are gone from disk.

For more than one title at a time, mark sessions with `x` or `X` and press `r`. A row that fails transiently — a timeout, a rate limit, a CLI that died once — is retried once after two seconds; a missing CLI, an agent that cannot generate titles, or a session without a creation date fails straight to the review page, because a second attempt would print the same line. On the review page `r` re-runs the rows that failed or were cut short by `esc`, keeping the suggestions that already landed. Rows that fail during apply keep their marks, so `r` retries exactly those.

The batch header names the agent, model, and language this run uses, and `m` opens the same picker setup uses.

Codex and Antigravity keep a native session for each headless title run. Claude Code and CodeM disable persistence with `--no-session-persistence` and `--no-session`, respectively. Claude Code also disables slash commands so session content cannot invoke a command or skill. OpenCode titles come from its sessionless generation endpoint and leave no session or project entry; Windows, and an OpenCode without that endpoint, still use a temporary session that is deleted afterwards, while its project entry stays. another identifies leftovers by the title prompt marker or an `another-titler-*` directory. When neither identifies an Antigravity session, it checks the prompt of short sessions only. Refreshing removes previously indexed leftovers from another's index, not from the native store.

Once generation finishes or is cancelled, `m` swaps the model for this batch only — empty means that CLI's default — and `Enter` re-runs the same sessions on it. The override is never written back to config: a cheap model for forty old sessions should not become the default for the next single rename.

OpenCode V2 can enforce the same contract during its native first-title request without a second model call. On OpenCode 2.0.4, the adapter uses the `title` hook to include the session creation date before the first title is saved, rather than relying on a later rename event to add it. The adapter ships inside the another binary: turn on the `OpenCode title plugin` row on the second setup page, or run `another integrations install opencode`, and another writes the plugin into OpenCode V2's `plugins/another-title-policy/` and records what it wrote. It writes that one directory and never edits your `opencode.json(c)`, because OpenCode V2 discovers the directory on its own. After upgrading another, check `another integrations status opencode`, then run `another integrations install opencode` to update the installed plugin (or revisit setup); files you have edited are never overwritten. Source and details are under [`integrations/opencode2-title-policy/`](integrations/opencode2-title-policy/). Pi works the same way: another ships an extension of its own, turned on by the `Pi title extension` row on the second setup page or by `another integrations install pi`, and written into Pi's `extensions/another-title-policy/` — Pi discovers that directory itself, and another never edits your `settings.json`. The extension generates no titles: when a turn settles (`agent_settled`) it calls `another rename --auto`, so the policy, the language, and the title agent all stay in the binary. Source is under [`integrations/pi-title-policy/`](integrations/pi-title-policy/). Antigravity ships its own adapter too: turn on the `Antigravity title hooks` row on the second setup page, or run `another integrations install agy`, and another merges a Stop hook group into Antigravity's shared `hooks.json` (`~/.gemini/config/hooks.json`; groups written by other tools are preserved byte for byte). At the end of an idle turn the hook calls `another rename --auto`, so the policy, the language, and the title agent all stay in the binary. Hooks fire only in interactive sessions (`--print` runs no hook events at all); while a continuation is queued the rename waits for the next idle turn, and if `another` is not on PATH the failure lands only in Antigravity's own log. Source and details live in `internal/integrations/agy.go`. Qwen Code ships its own adapter as well: turn on the `Qwen Code title hooks` row on the second setup page, or run `another integrations install qwen`, and another merges an `another-title-policy` Stop hook into Qwen Code's shared `settings.json` (`~/.qwen/settings.json`; every other setting and hook keeps its value, though the file is rewritten as indented JSON with sorted keys). At the end of an idle turn the hook invokes a detached `another title-policy qwen` runner so interactive turns never wait on naming, syncs `.title.json` sidecars alongside the transcript, and preserves user-set off-chain `custom_title` entries. Source and details live in `internal/integrations/qwen.go` and `internal/cli/qwen_title_hook.go`. Crush and OMP (oh-my-pi) also ship title adapters: turn on their setup rows or run `another integrations install crush` / `another integrations install omp` to register Crush's detached `TurnEnd` hook in `crush.json` or install OMP's `another-title-policy` extension (`agent_end` via `--suggest`, `pi.setSessionName`, and `--mark`); OMP renames sync the 256-byte Line 1 slot, `title_change` event stream, and `history.db` `session_titles`. Source and details live in `internal/integrations/crush.go`, `internal/integrations/omp.go`, and `integrations/omp-title-policy/`.

Claude Code applies the title policy at session exit. Enable **Claude Code title hook** on page 2 of `another setup` or run `another integrations install claude-code-title-policy`. This adds a `SessionEnd` hook to Claude Code's `settings.json`, upgrading the old script entry in place and preserving other settings and hooks. The hook runs in the background and saves titles in Claude Code's native `custom-title` record. Titles set by hand are kept. See the [hook guide](integrations/claude-code-title-hook/). Grok Build applies the same policy after each completed turn: run `another integrations install grok` (see [Grok Build](docs/providers.md#grok-build)). Codex has no stable native title-policy surface yet and remains managed through another.

Titles these adapters write follow the session instead of freezing after the first turn. A title another wrote is reconsidered when the session has activity on a later day (picking it up again tomorrow), when it has gained three user turns since the title was written, or when you return to it after at least an hour of silence. The model then weighs the latest turns and either keeps the `Action｜object state` or replaces it. The `MMDD` prefix follows the latest activity, so an old session resumed today reads as today's work; the creation date stays in the list's columns. Turns that meet none of these conditions cost no model call. A title set by hand is always kept: another remembers the last title it wrote, and a title that differs from it was changed by someone else and is never touched again; clearing it hands the session back to automatic naming. Titles an earlier release wrote as `MMDD｜Type｜Topic` are renamed into the current shape the next time their session has activity, as long as another still owns them; one that already fits the current shape, or was changed by hand, is left alone. Pi, Antigravity, Crush, Claude Code, and Grok Build go through `another rename --auto --if-stale` (Qwen Code triggers the same policy via detached `another title-policy qwen`), which records those titles under `title-marks/` in another's config directory; the OpenCode plugin and OMP extension follow the same stale/manual rule using plugin storage and `title-marks/` respectively. Claude Code's hook fires only at SessionEnd, so its titles update each time a session exits. Hooks installed by earlier releases still pass `--skip-conforming`, which keeps working as `--if-stale --replace-native`; rerun setup or `another integrations install` to replace them.

`v0.26.2` fixes spurious automatic-title hook warnings: when the title model has no suggestion, such as after an opening of just `test`, `--if-stale` keeps the native title and exits successfully. A later idle turn can try again. Actual model/command failures and Doubao's required first-title failures still surface as errors. Upgrading the binary is enough; existing hooks need no reinstall.

OpenCode also retries provisional titles after a failed title request, with a persisted retry limit and one processing instance per location. Screenshot-only openings can use attachment metadata and the assistant's explanation when the turn finishes. Diagnostics are written to `~/.local/state/another/opencode-title-policy.log` (or the corresponding `XDG_STATE_HOME` path); see the [adapter guide](integrations/opencode2-title-policy/).

The OpenCode title plugin requires **OpenCode 2.2.5 or newer**. The first title is OpenCode's own title request: the plugin only swaps in the dated policy prompt from the `title` hook, so the request runs on the `title` agent's model and variant and usually lands final. Repairs, corrections, and refreshes call `session.generate` on the session itself; the `generate` hook strips that request to the title prompt alone (about 1.5 KB), with no agent instructions, conversation history, or tool definitions. It runs on the session's model through every session authentication and gateway-routing hook, and creates no extra session. If your title model rejects the low reasoning variant OpenCode picks for it, pin a variant in `agents.title.model`. After upgrading, run `another integrations install opencode` to refresh the plugin.

OpenCode title suggestions require a V2 CLI with archived-run and session deletion support (verified on 2.3.2). another reuses one empty cache directory and gives each session an explicit title so OpenCode skips auto-titling. Sessions start archived and another attempts to delete them on success, failure, or cancellation. A deletion failure is reported as a suggestion error. Reusing the directory avoids creating a project per run. Native sessions and projects from older versions are left untouched.

## CLI

```bash
# Browse and search
# list, search, show, and context read the current project (the repository and
# its worktrees, or this directory and below); --all reads every project.
another list [--provider ID] [--project PATH] [--all] [--limit N] [--json] [--refresh]
another search "query" [--provider ID] [--project PATH] [--all] [--limit N] [--json]
another show <session-id> [--provider ID] [--limit N] [--all]
another context <session-id> [--provider ID] [--all]   # bounded Markdown for an agent to read
another tui [<session-id>] [--provider ID]   # the browser; with an ID, it opens that session's preview (any project), esc for the list

# Move a session
another migrate <session-id> --to <provider> [--from ID] [-y]
another migrate <session-id> --to codex --context full -y
another resume <session-id> --to <provider> [--from ID]

# Relocate (same agent, another project directory)
another relocate <session-id>... --to-dir <path> [--from ID] [--fork | --move] [--create] [--dry-run] [-y]
another relocate <session-id> --to-dir ../feature-worktree --create -y

# Rename (written to the agent's own title store)
another rename <session-id> --title "0908｜Build｜title policy" [--from ID]
another rename <session-id> --auto [--dry-run]   # ask the configured title agent

# Delete (the agent's own native delete)
# --yes, --json, or no terminal requires --provider and full ids
another delete <session-id>... [--provider ID] [--dry-run] [--yes] [--json] [--refresh]

# Portable backup
another export <session-id> -o session.another.json
another export <session-id> --format markdown -o -    # readable transcript
another import session.another.json --to <provider> [--context MODE] [--dry-run] -y

# Configuration and index
another setup
another integrations                      # adapter status
another integrations install [agent...]  # install or update adapters; no agent means all
another integrations remove [agent...]
another integrations install claude-code opencode qwen --kind recall  # @ mentions
another mcp                               # MCP server agents launch for @ mentions
another index update
another index rebuild

# When a project moves
another paths
another paths link <old-directory> <new-directory>
another paths unlink <old-directory>
```

The configuration file is `~/.config/another/config.json`:

- `ui.path_base` — the directory the path column is read against under all projects. Defaults to your home directory (`~`); set it to a workspace root such as `~/Documents/sync` and the column shows only that line's own layers.
- `ui.path_depth` — how many segments that column keeps. Defaults to `3`; 1–8 are accepted.
- `ui.recent_days` — list only sessions whose last message is this recent. Defaults to `90`; `0` means no window. It is a **display** range: older sessions stay indexed, and pressing `t` or lowering the number shows them again. Nothing is deleted and no agent's store is rescanned.
- `ui.last` — the view another writes when the browser closes (the agent filter, project/all scope, the `t` window, the `g` grouping), so the next launch opens the same way. Written by another, not edited by hand; remove it to fall back to the defaults derived from the current directory.
- `ui.theme` — `auto` (default) picks light or dark from the terminal's background; `light` and `dark` fix it. Terminals that do not report a background, tmux among them, are treated as dark, so set it there. Changes apply on the next launch.
- `ui.input_source` — `auto` (default) enables automatic input-source switching on macOS. Set it to `off` to keep manual control. Full-width shortcuts work on every platform in either mode.

A session belongs to the directory it **started** in. Agents record their working directory on every turn, so moving into a subdirectory, a temporary path, or another repository mid-session does not change the owner; project filtering then covers a directory together with everything below it, and every registered worktree of a Git repository.

After a project is renamed or relocated, its earlier sessions still point at the directory the agent recorded. `another paths` lists those directories with checkable candidates — a live path that shares a provider storage folder with the missing one, or an existing directory ending in the same path segments — and `another paths link` records your decision and re-projects the index. The directory the agent wrote is kept as evidence, so `another paths unlink` restores it.

`--json` makes `list` and `search` emit machine-readable records. Child agent sessions are hidden by default; `--include-subagents` includes them. An Antigravity run that another tool launched counts as a child of the launching session when its first prompt carries the [delegation marker](docs/providers.md#child-sessions).

Codex Guardian reviews stay hidden by source metadata even when they have a native name. ChatGPT-backed project directories show their native project name in the browser when an unambiguous local mapping exists; otherwise they keep the path. Names are searchable, and JSON summaries include an optional `project_label`; `project_path`, path-based filters, and native session records remain unchanged.

Context modes:

- `auto` keeps all cleaned turns when they fit and otherwise selects recent working context;
- `full` preserves every cleaned user/assistant turn even when the destination may compact or reject it;
- `recent` always creates a bounded recent-context view.

## What crosses the boundary

`another` preserves ordered user and assistant text, timestamps when the target supports them, the project directory, title, and a migration marker used for deduplication and verification.

Provider-specific reasoning signatures, tool calls, tool results, images, and system records do not have portable equivalents and are excluded. The original source session is untouched by migration.

OpenCode writes through the released V2 import/API surface by default. An early isolated `opencode2` store retains its matching V2 entry point, while V1 is history-only compatibility. Current Codex Desktop titles come from native `threads.name` metadata; rename uses the installed Codex CLI's `thread/name/set` API and verifies it with `thread/read`. Older stores without that metadata retain their native title catalogs. Pi writes complete assistant records with explicit transport metadata and zero-valued usage for reconstructed history.

## Safety

- Every migrated target is reloaded and content-verified before success is reported.
- Failed verification removes only the artifact created by that migration.
- `d` defaults to **Cancel** and shows the provider, title, project, and full session ID.
- The delete confirmation states whether that agent's delete can be undone, and an undo is offered only where the same session comes back — never as a re-rendered copy.
- Relocation defaults to move except for fork-only sessions; it deletes the original only after the new location verifies. To keep the original, select Fork in the TUI or pass `--fork` on the CLI.
- Exactly identified active sessions are protected from rename, archive, relocate, and delete.
- The configuration directory is mode `0700`; configuration and SQLite index files are mode `0600`.
- Disabling an agent in setup removes only its local index rows, never its native sessions.
- Title suggestions borrow an agent CLI you already authenticated; `another` stores no API keys of its own.
- A suggestion is only ever a suggestion: it is shown next to the rename field, and the rename still needs `Tab` and `Enter`.

## Development

```bash
git clone https://github.com/nxxxsooo/another.git
cd another
make build
go test ./...
go test -race ./...
go vet ./...
golangci-lint run ./...   # brew install golangci-lint
```

Contributor guides:

- [`CONTRIBUTING.md`](CONTRIBUTING.md) — the development loop, what must pass, and what a pull request should carry.
- [`docs/architecture.md`](docs/architecture.md) — layout, data flow, index schema, digests, and the safety rules.
- [`docs/adding-a-provider.md`](docs/adding-a-provider.md) — how to adapt one more agent.
- [`docs/providers.md`](docs/providers.md) — per-agent behavior behind the capability table.

Regenerate artwork. The rasterized wordmark is checked in, so an ordinary build
never needs a font installed:

```bash
./scripts/render-readme-assets.py                                  # TUI preview SVG
python3 ./scripts/render-motion-banner.py                          # identity banner; Pillow and ffmpeg
python3 ./scripts/render-goodbye-gif.py                            # goodbye GIF; Pillow
python3 ./scripts/render-logo-face.py > internal/tui/logo_face.go  # landing wordmark bitmap
python3 ./scripts/render-mark-transparent.py                       # transparent mark, derived from the master; Pillow
```

## The name

The literal meaning comes first: every session, in any agent — keep the session, continue in **another** one.

The name is also a quiet nod to [*Another*](https://www.pa-works.jp/works/another/), the 2012 mystery-horror anime from P.A.WORKS based on Yukito Ayatsuji's novel. Its idea of an extra presence whose identity is hard to distinguish became a secondary metaphor for migrated sessions: the same conversational identity appears somewhere else, in another native form. This is conceptual inspiration, not an affiliation or a visual adaptation; the project does not reuse the series' logo, characters, or artwork.

## Acknowledgements

`another` began as a fork of [CyrusSE/agenthop](https://github.com/CyrusSE/agenthop) and is distributed under the MIT License. It now has its own module path, provider contracts, TUI, setup flow, and release surface.

## Star History

<a href="https://www.star-history.com/?repos=nxxxsooo%2Fanother&type=date&legend=top-left">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=nxxxsooo/another&type=date&theme=dark&legend=top-left" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=nxxxsooo/another&type=date&legend=top-left" />
    <img alt="another Star History chart" src="https://api.star-history.com/chart?repos=nxxxsooo/another&type=date&legend=top-left" />
  </picture>
</a>

## License

[MIT](LICENSE)

<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/tui-goodbye-static.png">
    <img src="docs/assets/tui-goodbye.gif" width="500" alt="The pixel-art another wordmark printed on exit. A mint copy tears into horizontal bands as it slides in from the right, then settles just below and behind the violet face.">
  </picture>
</p>

<p align="center">
  <sub>Quitting leaves this in your scrollback. Handing the terminal to another agent does not.<br>
  <code>ANOTHER_NO_MOTION=1</code>, <code>NO_COLOR</code>, <code>CI</code>, and pipes get the still frame.</sub>
</p>
