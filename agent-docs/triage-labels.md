# Triage Labels

The skills speak in terms of canonical triage roles. This file maps those roles to the
labels used on the Gitea tracker at `gitea.ocram85.com/arkanum/arkanum`.

## State roles

| Canonical role    | Gitea label       | Meaning                                  |
| ----------------- | ----------------- | ---------------------------------------- |
| `needs-triage`    | `needs-triage`    | Maintainer needs to evaluate this issue  |
| `needs-info`      | `needs-info`      | Waiting on reporter for more information |
| `ready-for-agent` | `ready-for-agent` | Fully specified, ready for an AFK agent  |
| `ready-for-human` | `ready-for-human` | Requires human implementation            |
| `wontfix`         | `wontfix`         | Will not be actioned                     |

All five state labels now exist on the repo. The commands below are kept so a fresh
fork or a new instance can recreate them; check the current labels before running.

## Category roles

The `triage` skill only has two canonical category roles: `bug` and `enhancement`. The
repo also uses the following category labels for release grouping. The commit type
column matches the `type-enum` in `.commitlintrc.json`.

| Gitea label       | Kind     | Triage role   | Commitlint type        | Meaning                          |
| ----------------- | -------- | ------------- | ---------------------- | -------------------------------- |
| `bug`             | category | `bug`         | `fix`                  | Something is not working         |
| `enhancement`     | category | `enhancement` | `extend`               | Extends a feature                |
| `feature`         | category | —             | `feat`                 | Adds a new feature               |
| `docs`            | category | —             | `chore` (scope `docs`) | Changes in documentation         |
| `pipeline`        | category | —             | `ci`                   | CI pipeline changes              |
| `meta`            | category | —             | `chore` (scope `meta`) | Changes in project meta files    |
| `dependency`      | category | —             | `chore` (scope `deps`) | Dependency updates               |
| `renovate`        | category | —             | `chore` (scope `deps`) | Renovate dependency updates      |
| `breaking`        | modifier | —             | any type with `!`      | Breaking change marker           |
| `build_pr_images` | workflow | —             | `ci`                   | Trigger a special PR image build |

All labels above already exist. Gitea label names stay as they are; only the commit
message uses the type column. Every triaged issue carries exactly one category label and
one state label. The `triage` skill transitions only the two canonical roles (`bug`,
`enhancement`); the other category labels are used when filing specs and tickets.
`duplicate`, `help wanted`, `invalid`, `question` and `wontfix` are status labels, not
categories.

The commit types `style`, `refactor`, `test`, `perf` and `WIP` are valid in
`.commitlintrc.json` but have no dedicated category label.

## Content labels

| Label  | Meaning                           |
| ------ | --------------------------------- |
| `spec` | Design spec / specification issue |

Spec issues carry `spec` in addition to their category and state labels. The label
exists on the repo; it is included in the creation snippet below for fresh instances.

## Create the missing labels

Run once with `GITEA_TOKEN` set (see `agent-docs/issue-tracker.md` for the environment
variables):

```bash
create_label() {
  curl -sS -X POST \
    -H "Authorization: token $GITEA_TOKEN" \
    -H "Content-Type: application/json" \
    "$GITEA/api/v1/repos/$REPO/labels" \
    -d "$(jq -n \
      --arg name "$1" \
      --arg color "$2" \
      --arg description "$3" \
      '{name: $name, color: $color, description: $description}')"
}

create_label "needs-triage" "d93f0b" "Maintainer needs to evaluate this issue"
create_label "needs-info" "e4e669" "Waiting on reporter for more information"
create_label "ready-for-agent" "0e8a16" "Fully specified, ready for an AFK agent"
create_label "ready-for-human" "1d76db" "Requires human implementation"
create_label "spec" "6f42c1" "Design spec / specification issue"
```

Before creating, check the current labels:

```bash
curl -sS -H "Authorization: token $GITEA_TOKEN" \
  "$GITEA/api/v1/repos/$REPO/labels?limit=100" |
  jq '.[] | {id, name, color}'
```

## When a skill mentions a role

Use the Gitea label string from the state table. For example, "apply the AFK-ready
triage label" means `ready-for-agent`.

If the tracker already uses different names later, edit the middle column; do not
rename the canonical roles in the skills.
