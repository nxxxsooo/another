# OMP title-policy extension

`another` installs this extension into OMP's extensions directory so an OMP
session gets the same `MMDD｜Type｜Topic` title policy every other agent uses,
without colliding with OMP's open `.lock.os` session file lock.

On `agent_end`, the extension skips continuations (`event.willContinue === true`),
ephemeral sessions without a session file, and subagent runs
(`ctx.agent?.kind === "sub"`). For real root turns, it runs
`another title-policy omp --suggest <session-id> --session-file <file>`
read-only:

- When `action === "rename"`, the extension calls `await pi.setSessionName(title)`
  in-process so OMP updates its 256-byte header slot, `title_change` log,
  `history.db`, and live terminal/TUI title safely, then fires and forgets
  `another title-policy omp --mark` to record `titlemark` ownership and refresh
  the index.
- When `action === "adopt"`, the extension fires and forgets `--mark` without
  rewriting the title.
- When `action === "skip"`, manual user titles and fresh policy titles stay
  untouched.
