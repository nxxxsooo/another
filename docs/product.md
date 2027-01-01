# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Primary: developers who run two or more coding agents on the same machine and the same projects — any of the fourteen listed under Capabilities and Constraints. They reach for `another` when they hit a rate limit, want a different model mid-task, or an agent is stuck and they do not want to lose the conversation. They also accumulate hundreds to thousands of past sessions across those tools with no single place to find, rename, or clean them up.

Secondary: the maintainer, who uses it daily. This is a real user, not a persona.

Stated in the maintainer's brief and not contradicted; no external user research exists.

## Product Purpose

`another` is a local, keyboard-driven session manager for coding agents. From one list it browses, searches, previews, resumes, renames, archives, relocates, and deletes real sessions across fourteen coding agents, and it can carry a session into a different agent by writing that agent's own native session format so the target's own resume command works. An agent can also read a past session from any of them through an opt-in `@` mention.

Success is two-fold: a developer who switches agents mid-task keeps the actual conversation rather than a summary, and a developer with sessions scattered across fourteen tools manages them from one place.

## Positioning

Migration writes native sessions, not handoff summaries. The target agent resumes its own file or database as if it had always owned the session. Every write is reloaded, digest-compared against the source content, and rolled back on mismatch.

Management is native on the same terms: rename, archive, and delete land in the provider's real state (Codex threads DB and `session_index.jsonl`, Claude `custom-title`, Pi `session_info`, OpenCode V1 native rows or V2 official API, CodeM `session_renamed` records and archive directory). A provider without a verified native contract reports the action as unsupported rather than faking it in a private index.

A neighboring tool could copy the browser. It could not truthfully copy "the other agent resumes it natively, and we proved the write survived."

## Operating Context

- The product itself is a terminal UI: Go 1.25, Bubble Tea, Lip Gloss, Charmtone palette, run as `another` in a normal terminal. The same binary carries a CLI (`list`, `search`, `show`, `context`, `migrate`, `relocate`, `rename`, `delete`, `export`, `import`) and an MCP server (`another mcp`) that agents launch for `@` mentions.
- `## Platform: web` refers to the public design surface: the GitHub repository page (README, badges, TUI preview, release assets, About panel, social preview) and the landing page at `https://mjshao.fun/another`. The application is terminal-native and is not a web app.
- Install is Homebrew (`brew install nxxxsooo/tap/another`) or the install script on macOS and Linux, a PowerShell install script on Windows, or `go install github.com/nxxxsooo/another/cmd/another@latest`. `another update` picks Homebrew, the install script, or source-update instructions from where the running binary lives; installed binaries do not follow the repository on their own.
- First run opens `another setup`, which picks the interface language and which agents `another` manages. Nothing is preselected from detected binaries. It is re-runnable at any time.
- Most providers read the agent's native local store; opt-in Doubao reads its cloud service through a signed-in macOS desktop client or the Doubao CLI. The private search index (SQLite + FTS5) is `index.db` under `~/.cache/another/` (`%LOCALAPPDATA%\another` on Windows); config is `~/.config/another/config.json`. The configuration directory is mode `0700`; configuration and index files are `0600`.
- No account and no telemetry. The core needs no network; the exceptions are opt-in: Doubao, AI title suggestions (they run through an agent CLI the user already authenticated, and `another` stores no API keys of its own), and `another update`.

## Capabilities and Constraints

