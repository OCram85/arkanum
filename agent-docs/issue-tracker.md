# Issue tracker: Gitea

Issues, specs and tickets for this repo live on the self-hosted Gitea instance at
`https://gitea.ocram85.com/arkanum/arkanum`. The GitHub and Codeberg repositories are
read-only mirrors: never file issues or pull requests there.

This is the canonical workflow for `to-spec`, `to-tickets`, `triage` and `wayfinder`.
Feature specs live as Gitea issues labelled `spec`; there are no spec files in the
repository.

## Access

Writes need a Gitea access token with issue permissions. Never commit the token.

```bash
export GITEA=https://gitea.ocram85.com
export REPO=arkanum/arkanum
export GITEA_TOKEN=... # personal access token, write:issue
```

If `tea` is installed, its `issues`, `labels` and `pulls` commands are a convenience
wrapper over the same API. The REST calls below are canonical, so they work without
`tea`.

## Spec issues

Feature specs live as Gitea issues labelled `spec`. The issue body is the durable
source of truth; do not commit spec files under `specs/` or anywhere else in the repo.

When a skill says **publish a spec to the issue tracker**:

1. Create a new Gitea issue with the full spec as its body, using the `to-spec`
   template.
2. Apply the `spec` label, the matching category label (`enhancement` or `bug`), and
   `ready-for-agent`.
3. Put `Epic: #<n>` or `Part of #<n>` at the top of the body when the spec belongs to a
   larger epic.
4. The spec issue is the parent for its tickets. Tickets reference it with
   `Part of #<spec>` and native dependency edges.

To revise a spec, edit the issue body or add a comment; the issue remains the source of
truth. Do not create a parallel markdown copy in the repository.

## Conventions

- **Create an issue**: `POST /api/v1/repos/{owner}/{repo}/issues` with `title` and
  `body`. Labels are numeric IDs, not names; resolve them first.
- **Read an issue**: `GET /api/v1/repos/{owner}/{repo}/issues/{index}` and
  `GET .../issues/{index}/comments`.
- **List issues**: `GET /api/v1/repos/{owner}/{repo}/issues?state=open&type=issues&limit=50`.
- **Comment**: `POST /api/v1/repos/{owner}/{repo}/issues/{index}/comments` with `body`.
- **Apply / remove labels**: `POST` or `DELETE` on
  `/api/v1/repos/{owner}/{repo}/issues/{index}/labels`.
- **Close**: comment first, then `PATCH .../issues/{index}` with `{"state":"closed"}`.
- **Sub-issues**: Gitea has no native sub-issue relationship. Put `Part of #<parent>`
  at the top of the child body.
- **Blocking**: Gitea has native issue dependencies. Use them instead of prose.

### Helper: resolve a label ID

```bash
label_id() {
  curl -sS -H "Authorization: token $GITEA_TOKEN" \
    "$GITEA/api/v1/repos/$REPO/labels?limit=100" |
    jq -r --arg name "$1" '.[] | select(.name == $name) | .id'
}
```

### Create an issue

```bash
issue=$(curl -sS -X POST \
  -H "Authorization: token $GITEA_TOKEN" \
  -H "Content-Type: application/json" \
  "$GITEA/api/v1/repos/$REPO/issues" \
  -d "$(jq -n --arg title "$TITLE" --arg body "$BODY" \
    '{title: $title, body: $body}')")

index=$(printf '%s' "$issue" | jq -r '.number')
```

Then add labels:

```bash
curl -sS -X POST \
  -H "Authorization: token $GITEA_TOKEN" \
  -H "Content-Type: application/json" \
  "$GITEA/api/v1/repos/$REPO/issues/$index/labels" \
  -d "$(jq -n --argjson id "$(label_id ready-for-agent)" '{labels: [$id]}')"
```

### Read an issue

```bash
curl -sS -H "Authorization: token $GITEA_TOKEN" \
  "$GITEA/api/v1/repos/$REPO/issues/$index" |
  jq '{number, title, body, state, labels: [.labels[].name]}'

curl -sS -H "Authorization: token $GITEA_TOKEN" \
  "$GITEA/api/v1/repos/$REPO/issues/$index/comments" |
  jq '.[] | {author: .user.login, body, created_at}'
```

### Close an issue

```bash
curl -sS -X PATCH \
  -H "Authorization: token $GITEA_TOKEN" \
  -H "Content-Type: application/json" \
  "$GITEA/api/v1/repos/$REPO/issues/$index" \
  -d '{"state":"closed"}'
```

