# Claude: Chain multiple instructions

Run `/simplify` after `/implement` in the session a ticket's new worktree opens on.

## Prerequisites

- A decision on failure: `&&` skips the second instruction when the first exits non-zero, `;` in its place runs it either way.
- A pull request's worktree handed back: the one key carries every worktree, and one guard opens the block and closes it.

## Steps

1. Set [`claude.command`](../references/configuration.md#keys) to the chain, wrapped in `sh -c`, with the title through [`squote`](../references/configuration.md#commands):

   ```toml
   [claude]
   command = '''
   {{if eq .Source "beads"}}
   sh
   -c
   claude -p --permission-mode auto "/implement {{.ID}}" && claude --permission-mode auto --continue -n {{.Subject | squote}} /simplify
   {{end}}
   '''
   ```

2. Check the value loads, with a name no bead has: `work nonexistent-bead`. It refuses the bead, not the file the value came from.

3. Run `work <id>` on a ready ticket. `/implement` streams into the terminal with no prompt box, and when its turn ends an interactive session opens titled `<id>: <title>`, carrying the turns `/implement` already took.

## See also

- [`claude`](../references/integrations.md#values) — what the command renders with
- [Configuration](../references/configuration.md#commands) — how the key is written
- [Command line](../references/cli.md#handoff) — how `work` reaches the command