- Fourteen providers: `pi`, `codex`, `claude-code`, `cursor`, `opencode`, `commandcode`, `codem`, `hermes`, `qwen`, `agy`, `crush`, `omp`, `doubao`, `grok`. Six are continuously tested and enter every release regression pass: Pi, OpenCode, Claude Code, Codex, Antigravity, and Qwen Code. Crush, OMP, and CodeM are offered in setup and covered by automated tests. Grok Build is a compatibility adapter. Doubao is opt-in and cloud-backed. Cursor, CommandCode, and Hermes keep their adapters for existing configurations, but setup no longer offers them. OpenCode is one composite provider: V2 is the write target, while V1 history and early isolated V2 stores remain readable and dispatch native actions through their own contracts. The former `opencode2` ID is a compatibility alias.
- Actions: browse, search (FTS5 over titles and normalized message text), preview, native resume, cross-agent migrate, rename (typed, from an AI title suggestion the person accepts, or kept current by an opt-in automatic title policy that never touches a title set by hand), archive and unarchive, relocate, delete, JSON export and import, Markdown export, and a bounded Markdown excerpt for an agent to read (`another context`). Archive, delete, relocate, and retitle also act on a marked set.
- Relocation moves or forks a session into another project directory through the agent's own operation — currently OpenCode V2 and Pi — and is read back before it is reported. It is not a migration and keeps the content intact.
- `@` mentions are opt-in per agent. Claude Code and Qwen Code list the project's recent sessions in their `@` picker, and OpenCode V2 reaches them through an `another` skill and a `/ref` menu; each reads a bounded excerpt through `another mcp`.
- The TUI opens scoped to where it is: a Git repository reads as its main worktree plus all registered linked worktrees, and a plain directory as itself and everything under it. `f` switches visibly between that scope and all projects; `g` groups the list by date or by worktree.
- Capability is per provider and deliberately unequal. Unsupported actions are reported, never simulated.
- Migration carries real user and assistant text. It does not compress into a summary; reasoning and tool noise are dropped.
- A migration never mutates the source session.
- Delete shows provider, title, directory, and full session ID, and defaults to cancel. Sessions identifiable as running are blocked from rename, archive, relocate, and delete.
- Delete is undoable only where the provider owns the session's bytes and the same session comes back — currently Claude Code and Pi, whose session is a single file. The offer lives in memory for the life of the list; there is no trash directory. A server-owned delete such as OpenCode V2's has no undo, because recreating the conversation through the API is a new session, and the confirmation says which of the two the person is about to do.
- Disabling a provider in setup prunes it from the index and registry but never deletes native sessions.
- Archived sessions are excluded from the default list. There is no archive-browsing view yet — a deliberate omission so roughly ten thousand archived Codex rollouts do not flood the list.
- The TUI renders in English or Chinese. The preference lives in `ui.language` (`auto`, `en`, `zh`); `auto` resolves the terminal locale and falls back to English. It is deliberately separate from the title language, whose `auto` follows the session's own content. The CLI's help, flags, and errors stay English.
- macOS, Linux, and Windows, each on amd64 and arm64. Go 1.25+ to build from source.

## Brand Commitments

- Name is `another`, always lowercase.
- Tagline: "Keep the session. Change the agent." Chinese line: 在多个 coding agent 之间浏览、管理、迁移并继续真实会话。
- The name is a stated, non-affiliated nod to P.A.WORKS' *Another* (2012): the abstract idea of an extra presence whose identity is hard to distinguish. Conceptual only. No characters, eyepatch, doll, poster imagery, or series artwork, ever.
- Product palette, shared with the TUI: `#0A0A0A` surface, `#141414` panel, `#2D2D38` line, `#F4F4F5` text, `#7E7E8F` muted, `#6B50FF` source violet, `#00FFB2` target mint, `#68FFD6` intersection, and `#FF6B6B` coral. The TUI uses violet for current/source state, mint for destination/migration/success, and intersection cyan-white for the selected row (a lime highlighter on light terminals; `docs/design.md` § Color Roles has both themes); magenta remains a provider or transient campaign color rather than the global focus color. Colors are named through Charmtone (Charple, Julep, Bok, Sriracha, Malibu, Blush, Dolly).
- Monospace-first typography in product artwork.
- MIT licensed. The CyrusSE copyright line in `LICENSE` stays for license compliance, and the fork origin is acknowledged in the README.
- **Identity is resolved:** the approved master is the tightly overlapped purple-and-green double-`a` V1 with cyan-white intersection bloom, tactile halftone grain, and screen-print texture (Iterlay source `264e4b25-…-1`). Two near-coincident forms read as one identity that cannot shed its extra presence. Neither is designated as the original.
- Static applications use the purple-and-green master. The README identity banner adds one short neon rupture: horizontal tears briefly expose pink and blue channels plus a three-frame extra ghost, then restore the mark intact. Pink and blue are motion accents, not stable logo colors.
- The TUI goodbye uses the landing page’s pixel wordmark. Its mint copy tears into horizontal bands as it slides in from the right, then settles behind the violet face with a one-pixel offset down and right. Terminals from 44 to 86 columns play the same animation with a half-size wordmark; anything narrower gets the static framed banner.
- Purple/pink, monochrome violet, bone-white, and low-glow treatments remain optional campaign extensions. They are not the primary mark.
- Four flat-vector "paradox icon" candidates remain rejected; do not re-propose flat vector marks. Earlier failures came from forcing an image model to render precision vector assets and from generic migration metaphors such as arrows, nodes, and portals.
- When generating future campaign extensions, use low-constraint prompts that let the image model art-direct. Do not specify "flat crisp vector" or icon-size legibility rules.