### Native blocking edges

Use the dependent issue's endpoint: "make this issue depend on the issue in the
body".

```bash
# Issue 42 is blocked by issue 17
curl -sS -X POST \
  -H "Authorization: token $GITEA_TOKEN" \
  -H "Content-Type: application/json" \
  "$GITEA/api/v1/repos/$REPO/issues/42/dependencies" \
  -d '{"index": 17}'

# List the blockers of issue 42
curl -sS -H "Authorization: token $GITEA_TOKEN" \
  "$GITEA/api/v1/repos/$REPO/issues/42/dependencies"

# List what issue 17 blocks
curl -sS -H "Authorization: token $GITEA_TOKEN" \
  "$GITEA/api/v1/repos/$REPO/issues/17/blocks"
```

Remove an edge with `DELETE` on the same dependencies endpoint and body. A ticket is
startable when every blocker in `/dependencies` is closed. If native dependencies are
unavailable on the instance, fall back to a `Blocked by: #<n>, #<n>` line at the top of
the body.

## Tickets

When a skill says **publish tickets**:

- Create one Gitea issue per ticket, in dependency order (blockers first), so each
  ticket can reference real issue numbers.
- Body format: `Part of #<parent>`, **What to build**, **Acceptance criteria**,
  **Blocked by** (only when native edges are impossible).
- Apply `ready-for-agent` unless the ticket is explicitly human-only; in that case use
  `ready-for-human`.
- Add the matching category label from `agent-docs/triage-labels.md` when it is
  unambiguous.
- Do not close or modify the parent issue.
- The ticket's title and body use the vocabulary from `agent-docs/GLOSSARY.md` once it
  exists.
- Link the parent spec issue with `Part of #<spec>`; the spec issue is not closed by
  the tickets.

## Pull requests

**PRs as a request surface: no.** Gitea pull requests are not triaged as feature
requests. PRs target `master`, are squash-merged, and use conventional commits. Write
PR descriptions with the `pr` skill. A bare `#42` on this repo is an issue unless the
API says it is a pull request; resolve it with the issue endpoint first.

### Merging a pull request

Always **squash merge** and **delete the head branch**. Never use a merge commit, a
rebase merge, or leave the source branch behind.

- **Gitea UI:** choose **Squash Merge** and keep **Delete branch after merge** checked.
- **`gt` CLI** (preferred inside the container):

  ```bash
  gt pr merge <index> --squash --delete-branch
  ```

- **Gitea API:**

  ```bash
  curl -sS -X POST \
    -H "Authorization: token $GITEA_TOKEN" \
    -H "Content-Type: application/json" \
    "$GITEA/api/v1/repos/$REPO/pulls/<index>/merge" \
    -d '{"do":"squash","delete_branch_after_merge":true}'
  ```

  `do` must be `squash`; `delete_branch_after_merge` removes the source branch on
  Gitea.

- **After merging**, switch to the base branch, fast-forward it, and delete the local
  branch:

  ```bash
  git switch master
  git pull --ff-only
  git branch -d <branch>
  ```

  Use `git branch -D` only when the branch was genuinely not merged; the normal path
  is `-d`, which refuses to delete unmerged work.

## Wayfinding operations

Used by `wayfinder`. Gitea has no sub-issues, so use a task list plus text links.

- **Map**: one issue labelled `wayfinder:map` holding Notes / Decisions-so-far / Fog.
- **Child ticket**: an issue whose body starts with `Part of #<map>` and which carries
  `wayfinder:research`, `wayfinder:prototype`, `wayfinder:grilling` or
  `wayfinder:task`.
- **Blocking**: native dependencies, as above.
- **Frontier query**: list open issues, keep those whose body matches
  `Part of #<map>`, drop assigned issues, then drop any issue with an open blocker in
  `/dependencies`. The first in map order wins.
- **Claim**: assign the driving dev through `PATCH /issues/{index}` with `assignees`.
- **Resolve**: comment the answer, close the issue, and append a context pointer to the
  map's Decisions-so-far section.

## Guardrails

- File issues only into `arkanum/arkanum`. Never create issues or PRs on the GitHub or
  Codeberg mirrors.
- Read before writing: fetch the issue, its comments and labels first; do not re-ask
  resolved questions.
- Keep the AI-triage disclaimer required by the `triage` skill as the first line of
  every triage comment.
