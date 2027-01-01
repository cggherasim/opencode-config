package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cggherasim/opencode-kit/internal/install"
)

func detectShell(env install.Env) string {
	value := strings.TrimSpace(env["SHELL"])
	if value == "" {
		return ""
	}
	base := strings.ToLower(filepath.Base(value))
	switch base {
	case "bash", "zsh", "fish":
		return base
	case "pwsh", "powershell":
		return "powershell"
	default:
		return ""
	}
}

func completionInstallPath(shell string, env install.Env) (string, []string, error) {
	paths, err := install.ResolvePaths(env, "")
	if err != nil {
		return "", nil, err
	}
	switch shell {
	case "bash":
		return filepath.Join(paths.DataBase, "bash-completion", "completions", "opencode-kit"), []string{
			"Ensure bash-completion is enabled, then start a new shell or source the completion file.",
		}, nil
	case "zsh":
		dir := filepath.Join(paths.Home, ".zsh", "completions")
		return filepath.Join(dir, "_opencode-kit"), []string{
			fmt.Sprintf("If needed, add this to ~/.zshrc before compinit:\n  fpath=(%s $fpath)", dir),
			"Then restart zsh or run `exec zsh`.",
		}, nil
	case "fish":
		return filepath.Join(paths.ConfigBase, "fish", "completions", "opencode-kit.fish"), []string{
			"Fish loads this completion file automatically in new shells.",
		}, nil
	case "powershell":
		path := filepath.Join(paths.DataDir, "completions", "opencode-kit.ps1")
		return path, []string{
			fmt.Sprintf("Add this line to $PROFILE:\n  . \"%s\"", path),
		}, nil
	default:
		return "", nil, fmt.Errorf("unsupported shell: %s (supported: %s)", shell, strings.Join(completionShells, ", "))
	}
}

func writeCompletionFile(path, content string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".opencode-kit-completion-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempName)
		}
	}()
	if _, err := temp.WriteString(content); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(0o644); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func installCompletion(shell, script string, options Options, dryRun bool) error {
	path, instructions, err := completionInstallPath(shell, options.Env)
	if err != nil {
		return err
	}
	if dryRun {
		fmt.Fprintf(options.Stdout, "Would install %s completion: %s\n", shell, path)
		for _, instruction := range instructions {
			fmt.Fprintf(options.Stdout, "  %s\n", instruction)
		}
		return nil
	}
	existing, err := os.ReadFile(path)
	if err == nil && string(existing) == script {
		fmt.Fprintf(options.Stdout, "Completion for %s is already up to date: %s\n", shell, path)
		for _, instruction := range instructions {
			fmt.Fprintf(options.Stdout, "  %s\n", instruction)
		}
		return nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := writeCompletionFile(path, script); err != nil {
		return err
	}
	fmt.Fprintf(options.Stdout, "Installed %s completion: %s\n", shell, path)
	for _, instruction := range instructions {
		fmt.Fprintf(options.Stdout, "  %s\n", instruction)
	}
	return nil
}