## Evidence on Hand

- Public repository `github.com/nxxxsooo/another`, MIT, default branch `main`. As of 2026-12-31 the latest release is `v0.42.0`: darwin and linux tarballs and windows zips, each for amd64 and arm64, plus `checksums.txt`. The Homebrew cask is in `nxxxsooo/homebrew-tap`.
- CI (`.github/workflows/ci.yml`) runs the test suite with the race detector on `ubuntu-latest` and `windows-latest`.
- `docs/assets/tui-preview.svg` and `docs/assets/tui-batch.svg` — deterministic, de-identified TUI previews generated by the tracked `scripts/render-readme-assets.py`. The README shows the preview under the identity banner. Their session titles and paths are synthetic by design.
- `docs/assets/another-mark-master.png` — approved purple-and-green static mark, preserved at its native `1254×1254` resolution.
- `docs/assets/another-mark-transparent.png` — the same mark cut off its plate, `1254×1254` RGBA, for surfaces that cannot use a plated square. Reproducible with `scripts/render-mark-transparent.py` from the master. Derived, not a second master: removing the plate dims the phosphor bloom that the plate carries, so the master remains the reference for the bloom.
- `docs/assets/another-motion-static.jpg` — approved `1200×360` static README composition.
- `docs/assets/another-motion.gif` — `1200×360`, 2.4-second looping README identity banner. Reproducible with `scripts/render-motion-banner.py` from the two checked-in masters.
- `docs/assets/tui-goodbye.gif` and `docs/assets/tui-goodbye-static.png` — `732×180` TUI goodbye animation and its settled frame for reduced motion. Reproducible with `scripts/render-goodbye-gif.py`.
- `docs/assets/banner.svg` and `banner.png` exist only in git history at `5b2b268`. They carry the retired `agenthop` brand and are not current assets.
- Iterlay board `another — icon & launch` (`cb3b646d-4b9a-4c22-bda6-be51bae4717c`) holds the approved master, campaign extensions, and rejected candidates.
- No testimonials, user counts, benchmarks, press coverage, adoption metrics, or third-party endorsements exist. Future work must not fabricate any.

## Product Principles

1. **Native state or nothing.** Every action lands in the provider's real format, or is honestly reported as unsupported.
2. **Verify the write, do not trust it.** Reload, digest-compare, roll back on mismatch.
3. **The source is sacred.** Migration and management never damage what the user already has.
4. **One keyboard, one screen.** The whole product is a single full-width list plus centered modals; direction keys map to source, session, and target.
5. **Local and quiet.** No account, no telemetry, no network requirement, and the private index never leaves the machine.

## Accessibility & Inclusion

- Terminal rendering must not depend on inherited background fills, which break under ANSI resets and leave black rectangles in Ghostty. Meaning is carried by text, position, and shape as well as color.
- CJK session titles are double-width. Layout must preserve enough columns for a user to recognize a session by its title; this is why the list is full-width rather than three columns.
- The README must stay legible at narrow mobile widths and in both GitHub light and dark color schemes.
