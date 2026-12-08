# Issue tracker: beads

Issues and specs for this repo live as beads in the `bd` tracker. Follow the `bead-workflow` skill for statuses and fields. Issue state lives in Dolt under `.beads/` and never enters a commit. GitHub Issues on JHK/work are not used.

## Conventions

- **Create**: `bd create "<title>" --body-file - -l needs-triage` with a heredoc body, or `fish -c 'bdd "<title>" "<description>"'`. Put acceptance criteria in `--acceptance`, not in the body. Set the type with `-t` (`task`, `bug`, `feature`, `epic`).
- **Read**: `bd show <id> --json --include-comments`.
- **List**: `bd list --status open --json` with `--label`, `--exclude-label` and `--parent` filters. The agent queue is `bd ready --label ready-for-agent --exclude-type epic`.
- **Parent / child**: `bd create ... --parent <epic-id>`.
- **Blocking**: `bd create ... --deps blocked-by:<id>`, or `bd dep add <id> --blocked-by <blocker>` afterwards. A bead is unblocked when `bd ready` lists it.
- **Comment**: `bd comments add <id> "<text>"`, or `-f <file>` for a long comment.
- **Labels**: `bd label add <id> <label>` / `bd label remove <id> <label>`.
- **Close**: `bd close <id> --reason "<explanation>"`. Close only on an explicit user request or as a step of a skill the user invoked.

## Pull requests as a triage surface

**PRs as a request surface: no.**

## When a skill says "publish to the issue tracker"

Create a bead labelled `needs-triage`, unless the skill sets another triage role.

## When a skill says "fetch the relevant ticket"

Read it as in **Read** above. A bare ID such as `k0ej` means `work-cli-k0ej`.

## Wayfinding operations

Used by `/wayfinder`. The **map** is an epic bead. Each **child** ticket is a bead under that epic.

- **Map**: `bd create "<effort>" -t epic -l wayfinder:map --body-file -`, holding the Notes / Decisions-so-far / Fog body.
- **Child ticket**: `bd create "<question>" --parent <map-id> -l wayfinder:<type>` (`research`/`prototype`/`grilling`/`task`).
- **Blocking**: see **Blocking** under Conventions.
- **Frontier**: `bd ready --parent <map-id> --unassigned --json`. The first entry wins.
- **Claim**: `bd update <id> --claim`, as the session's first write.
- **Resolve**: `bd comments add <id> "<answer>"`, then `bd close <id> --reason "resolved"`, then append a context pointer (gist + ID) to the map's Decisions-so-far with `bd update <map-id> --body-file -`.
