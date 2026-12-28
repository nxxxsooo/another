# Claude Code title hook

Enable **Claude Code title hook** on page 2 of `another setup`, or run:

```sh
another integrations install claude-code-title-policy
```

The adapter adds a `SessionEnd` hook to `~/.claude/settings.json` (or
`$CLAUDE_CONFIG_DIR/settings.json`), preserving the other settings and hooks.
Installing upgrades the old `session-end-title.sh` entry in place. Claude Code
must be able to find `another` on its PATH.

```sh
another integrations status claude-code-title-policy
another integrations remove claude-code-title-policy
```

At session exit, Claude Code pipes the session ID and transcript path to
`another title-policy claude-code`. The command returns after launching a
background worker, which applies the shared title policy using the title agent
selected in setup. A manual `/rename` title is kept. A title another wrote is
reconsidered after activity on a later day, three more user turns, or a
user turn that follows an hour of silence.

The worker logs to `another-title-hook.log` in another's cache directory
(`~/.cache/another` by default on macOS and Linux, `%LOCALAPPDATA%\another`
on Windows). Set `ANOTHER_TITLE_HOOK_LOG` to choose another location. To test
the hook without writing a title, pass `--dry-run` and pipe the SessionEnd
payload into the command.
