#!/usr/bin/env bash
set -euo pipefail

# opencode-config install script
# Installs shared OpenCode configuration for any user account.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/cggherasim/opencode-config/main/install.sh | bash
# or
#   wget -qO-  https://raw.githubusercontent.com/cggherasim/opencode-config/main/install.sh | bash
#
# Options:
#   --prefix DIR      Install under DIR instead of $XDG_CONFIG_HOME or ~/.config
#   --dry-run         Show what would be done, but do not change the system
#   --force           Back up and replace existing files and symlinks
#   --restart-service Restart OpenCode's shared background service after install
#   --help            Show usage
#   --uninstall       Remove symlinks created by this script (does not delete the
#                     cloned repository)
#
# This script does NOT:
#   - install OpenCode itself;
#   - manage provider credentials;
#   - modify cloud resources or repositories.

REPO_URL="https://github.com/cggherasim/opencode-config.git"

PREFIX=""
DRY_RUN="false"
FORCE="false"
UNINSTALL="false"
RESTART_SERVICE="false"
BACKUP_SUFFIX="$(date +%Y%m%d-%H%M%S)"

usage() {
  cat <<EOF
opencode-config OpenCode configuration installer

Usage:
  install.sh [options]

Options:
  --prefix DIR      Install under DIR instead of the default ~/.config
  --dry-run         Show planned actions without changing the system
  --force           Back up and replace existing files and symlinks
  --restart-service Restart OpenCode's shared background service after install
  --uninstall       Remove symlinks created by this installer
  --help            Show this help text

Environment:
  XDG_CONFIG_HOME   Base directory for user configuration (default: ~/.config)

This installer:
  - clones or updates the opencode-config repository;
  - creates an opencode/ directory under the config base;
  - symlinks AGENTS.md, opencode.json, global agents, and skill overrides.
EOF
}

say() { printf '%s\n' "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

run() {
  if [ "$DRY_RUN" = "true" ]; then
    printf '[dry-run]'
  else
    printf '[run]'
  fi
  printf ' %q' "$@"
  printf '\n'
  if [ "$DRY_RUN" != "true" ]; then
    "$@"
  fi
}

# Parse arguments
while [ "$#" -gt 0 ]; do
  case "$1" in
    --prefix)
      shift
      [ "$#" -gt 0 ] || { say 'ERROR: --prefix requires a directory'; exit 1; }
      PREFIX="$1"
      ;;
    --dry-run)
      DRY_RUN="true"
      ;;
    --force)
      FORCE="true"
      ;;
    --restart-service)
      RESTART_SERVICE="true"
      ;;
    --uninstall)
      UNINSTALL="true"
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *)
      say "ERROR: unknown option: $1"
      usage
      exit 1
      ;;
  esac
  shift
done

# Determine absolute base directories
CONFIG_BASE="${PREFIX:-${XDG_CONFIG_HOME:-$HOME/.config}}"
if [ "$CONFIG_BASE" = "~" ]; then
  CONFIG_BASE="$HOME"
elif [ "${CONFIG_BASE#\~/}" != "$CONFIG_BASE" ]; then
  CONFIG_BASE="$HOME/${CONFIG_BASE#\~/}"
