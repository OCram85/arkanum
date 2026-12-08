# OpenCode

## About

[OpenCode](https://opencode.ai) is an open source coding agent for the terminal. Arkanum does not ship it in the
image to keep the base image small, but installs it on demand through [mise](https://mise.jdx.dev).

The installer also seeds a small global config. Its only job is to keep mise in charge of the binary: OpenCode's
self-update is disabled so `opencode upgrade` cannot replace the mise-managed executable behind its back.

## Install

```bash
arkanum install opencode
opencode --version
```

The mise shims directory is already part of the `PATH` used by the integrated terminal and the code-server extension
host, so no extra shell setup is needed. To restore OpenCode together with your other tools after a container restart:

```bash
arkanum session save opencode
arkanum session restore
```

## First start and authentication

```bash
opencode
```

Run `/connect` inside the TUI (or `opencode auth login` from a terminal) to add a model provider. Credentials are
stored below your persisted `/config` home directory, so they survive container restarts.

Auth is intentionally interactive. `arkanum install opencode` only prints a reminder, it does not handle secrets.

## Configuration

OpenCode reads configuration from these locations, from lowest to highest precedence:

| Scope   | Location                                       |
| ------- | ---------------------------------------------- |
| Global  | `~/.config/opencode/opencode.jsonc`            |
| Project | `opencode.jsonc` or `.opencode/opencode.jsonc` |
| System  | `/etc/opencode/opencode.jsonc`                 |

The installer writes this global file **only if it does not exist yet**:

```jsonc
{
  "$schema": "https://opencode.ai/config.json",
  "update": "disable",
}
```

An existing file is never modified, so your edits and `arkanum session restore` can coexist. Update OpenCode through
mise instead of the built-in updater:

```bash
mise upgrade opencode
# or simply re-run the installer
arkanum install opencode
```

See the [OpenCode configuration docs](https://opencode.ai/docs/config/) for all available settings.

## Git credentials for the agent

OpenCode runs `git` through its agent tools, so the container's git setup applies:

- **Identity:** `arkanum git setup "your-name" "your@email"` configures the global `user.name` and `user.email`.
  The agent needs this for commits.
- **HTTPS remotes (recommended for agent pushes):** the image sets `credential.helper=store`. Do one interactive
  `git push` so the credentials are saved in `/config/.git-credentials`; afterwards the agent can push without a
  prompt.
- **SSH remotes:** `~/.ssh` lives on the persisted `/config` volume, so keys survive restarts. However, OpenCode v2
  runs a background service: an `ssh-agent` started only in your terminal (`SSH_AUTH_SOCK`) may not be visible to
  that service. Either use a passphrase-less deploy key or make the agent socket available to the service.

Automatic SSH key generation is not part of the installer yet; see
[#332](https://gitea.ocram85.com/arkanum/arkanum/issues/332).

## Referenced Source Files

::: code-group
<<< @/../internal/installer/installer.go#opencode{go:line-numbers}
<<< @/../internal/installer/opencode-config.jsonc{jsonc:line-numbers}
:::
