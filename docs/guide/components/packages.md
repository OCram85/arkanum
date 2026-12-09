# Packages

## Baked into the image

Arkanum is based on the [linuxserver.io code-server image](base-images.md). The final image ships these packages:

| Name              | Description                                                           |
| ----------------- | --------------------------------------------------------------------- |
| `git`             | Git VCS, including the system-wide config described in [Git](git.md)  |
| `file`            | File type detection                                                   |
| `make`            | GNU Make                                                              |
| `bash-completion` | Bash completion framework used by the `arkanum` and `git` completions |
| `starship`        | Shell prompt, configured in [Starship Prompt](starship.md)            |

Versions are intentionally not listed; they change with the base image and the package sources used at build time.

> [!NOTE]
> `just` is **not** baked into the image anymore. Install it with `arkanum install just`.

## Installed on demand

Optional runtimes and CLIs are not part of the image. `arkanum install` fetches them through mise and keeps them under
`/config`, so they survive container recreation. See the [Arkanum CLI](arkanum-cli.md#toolchain-mise) for the list of
available tools and how mise is activated in terminals and code-server.