fi
case "$CONFIG_BASE" in
  /*) ;;
  *) CONFIG_BASE="$PWD/$CONFIG_BASE" ;;
esac

REPO_DIR="$CONFIG_BASE/opencode-config"
OPENCODE_DIR="$CONFIG_BASE/opencode"
SRC_BASE="$REPO_DIR/opencode"
TARGETS=(
  "AGENTS.md"
  "opencode.json"
  "agents/code-reviewer.md"
  "agents/security-reviewer.md"
)
# Keep in sync with the directories under opencode/skills/.
SKILLS=(
  "brainstorming"
  "composio"
  "dispatching-parallel-agents"
  "executing-plans"
  "requesting-code-review"
  "session-handoff"
  "subagent-driven-development"
  "systematic-debugging"
  "test-driven-development"
  "using-git-worktrees"
  "using-superpowers"
  "writing-plans"
  "writing-skills"
)

say "Config base: $CONFIG_BASE"
say "Repository directory: $REPO_DIR"
say "OpenCode directory: $OPENCODE_DIR"

if [ "$UNINSTALL" = "true" ]; then
  if [ "$RESTART_SERVICE" = "true" ]; then
    die "--restart-service cannot be used with --uninstall"
  fi
  say "Uninstalling OpenCode configuration symlinks..."
  for target in "${TARGETS[@]}"; do
    dest="$OPENCODE_DIR/$target"
    src="$SRC_BASE/$target"
    if [ ! -L "$dest" ]; then
      say "skip: $dest (not a symlink)"
      continue
    fi
    actual_target="$(readlink "$dest")"
    if [ "$actual_target" != "$src" ]; then
      say "skip: $dest (symlink does not point to $src)"
      continue
    fi
    run rm "$dest"
  done
  for skill in "${SKILLS[@]}"; do
    dest="$OPENCODE_DIR/skills/$skill"
    src="$SRC_BASE/skills/$skill"
    if [ ! -L "$dest" ]; then
      say "skip: $dest (not a symlink)"
      continue
    fi
    actual_target="$(readlink "$dest")"
    if [ "$actual_target" != "$src" ]; then
      say "skip: $dest (symlink does not point to $src)"
      continue
    fi
    run rm "$dest"
  done
  exit 0
fi

run mkdir -p "$CONFIG_BASE" "$OPENCODE_DIR"

# Clone or update repository
if [ -d "$REPO_DIR/.git" ]; then
  say "Updating existing clone..."
  if [ -n "$(git -C "$REPO_DIR" status --porcelain)" ]; then
    die "existing clone has uncommitted changes: $REPO_DIR (commit, stash, or clean them before updating)"
  fi
  run git -C "$REPO_DIR" remote set-url origin "$REPO_URL"
  run git -C "$REPO_DIR" fetch origin main
  run git -C "$REPO_DIR" checkout main
  run git -C "$REPO_DIR" pull --ff-only origin main
else
  say "Cloning repository..."
  run git clone --branch main --depth 1 "$REPO_URL" "$REPO_DIR"
fi

next_backup_path() {
  local dest="$1"
  local base="$dest.bak.$BACKUP_SUFFIX"
  local candidate="$base"
  local index=1
  while [ -e "$candidate" ] || [ -L "$candidate" ]; do
    candidate="$base.$index"
    index=$((index + 1))
  done
  printf '%s\n' "$candidate"
}

# Symlink configuration files and skill directories
link_path() {
  local src="$1"
  local dest="$2"
  local backup

  if [ "$DRY_RUN" != "true" ] && [ ! -e "$src" ]; then
    die "missing source path: $src"
  fi

  if [ -L "$dest" ] && [ "$(readlink "$dest")" = "$src" ]; then
    say "already linked: $dest -> $src"
    return 0
  fi

  if [ -e "$dest" ] || [ -L "$dest" ]; then
    if [ "$FORCE" != "true" ]; then
      say "skip: $dest exists and is not the expected symlink (use --force to back up and replace)"
      return 0
    fi
    backup="$(next_backup_path "$dest")"
    say "backup: $dest -> $backup"
    run mv "$dest" "$backup"
  fi

  run ln -s "$src" "$dest"
}

link_path "$SRC_BASE/AGENTS.md" "$OPENCODE_DIR/AGENTS.md"
link_path "$SRC_BASE/opencode.json" "$OPENCODE_DIR/opencode.json"

run mkdir -p "$OPENCODE_DIR/agents" "$OPENCODE_DIR/skills"

link_path "$SRC_BASE/agents/code-reviewer.md" "$OPENCODE_DIR/agents/code-reviewer.md"
link_path "$SRC_BASE/agents/security-reviewer.md" "$OPENCODE_DIR/agents/security-reviewer.md"

for skill in "${SKILLS[@]}"; do
  link_path "$SRC_BASE/skills/$skill" "$OPENCODE_DIR/skills/$skill"
done

if [ "$DRY_RUN" = "true" ]; then
  if [ "$RESTART_SERVICE" = "true" ]; then
    run opencode service restart
  fi
  say "Dry run complete; no changes were made."
  exit 0
fi

say "Validating installation..."
for target in "${TARGETS[@]}"; do
  src="$SRC_BASE/$target"
  dest="$OPENCODE_DIR/$target"
  [ -f "$src" ] || die "validation failed: missing source file: $src"
  [ -L "$dest" ] || die "validation failed: $dest is not a symlink (use --force to replace existing files)"
  actual_target="$(readlink "$dest")"
  [ "$actual_target" = "$src" ] || die "validation failed: $dest points to $actual_target instead of $src"
  [ -e "$dest" ] || die "validation failed: $dest points to a missing target"
done
for skill in "${SKILLS[@]}"; do
  src="$SRC_BASE/skills/$skill"
  dest="$OPENCODE_DIR/skills/$skill"
  [ -d "$src" ] || die "validation failed: missing skill directory: $src"
  [ -L "$dest" ] || die "validation failed: $dest is not a symlink (use --force to replace existing files)"
  actual_target="$(readlink "$dest")"
  [ "$actual_target" = "$src" ] || die "validation failed: $dest points to $actual_target instead of $src"
  [ -e "$dest" ] || die "validation failed: $dest points to a missing target"
done

if [ "$RESTART_SERVICE" = "true" ]; then
  if command -v opencode >/dev/null 2>&1; then
    say "Restarting OpenCode's shared background service..."
    if ! run opencode service restart; then
      die "failed to restart OpenCode's shared background service; run 'opencode service restart' manually"
    fi
    say "Installation complete. OpenCode's shared background service was restarted."
  else
    say "Installation complete, but opencode was not found on PATH; restart OpenCode manually to load the updated configuration."
  fi
else
  say "Installation complete. Restart OpenCode so it loads the updated configuration, including configured models."
  say "If you use OpenCode's shared background service, restart it with: opencode service restart"
  say "Pass --restart-service to run this automatically after installation."
fi
