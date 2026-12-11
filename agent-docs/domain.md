# Domain Docs

How the engineering skills should consume this repo's domain documentation when
exploring the codebase.

## Before exploring, read these

- **`agent-docs/GLOSSARY.md`** if it exists, or **`agent-docs/GLOSSARY-MAP.md`** if the
  repo later grows multiple bounded contexts; the map points at one `GLOSSARY.md` per
  context. Read each one relevant to the topic.
- **`agent-docs/adr/`**: read ADRs that touch the area you are about to work in.

Agent records live in `agent-docs/`. Feature specs are Gitea issues labelled `spec`;
they are not repository files. `docs/` is the VitePress site for the public
documentation and must not be used for agent configuration, specs, glossaries or ADRs.

If any of these files do not exist, **proceed silently**. Do not flag their absence and
do not suggest creating them upfront. The `/domain-modeling` skill (reached via
`/grill-with-docs` and `/improve-codebase-architecture`) creates them lazily when terms
or decisions actually get resolved.

## File structure

Single-context repo (this repo):

```text
/
├── agent-docs/
│   ├── domain.md
│   ├── issue-tracker.md
│   ├── triage-labels.md
│   ├── adr/
│   │   ├── 0001-example-decision.md
│   │   └── 0002-another-decision.md
│   └── GLOSSARY.md
├── cmd/
├── internal/
└── docs/                 ← VitePress site, not agent documentation
```

Feature specs are Gitea issues labelled `spec`; they do not appear in this tree.

Multi-context layout, only if a root `agent-docs/GLOSSARY-MAP.md` appears later:

```text
/
├── agent-docs/
│   ├── GLOSSARY-MAP.md
│   ├── adr/              ← system-wide decisions
│   └── <context>/
│       ├── GLOSSARY.md
│       └── adr/
```

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a refactor proposal, a
hypothesis, a test name), use the term as defined in `agent-docs/GLOSSARY.md`. Do not drift
to synonyms the glossary explicitly avoids.

If the concept you need is not in the glossary yet, that is a signal: either you are
inventing language the project does not use (reconsider) or there is a real gap (note
it for `/domain-modeling`).

## Flag ADR conflicts

If your output contradicts an existing ADR, surface it explicitly rather than silently
overriding:

> _Contradicts ADR-0007 (event-sourced orders), but worth reopening because…_
