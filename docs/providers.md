# Provider notes

中文版：[`providers.zh.md`](providers.zh.md)

The capability table lives in the [README](../README.en.md#agents). This page explains the cells that surprise people, and the per-agent behavior behind them.

## What a dash means

A dash means that agent has no verified native contract for the operation. Rename, archive, relocate, and delete change the corresponding agent's native state rather than an another-only marker; `another` shows only operations the selected agent actually supports and does not keep private state that disappears on refresh.

Antigravity's archive is one of those dashes: its storage has no archived state at all — the annotation file carries a title and nothing else, and the legacy summaries table has no column for it — so filling that cell would mean `another` remembering it alone, and the cell stays a dash.

## Whether a delete can be taken back

It depends on who owns the session, and the confirmation says which case you are in before you commit.

- **Claude Code and Pi.** The session is one file, so `another` holds those exact bytes and `u` writes them back: same session ID, same path, same modification time, and the agent resumes it as if it had never gone.
- **OpenCode V2.** The server owns the deletion. Pushing the conversation back through its API would create a new session with a new ID, which is a copy rather than an undo, so there is none and the modal says so. V1 history shares the OpenCode list but keeps its own native capabilities.
- **Antigravity.** A session is not one file but a whole brain directory beside a trajectory database, often tens of megabytes, and `another` will not hold that many bytes in memory waiting for second thoughts, so there is no undo there either.
- **Qwen Code.** A session is a transcript plus the sidecars that belong to it and the backups of every file it edited, so the same reasoning applies and the delete is final.
- **CodeM.** A session is a transcript plus the working directory CodeM keeps beside it for that session's scratchpad and tool results, so the same reasoning applies and the delete is final.

The offer lasts only as long as the list. `another` keeps no trash directory of its own, `Esc` gives it up on the spot, and a path the agent has since written to again is never overwritten.

## Deleting from the command line

`another delete <session-id>...` is the non-interactive form of `d`, with the same native delete and the same action history. In a terminal it lists what will go and asks; only `y` or `yes` agrees. Without that prompt (`--yes`, `--json`, or no terminal) it needs `--provider` and full session ids, and deleting also needs `--yes`. `--dry-run` runs the same checks and changes nothing. Each session is reported as `deleted`, `would-delete`, `refused`, `not-found`, or `failed`; one failure does not stop the rest, and the exit status is non-zero if any was not deleted. A session deleted without a history entry carries a `warning`.

Both `d` and `another delete` refuse a session that may be in use:

- the running session and its parents;
- **OpenCode V2**: the session or any child of it with a turn running in the shared service, or when the service cannot be asked;
- **Claude Code**: a session that a live process records as open in `sessions/<pid>.json`;
- **Pi**, and Claude Code builds that keep no such record: a transcript written in the last 5 minutes. A Pi session left open and idle for longer is not detected: Pi keeps no record of it and hides its arguments from the process list, so close it before deleting;
- **Qwen Code, Antigravity, OMP**: a session their own lock or runtime record marks as open.

Pi and Claude Code deletes also check that the indexed file still holds that session and, with symlinks followed, still sits inside the agent's store.

OpenCode deletes a session's child sessions along with it. Other agents remove only the session named, and a child they leave behind is listed on its own.

History keeps the newest 50 delete snapshots for 30 days, so deleting more than 50 Claude Code or Pi sessions at once evicts the earlier ones, including ones from the same run.

## Claude Code

**Titles update at session exit.** Enable **Claude Code title hook** in `another setup` or run `another integrations install claude-code-title-policy`. The hook runs the title policy in the background and preserves titles set with `/rename`. See the [hook guide](../integrations/claude-code-title-hook/README.md) for status, removal, and logs.

## Codex

**Native title authority.** Current Codex clients persist the displayed name in `threads.name`, exposed as `thread.name` by the app-server API. The older `title` and `preview` columns and `session_index.jsonl` can disagree with that name. Another reads native names first and includes each name in its session's refresh fingerprint, so a rename is detected even when the transcript is unchanged. Unrelated database writes do not re-index every transcript. A store from before the native name column still uses its legacy catalogs.

**Verified rename.** Rename requires an installed `codex` CLI with app-server support. Another starts a short-lived metadata service, calls `thread/name/set`, then requires `thread/read` to return the requested name for the same session. It does not edit the SQLite title fields, legacy catalogs, or Electron state itself. Native rejection or a failed readback is reported as an error. A successful readback verifies persistence; an already-open Desktop window may still need to reload its thread list. Regular cloud ChatGPT conversations and automatic ChatGPT title enforcement are not yet supported by this adapter.

**Subagent threads.** The forks Codex Desktop spawns from a parent thread record their answers only as `event_msg`, never as the mirrored `response_item`, and their only user-role record is injected plugin transport. Those sessions open and migrate like any other. Having no prompt of their own, they are named after the subagent identity Codex recorded, such as `api_definitions · Wegener the 9th`.

**Guardian reviews.** Source metadata `{"subagent":{"other":"guardian"}}` identifies internal action reviews. A native name does not make these user conversations: the browser, default lists, searches, and counts exclude them. `--include-subagents` includes them without changing their titles or native records. A normal conversation titled `Guardian review` is not hidden.

**ChatGPT project names.** For working directories under `.chatgpt-projects/g-p-*`, the browser uses names associated with roots in Codex's native `projects` / `project_roots` tables, falling back to the desktop's `local-projects` catalog. Child directories retain their relative suffix. Missing or ambiguous names leave the path visible; names are never inferred from conversation titles. Names are searchable and available as optional `project_label` metadata in JSON summaries. Group identity, path filters, directory actions, and resume still use the real `project_path`. Metadata-only changes are picked up by the next index refresh.

**Message counts.** Codex writes each turn to a rollout up to twice, and the message count in the list used to count both halves. That number now matches what the session actually opens with, so a Codex session's count can drop after this upgrade. The index re-summarizes Codex once on the first run after the update; nothing has to be rebuilt by hand.

## Qwen Code

**Archive is a move.** Qwen Code has no archived flag in a transcript; it keeps archived sessions in an `archive` directory inside the project's own `chats` directory, and its session list reads the two directories as the two states. `another` archives by making that move, sidecars included, so an archived session leaves both lists together and unarchiving brings back the same file rather than a copy.

**Delete clears the whole session.** The transcript in whichever state holds it, the worktree, pull request and prompt-ledger sidecars, the runtime sidecar `qwen sessions ps` reads, the file backups the session's own edits produced, and its entry in the project's pin-and-group store — the same set Qwen Code's own delete removes.

**A running session is refused.** Qwen Code marks a live session with a runtime sidecar beside the transcript and refuses to archive one; `another` reads the same sidecar and refuses both archive and delete, because moving the file out from under a process that is appending to it loses the turn in flight. A sidecar written on another machine counts as live, since a pid here says nothing about a process there.

**Off-chain titles and `.title.json` sidecars.** Manual and automatic titles recorded in off-chain `custom_title` JSONL entries and `.title.json` sidecars are read back without getting shadowed by older on-chain messages, and native renames update both cleanly. `another integrations install qwen` installs the detached `another title-policy qwen` Stop hook so background naming does not stall interactive turns.

## Antigravity

**Rename reaches Agent View.** Agent View reads the title from the `raw_summary` record in `conversation_summaries.db`, so a rename rewrites the two titles inside it along with the annotation and the `title` column. Everything else in the record is kept byte for byte, and a record `another` cannot parse is left alone.

## Crush

**Per-project SQLite databases.** Crush registers project directories and data dirs in global `projects.json` and stores each workspace's sessions inside `<project>/.crush/crush.db` (SQLite WAL). `another` indexes and writes through that schema, resumes with `crush --session <id>` (adding `-D <dataDir>` when the DB lives outside `<project>/.crush`), renames via `crush session rename` with SQLite fallback, and deletes via `crush session delete` with SQLite fallback (irreversible).

**Automatic titles.** Enable **Crush title hook** in `another setup` or run `another integrations install crush` to merge a detached `another-title-policy` command hook into Crush's shared `crush.json` `hooks.TurnEnd` array while preserving existing comments and keys.

## OMP

**Sessions, 256-byte slot, and `history.db`.** oh-my-pi (`omp`) stores transcripts as JSONL files whose Line 1 starts with a fixed 256-byte padded title slot, alongside `title_change` records and `session_titles` in `history.db`. Native renames synchronize all three surfaces and resume via `omp --resume <id>`. Delete removes the session JSONL and its `session_titles` rows permanently.

**Automatic titles.** Enable **OMP title extension** in `another setup` or run `another integrations install omp` to install the `another-title-policy` extension under OMP's agent extensions directory (`integrations/omp-title-policy/`). On `agent_end`, it requests a policy suggestion (`--suggest`), applies it via `pi.setSessionName`, and marks it (`--mark`) so user-edited titles are preserved.

## CodeM

**A session belongs to a directory, and the directory is a hash.** CodeM files a transcript under the first 16 hex characters of the sha256 of the directory the session started in, and `codem --resume <id>` only looks inside the hash of the directory it is run from. The resume line `another` prints therefore begins with `cd`: run somewhere else, that command fails outright rather than opening the wrong session. It is also why the directory a session belongs to is read out of the transcript's own header rather than off its path — the hash does not go backwards.

**Relocate is absent for the same reason.** Moving a session to another directory would mean moving the file to a different hash and rewriting its header. CodeM has no operation that does that, so `another` does not invent one.

**Rename and archive are native.** Current CodeM transcripts persist `/rename` as a `session_renamed` record, and CodeM's archive operation moves the transcript into the project's `archived/` directory. Another writes and reads that same record and mirrors that reversible move; it does not keep private aliases or archive flags.

If a recorded working directory has moved or become a symlink whose physical path hashes differently, CodeM's default lookup can no longer find the old transcript from that directory. Another now gives CodeM a narrow `LINCO_SESSIONS_ROOT` bridge to that exact original project-hash directory. The transcript and scratchpad stay in place, CodeM remains the process reading and extending them, and a same-ID session under another project hash is never exposed.

**Injected turns do not travel.** CodeM adds loaded skills and reminders to a session as whole user messages wrapped in `<system-reminder>`. Those are the CLI talking to its own model, not the person, and they are left behind when the conversation is migrated.

**The Feishu client's sessions are ordinary sessions.** A conversation started from Feishu is written to the same store with an id like `sess_feishu_p2p_…`, so it lists, opens, and migrates like any other. The loose `sess_*.json` files at the top of the store are that client's own records, not transcripts, and are not indexed.

## Doubao

**One account, one session.** Desktop Work and CLI conversations share native conversation IDs and appear once under **Doubao**. The adapter intersects the selected desktop account's Work conversations with desktop session artifacts and `doubao --list`; local directories alone do not prove a conversation is still active. General chats and enterprise bot entries are excluded.

**Cloud-backed, opt-in, currently macOS.** Discovery, transcript reads, and renames require network access and an authenticated Doubao desktop profile. Another reads the active profile from Chromium's `Local State`; `DOUBAO_PROFILE` selects an explicit profile without falling back to another account. Cookies are decrypted in memory through macOS Keychain and are never saved by another. Sign the CLI and desktop into the same account.

**CLI-only machines.** When no desktop profile exists and `DOUBAO_PROFILE` is unset, another goes through the signed-in `doubao` CLI instead: `doubao --list --all --json` for discovery, `doubao --export` for transcripts, `doubao rename` and `doubao delete --yes` for lifecycle. It reads no credentials. The CLI has no archive command, so archive is not offered in this mode. Any desktop profile, including a stale one, keeps the desktop contract above rather than switching accounts.

**Native operations.** Titles are written through Doubao's native thread update endpoint and read back before success is reported. Native cloud archive/unarchive and permanent cloud deletion are supported (no undo). Resume uses `doubao --resume <id>` when its CLI is installed, and CLI sessions read verified working directories from `doubao --list --all --json`. Export and migration out are supported; import and relocation are not. A CLI conversation without verified local workspace evidence has no invented project path; use `--all` to find it.

**Automatic titles.** Configure a title model through `another setup`, then opt in:

```sh
another title-policy doubao --enable --background
another title-policy doubao
another title-policy doubao --disable
```

The optional macOS LaunchAgent listens for native log file changes using OS notifications. Successful desktop `on_message_session_end` and CLI `im_task_finished` events trigger naming of that conversation only. There is no periodic scan or network polling. These are observed native telemetry signals, not a documented public hook. New titles become visible after native writeback and the clients' next list update; allow time for the title model to answer. Startup begins at the end of existing logs, without replaying older conversations. A title manually changed after another named it is preserved. Disable removes the background job and stops automatic naming. Development testing uses `another-dev` for these commands.

Short openings such as `test` still receive a policy title with a neutral topic; the model must not invent a development task from the assistant's suggestions. Status records bounded diagnostics without conversation text and always shows the latest managed title, even when a later cross-client event was a no-op. A failed model request leaves the native title intact; a later completion event can retry. Events while the listener is stopped are not replayed automatically.

## Grok Build

**Three stores.** All live under `$GROK_HOME` (default `~/.grok`), and another lists them together as Grok Build without labelling which is which. Which one the `grok` CLI/TUI writes depends on how it was installed:

| Store | Written by |
| --- | --- |
| `sessions/<percent-encoded cwd>/<id>/` (`summary.json`, `updates.jsonl`) | The public installer, `https://x.ai/cli/install.sh` (checked with 1.0.116). This is the layout Grok's user guide documents. A directory too long to encode is named by a slug, with its path in a `.cwd` file |
| `agent-host/sessions/<id>/` (`meta.json`, `session.sqlite`) | The unified build, `https://x.ai/cli/unified/install.sh` (checked with 2.0.25) |
| `agent-host-daemon/sessions/<id>/` | The Grok Build desktop app; the CLI cannot see it |

One home can hold several of them, for example after switching from the public build to the unified one. Where one session ID is in both CLI stores, the `agent-host` copy is shown. The unified build lists classic sessions and deletes them, but rejected renaming one that it held no copy of.

| | Browse, search, preview, migrate from | Migrate into | Resume | Rename | Delete | Archive |
|---|:---:|:---:|:---:|:---:|:---:|:---:|
| CLI/TUI sessions | ✓ | ✓ | ✓ | ✓ | ✓ | — |
| Desktop app sessions | ✓ | — | — | — | — | — |

**What is shown.** The person's prompts and the model's visible replies. In the classic store they are read from `updates.jsonl`, with each message's own time; turns taken back with `/rewind` are left out, turns before a compaction stay, and a subagent's session is listed under the session that started it. In the agent-host stores they are read from the session's turn list, the same record `grok export` prints. It keeps the turns from before a compaction, so they are shown, searched, exported and migrated too. Where a session has no turn list, as in the desktop app session this was checked against, another reads the message list instead; that is the model's context, so whatever Grok has compacted out of it is missing there. Tool calls, tool results, reasoning, images, the system prompt, and injected context are left out; an attached image may remain as its `[Image #1]` placeholder in the prompt. Sessions that never had a turn, archived sessions, and deleted sessions are not listed, and neither is one that cannot be read. Archiving in the classic build's dashboard does not mark the session's files, so another still lists it, as `grok sessions list` does.

**Changes go through `grok`.** Resume is `grok --resume <id>`, with `GROK_HOME` set in the command when another reads a home other than `~/.grok`. Migration and rename run `grok agent --no-leader stdio` and use its `_x.ai/session/import` and `_x.ai/session/rename` extensions, which Grok does not document; delete runs `grok sessions delete <id>` and cannot be undone. All need the CLI on `PATH`, and none calls a model. Rename and delete act only on a session in the current Grok home.

**Open sessions.** Delete is refused while `active_sessions.json` lists a live process for the session, and on macOS and Linux also while the unified build's session locks are held. A headless `grok` run does not appear in that file, and the classic build holds no lock. **For a classic session run with `grok -p`, or any session on Windows, another cannot establish that no Grok process holds it**, so close it before deleting.

**Automatic titles.** Enable **Grok Build title hook** in `another setup` or run `another integrations install grok`. another writes one file of its own, `$GROK_HOME/hooks/another-title-policy.json`, holding a `Stop` hook; removing the adapter deletes that file. After each completed turn the hook starts the title policy in the background. A title set with `/rename` is kept. Once another has named a session, Grok stops auto-titling it, since Grok treats the new name as a manual one. Desktop app sessions are not named.

**Folder trust.** An interactive Grok session runs this hook only in a trusted folder; your home directory counts as trusted. With a hook installed, Grok asks you to trust each other folder you open it in, so if you had no hooks of your own you will see that question for the first time. Headless `grok -p` runs the hook without asking.

Grok also runs the hooks in `~/.claude/settings.json`. another's Claude Code hook recognizes a Grok session and does nothing there.

**Imported sessions.** Migration goes into whichever CLI store the installed `grok` uses. Neither build keeps another's migration marker, so another writes it to `another-migration.json` inside the session directory; the agent-host import also drops per-message times, which that file then keeps. Deleting the session removes it.

## Child sessions

Child sessions stay out of the list because their parent leads back to them. When the parent is no longer indexed that reasoning fails, so such a child is listed directly; otherwise only knowing its ID would find it, which is indistinguishable from losing it. It becomes a child again as soon as its parent is indexed. A child thread that records no parent at all stays hidden: Codex's guardian threads are written that way, and they are machine assessments of a requested action rather than anyone's conversation.

**Delegated runs.** A tool that runs one agent as another's worker — such as an OpenCode relay running an Antigravity print session — leaves an ordinary top-level session behind, because the worker's agent has no notion of the parent. The launcher can say so by opening the first prompt with one line:

```
[another:delegated parent=opencode:ses_123]
```

`parent` names the launching session as `provider:id` and may be omitted. A leading mode command the agent adds, such as Antigravity's `/plan`, is skipped; the marker anywhere else in a prompt means nothing. Such a session is a child of the named parent, which may belong to a different agent, and follows the rules above: hidden while the parent is indexed, listed when it is gone, and hidden without a parent. Its fallback title comes from the prompt after the marker. Antigravity reads the marker today.

## Missing directories

A session whose directory no longer exists is marked as such. After a workspace is reorganized those sessions still browse and migrate, but their resume command would land on a path that is gone.
