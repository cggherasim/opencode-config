# OpenCode configuration

Public, versioned configuration for OpenCode. Project-specific architecture,
commands, and deployment rules remain in each application's own `AGENTS.md`.

## Layout

```text
opencode/
├── AGENTS.md
├── opencode.json
├── agents/
│   ├── code-reviewer.md
│   └── security-reviewer.md
└── skills/
    └── <skill-id>/SKILL.md
```

## Quick install

On macOS or Linux with Git available:

```bash
curl -fsSL https://raw.githubusercontent.com/cggherasim/opencode-config/main/install.sh | bash
```

Or, if you prefer `wget`:

```bash
wget -qO- https://raw.githubusercontent.com/cggherasim/opencode-config/main/install.sh | bash
```

This will:

- clone or update `cggherasim/opencode-config` under your user config directory;
- create an `opencode/` directory under `$XDG_CONFIG_HOME` or `~/.config`;
- symlink the shared `AGENTS.md`, `opencode.json`, global review agents, and
  OpenCode skill overrides.

The script does not install OpenCode itself or manage provider credentials.

## Manual install

Clone the repository, then link the OpenCode files into the standard user
configuration directory:

```bash
git clone https://github.com/cggherasim/opencode-config.git \
  "$HOME/.config/opencode-config"

mkdir -p "$HOME/.config/opencode/agents"

ln -sfn "$HOME/.config/opencode-config/opencode/AGENTS.md" \
  "$HOME/.config/opencode/AGENTS.md"
ln -sfn "$HOME/.config/opencode-config/opencode/opencode.json" \
  "$HOME/.config/opencode/opencode.json"
ln -sfn "$HOME/.config/opencode-config/opencode/agents/code-reviewer.md" \
  "$HOME/.config/opencode/agents/code-reviewer.md"
ln -sfn "$HOME/.config/opencode-config/opencode/agents/security-reviewer.md" \
  "$HOME/.config/opencode/agents/security-reviewer.md"

ln -sfn "$HOME/.config/opencode-config/opencode/skills" \
  "$HOME/.config/opencode/skills"
```

If a destination already exists as a regular file or directory, back it up
before running `ln`; `ln -sfn` does not replace a regular directory safely.

Restart OpenCode after installing or changing global configuration so it loads
the updated files, including configured models and providers. Reloading the
configuration inside a running session may not refresh configured models. If
you use the shared background service, run `opencode service restart` to make
it reload the configuration, or pass `--restart-service` to `install.sh` to run
that command after a successful install.

### Script options

The installer supports several options when run directly:

```bash
install.sh [options]

Options:
  --prefix DIR      Install under DIR instead of $XDG_CONFIG_HOME or ~/.config
  --dry-run         Show planned actions without changing the system
  --force           Back up and replace existing files and symlinks
  --restart-service Restart OpenCode's shared background service after install
  --uninstall       Remove symlinks created by this installer
  --help            Show usage
```

When `--force` replaces an existing file, directory, or symlink, it first moves
the existing entry to a timestamped `*.bak.*` path next to the destination.
`--uninstall` removes only symlinks that point at this repository's shared
files. `--restart-service` runs `opencode service restart` after a successful
install; active OpenCode clients may briefly disconnect.

## Skills

`opencode/skills/` contains OpenCode-adapted overrides for installed skills.
`install.sh` links the `opencode/skills/` directory as
`~/.config/opencode/skills`, which OpenCode gives precedence over global
compatibility locations such as `~/.agents/skills`. Keep unmodified
third-party skills installed through `npx skills`; these repository overrides
take precedence by skill ID. If `~/.config/opencode/skills` already exists,
`--force` backs it up before replacing it with the symlink.

Each override is a snapshot of its upstream skill with a small local
adaptation. `opencode/skill-overrides/manifest.json` records the upstream source
and baseline file hashes, and `opencode/skill-overrides/README.md` records the
local changes. Keeping documentation and manifests outside `opencode/skills/`
prevents OpenCode from treating them as flat root-level skills.

After updating third-party skills with `npx skills update`, check whether an
override needs to be refreshed:

```bash
python3 scripts/check-skill-drift.py
```

If drift is reported, merge the upstream change into the corresponding
`opencode/skills/<id>/` directory, rerun the installer tests, then record the
new baseline with:

```bash
python3 scripts/check-skill-drift.py --record
```

## Branch

The default branch of this repository is `main`. If your local clone still uses
`master`, rename it:

```bash
git branch -m master main
git fetch origin
git branch -u origin/main main
git remote set-head origin -a
git push origin --delete master
```

## Responsibilities

Global files contain only preferences that should apply to every repository:

- conservative editing and approval behavior;
- truthful validation and completion reporting;
- secret, privacy, and destructive-operation safeguards;
- reusable read-only review agents.

Each application repository remains responsible for:

- architecture and repository boundaries;
- exact build and test commands;
- project-specific security invariants;
- deployment procedures and production risks.

## Updating

If you installed via the script, re-run it to pick up configuration changes.
Otherwise, update manually:

```bash
cd "$HOME/.config/opencode-config"
git pull --ff-only
```

Review configuration changes before opening a new OpenCode session. Restart
OpenCode so it loads the updated configuration, including configured models.

## Security

Never commit API keys, access tokens, cookies, SSH keys, AWS credentials,
`.env` files, OpenCode authentication state, session history, or copied private
repository content. Provider authentication remains outside this repository.
