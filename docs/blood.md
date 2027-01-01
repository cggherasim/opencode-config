# Blood workflow

The `blood` preset installs an OpenCode workflow for
[Blood](https://github.com/anomalyco/blood), the pre-alpha systems language from
the OpenCode team.

## Install the OpenCode integration

```bash
opencode-kit install blood
```

To include Blood together with OpenCode Go routing and Playwright MCP:

```bash
opencode-kit install blood opencode-go playwright
```

Or install every built-in module:

```bash
opencode-kit install all
```

The `blood` preset includes:

- `modules/blood-skill/files/skills/blood/` — vendored upstream Blood skill
- `modules/blood-skill/files/commands/blood.md` — `/blood` OpenCode command

After installation, OpenCode exposes:

- automatic Blood skill discovery from `~/.config/opencode/skills/blood/`
- a `/blood` command that routes work through the Blood skill

`opencode-kit install` restarts a running OpenCode background service
automatically; otherwise restart OpenCode manually.

## Install the Blood toolchain

Install Blood from the official upstream installer:

```bash
curl -fsSL https://blood-lang.org/install.sh | sh
export PATH="$HOME/.blood/bin:$PATH"
```

Blood currently targets:

- macOS 15+ on Apple Silicon
- Linux x86-64 and arm64 with glibc 2.27+ and Clang 16+
- Windows 10/11 x86-64 (experimental)

See the [Blood repository](https://github.com/anomalyco/blood) for current
requirements and platform details.

## Use Blood with OpenCode

Start a new Blood project:

```bash
blood new hello
cd hello
blood test
blood run
```

In OpenCode, invoke the skill directly from a prompt:

```text
/blood Add a property test for pagination in this Blood project.
```

The skill guides OpenCode to use the Blood workflow:

- run `blood pkg search` / `blood map` before creating reusable helpers
- use `blood test`, `blood check`, and `blood lint` for the inner loop
- run `blood build` when producing binaries
- read upstream references/traps when diagnosing Blood issues

Blood is early pre-alpha with no backward-compatibility guarantee before 1.0.
Treat upstream changes as expected and refresh the vendored skill snapshot
deliberately.

## Snapshot provenance

The skill files are a pinned snapshot from:

- Repository: https://github.com/anomalyco/blood
- Path: `skills/blood/`
- Commit: `363cc03982c7deeea1762f1138e71161fd78a76b`
- Snapshot date: 2026-12-31
- License: MIT

See [`modules/blood-skill/README.md`](../modules/blood-skill/README.md) for the
refresh process and [`THIRD_PARTY_NOTICES.md`](../THIRD_PARTY_NOTICES.md) for
license text.
