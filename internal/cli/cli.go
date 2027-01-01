package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/cggherasim/opencode-kit/internal/assets"
	"github.com/cggherasim/opencode-kit/internal/drift"
	"github.com/cggherasim/opencode-kit/internal/install"
	"github.com/cggherasim/opencode-kit/internal/jsonc"
	"github.com/cggherasim/opencode-kit/internal/schema"
	"github.com/cggherasim/opencode-kit/internal/update"
	"github.com/cggherasim/opencode-kit/internal/validate"
)

type Options struct {
	Assets  fs.FS
	Version string
	Env     install.Env
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
}

type flagType int

const (
	flagBoolean flagType = iota
	flagString
)

type parsedArgs struct {
	positionals []string
	flags       map[string]any
}

const helpText = `opencode-kit — composable OpenCode modules and presets

Usage:
  opencode-kit <command> [options]

Commands:
  install [name...]     Resolve and install modules or presets
  init <kind> <id>      Create a user module or preset scaffold
  modules               List available modules
  presets               List available presets
  build [name...]       Render modules/presets or write the full tree
  status                Show the active installation and link health
  refresh               Re-render and relink the active modules
  doctor                Validate the active installation and config
  diff [name...]        Preview config and file differences
  validate PATH         Validate a config file or rendered tree
  uninstall             Remove symlinks owned by opencode-kit
  drift                 Check skill override snapshots against upstream copies
  completion SHELL      Generate shell completion scripts
  update                Update the opencode-kit binary

Global options:
  --help, -h            Show help (use with a command for command options)
  --version, -v         Show the package version

Run 'opencode-kit <command> --help' for command-specific options.
`

const installHelp = `Usage:
  opencode-kit install [preset|module...] [options]

With no names, an interactive selector prompts for presets and optional modules.

Options:
  --force               Back up and replace conflicting paths
  --dry-run             Show planned actions without changing files
  --restart-service     Force restart the OpenCode background service
  --no-restart-service  Do not restart the OpenCode background service
  --config-dir DIR      Use a custom OpenCode config directory
  --user-dir DIR        Use a custom user modules/presets root
  --help, -h            Show this help
`

const initHelp = `Usage:
  opencode-kit init module <id> [options]
  opencode-kit init preset <id> --modules ID,ID... [options]

Options:
  --description TEXT    Set description (default: generated)
  --modules LIST        Comma-separated module IDs (required for presets)
  --user-dir DIR        Use a custom user modules/presets root
  --help, -h            Show this help
`

const modulesHelp = `Usage:
  opencode-kit modules [options]

Options:
  --json                Print modules as JSON
  --user-dir DIR        Use a custom user modules/presets root
  --help, -h            Show this help
`

const presetsHelp = `Usage:
  opencode-kit presets [options]

Options:
  --json                Print presets as JSON
  --user-dir DIR        Use a custom user modules/presets root
  --help, -h            Show this help
`

const buildHelp = `Usage:
  opencode-kit build [preset|module...] [options]

Options:
  --out DIR             Write the resolved tree instead of printing JSON
  --user-dir DIR        Use a custom user modules/presets root
  --help, -h            Show this help
`

const statusHelp = `Usage:
  opencode-kit status [--json] [--short] [--config-dir DIR] [--help]

Options:
  --json                Print machine-readable JSON
  --short               Print a single-line status summary
  --config-dir DIR      Use a custom OpenCode config directory
  --help, -h            Show this help
`

const refreshHelp = `Usage:
  opencode-kit refresh [options]

Options:
  --dry-run             Show planned actions without changing files
  --restart-service     Force restart the OpenCode background service
  --no-restart-service  Do not restart the OpenCode background service
  --config-dir DIR      Use a custom OpenCode config directory
  --user-dir DIR        Override the recorded user content directory
  --help, -h            Show this help
`

const doctorHelp = `Usage:
  opencode-kit doctor [--schema | --schema-file PATH] [options]

Options:
  --schema              Validate against https://opencode.ai/config.json
  --schema-file PATH    Validate against a local JSON schema file
  --json                Print machine-readable JSON
  --config-dir DIR      Use a custom OpenCode config directory
  --user-dir DIR        Override the recorded user content directory
  --fix                 Repair safe issues found by doctor
  --dry-run             Show repair actions without changing files
  --restart-service     Force restart the OpenCode background service
  --no-restart-service  Do not restart the OpenCode background service
  --help, -h            Show this help
`

const diffHelp = `Usage:
  opencode-kit diff [preset|module...] [options]

Options:
  --user-dir DIR        Use a custom user modules/presets root
  --config-dir DIR      Use a custom OpenCode config directory
  --json                Print machine-readable JSON
  --exit-code           Exit with status 1 when differences exist
  --help, -h            Show this help
`

const validateHelp = `Usage:
  opencode-kit validate PATH [options]

Options:
  --schema              Validate against https://opencode.ai/config.json
  --schema-file PATH    Validate against a local JSON schema file
  --json                Print machine-readable JSON
  --help, -h            Show this help
`

const uninstallHelp = `Usage:
  opencode-kit uninstall [--dry-run] [--purge] [--config-dir DIR] [--help]

Options:
  --dry-run             Show planned actions without changing files
  --purge               Also remove managed module data
  --config-dir DIR      Use a custom OpenCode config directory
  --help, -h            Show this help
`

const completionHelp = `Usage:
  opencode-kit completion <bash|zsh|fish|powershell>
  opencode-kit completion --install [--shell SHELL] [--dry-run]

Options:
  --install             Install completion to the shell's standard user location
  --shell SHELL         Shell to install completion for (default: detect from $SHELL)
  --dry-run             Show install path without writing files
  --help, -h            Show this help
`

const updateHelp = `Usage:
  opencode-kit update [options]

Options:
  --check               Check whether an update is available
  --version TAG         Install a specific release tag (for example v0.3.0)
  --dry-run             Show the planned update without changing the binary
  --restart-service     Restart the OpenCode background service after updating
  --json                Print machine-readable JSON
  --help, -h            Show this help
`

const driftHelp = `Usage:
  opencode-kit drift [--record] [--quiet] [--upstream-dir DIR] [--modules-dir DIR] [--help]

Options:
  --record              Record current upstream hashes into the manifest
  --upstream-dir DIR    Directory containing upstream copies (default: ~/.agents/skills)
  --modules-dir DIR     Repository checkout containing modules/ (default: current directory)
  --quiet               Suppress the success message
  --help, -h            Show this help
`

func printHelp(w io.Writer, text string) {
	fmt.Fprint(w, text)
}

func rejectPositionals(command string, parsed parsedArgs) error {
	if len(parsed.positionals) > 0 {
		return fmt.Errorf("%s does not accept positional arguments: %s", command, strings.Join(parsed.positionals, " "))
	}
	return nil
}

func parseFlags(args []string, spec map[string]flagType) (parsedArgs, error) {
	result := parsedArgs{flags: map[string]any{}}
	index := 0
	for index < len(args) {
		arg := args[index]
		if arg == "--" {
			result.positionals = append(result.positionals, args[index+1:]...)
			break
		}
		if strings.HasPrefix(arg, "--") {
			body := strings.TrimPrefix(arg, "--")
			name := body
			value := ""
			hasValue := false
			if equals := strings.IndexByte(body, '='); equals >= 0 {
				name = body[:equals]
				value = body[equals+1:]
				hasValue = true
			}
			kind, ok := spec[name]
			if !ok {
				return parsedArgs{}, fmt.Errorf("unknown option: --%s", name)
			}
			if kind == flagBoolean {
				if hasValue {
					return parsedArgs{}, fmt.Errorf("option --%s does not take a value", name)
				}
				result.flags[name] = true
				index++
				continue
			}
			if !hasValue {
				index++
				if index >= len(args) {
					return parsedArgs{}, fmt.Errorf("option --%s requires a value", name)
				}
				value = args[index]
			}
			if value == "" {
				return parsedArgs{}, fmt.Errorf("option --%s requires a value", name)
			}
			result.flags[name] = value
			index++
			continue
		}
		if arg == "-h" {
			result.flags["help"] = true
			index++
			continue
		}
		if arg == "-v" {
			result.flags["version"] = true
			index++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			return parsedArgs{}, fmt.Errorf("unknown option: %s", arg)
		}
		result.positionals = append(result.positionals, arg)
		index++
	}
	return result, nil
}

func stringFlag(flags map[string]any, name string) string {
	if value, ok := flags[name].(string); ok {
		return value
	}
	return ""
}

func boolFlag(flags map[string]any, name string) bool {
	value, ok := flags[name].(bool)
	return ok && value
}

func writeLines(writer io.Writer, messages []string) {
	for _, message := range messages {
		fmt.Fprintln(writer, message)
	}
}

func printJSON(writer io.Writer, value any) error {
	output, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(writer, string(output))
	return err
}

func printDoctorChecks(writer io.Writer, checks []install.DoctorCheck) {
	for _, check := range checks {
		status := "ok"
		if !check.OK {
			status = "FAIL"
		}
		if check.Detail != "" {
			fmt.Fprintf(writer, "%s  %s: %s\n", status, check.Name, check.Detail)
		} else {
			fmt.Fprintf(writer, "%s  %s\n", status, check.Name)
		}
	}
}

func loadCLISchema(flags map[string]any) (*schema.LoadedSchema, string, error) {
	schemaFlag := boolFlag(flags, "schema")
	schemaFile := stringFlag(flags, "schema-file")
	if schemaFlag && schemaFile != "" {
		return nil, "", fmt.Errorf("use either --schema or --schema-file, not both")
	}
	if !schemaFlag && schemaFile == "" {
		return nil, "", nil
	}
	source := schemaFile
	if schemaFlag {
		source = "https://opencode.ai/config.json"
	}
	loaded, err := schema.Load(source)
	if err != nil {
		return nil, "", err
	}
	label := source
	if schemaFile != "" {
		if abs, err := filepath.Abs(schemaFile); err == nil {
			label = abs
		}
	}
	return loaded, label, nil
}

func importKit(options Options) (Options, error) {
	if options.Assets == nil {
		return Options{}, fmt.Errorf("assets filesystem is required")
	}
	if options.Env == nil {
		options.Env = install.EnvFromOS()
	}
	if options.Stdin == nil {
		options.Stdin = os.Stdin
	}
	if options.Stdout == nil {
		options.Stdout = os.Stdout
	}
	if options.Stderr == nil {
		options.Stderr = os.Stderr
	}
	return options, nil
}

func runInstall(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"force": flagBoolean, "dry-run": flagBoolean, "restart-service": flagBoolean, "no-restart-service": flagBoolean,
		"config-dir": flagString, "user-dir": flagString, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, installHelp)
		return nil
	}
	if boolFlag(parsed.flags, "restart-service") && boolFlag(parsed.flags, "no-restart-service") {
		return fmt.Errorf("use either --restart-service or --no-restart-service, not both")
	}
	userDir := stringFlag(parsed.flags, "user-dir")
	names := parsed.positionals
	if len(names) == 0 {
		userFS, err := install.ResolveUserFS(options.Assets, options.Env, userDir)
		if err != nil {
			return err
		}
		names, err = promptInstallNames(options.Stdin, options.Stdout, userFS)
		if err != nil {
			return err
		}
	}
	result, err := install.Install(install.InstallOptions{
		Names:            names,
		Force:            boolFlag(parsed.flags, "force"),
		DryRun:           boolFlag(parsed.flags, "dry-run"),
		RestartService:   boolFlag(parsed.flags, "restart-service"),
		NoRestartService: boolFlag(parsed.flags, "no-restart-service"),
		ConfigDir:        stringFlag(parsed.flags, "config-dir"),
		Assets:           options.Assets,
		UserDir:          userDir,
		Env:              options.Env,
		Version:          options.Version,
	})
	if err != nil {
		return err
	}
	writeLines(options.Stdout, result.Messages)
	return nil
}

func runModules(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"json": flagBoolean, "user-dir": flagString, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, modulesHelp)
		return nil
	}
	if err := rejectPositionals("modules", parsed); err != nil {
		return err
	}
	userFS, err := install.ResolveUserFS(options.Assets, options.Env, stringFlag(parsed.flags, "user-dir"))
	if err != nil {
		return err
	}
	modules, err := assets.ListModules(userFS)
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "json") {
		return printJSON(options.Stdout, modules)
	}
	for _, module := range modules {
		fmt.Fprintln(options.Stdout, module.Name)
		if module.Description != "" {
			fmt.Fprintf(options.Stdout, "  %s\n", module.Description)
		}
	}
	return nil
}

func runPresets(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"json": flagBoolean, "user-dir": flagString, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, presetsHelp)
		return nil
	}
	if err := rejectPositionals("presets", parsed); err != nil {
		return err
	}
	userFS, err := install.ResolveUserFS(options.Assets, options.Env, stringFlag(parsed.flags, "user-dir"))
	if err != nil {
		return err
	}
	presets, err := assets.ListPresets(userFS)
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "json") {
		return printJSON(options.Stdout, presets)
	}
	for _, preset := range presets {
		fmt.Fprintln(options.Stdout, preset.Name)
		if preset.Description != "" {
			fmt.Fprintf(options.Stdout, "  %s\n", preset.Description)
		}
		if len(preset.Modules) > 0 {
			fmt.Fprintf(options.Stdout, "  modules: %s\n", strings.Join(preset.Modules, ", "))
		}
	}
	return nil
}

func runBuild(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"out": flagString, "user-dir": flagString, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, buildHelp)
		return nil
	}
	if len(parsed.positionals) == 0 {
		return fmt.Errorf("usage: opencode-kit build [preset|module...] [options]")
	}
	userFS, err := install.ResolveUserFS(options.Assets, options.Env, stringFlag(parsed.flags, "user-dir"))
	if err != nil {
		return err
	}
	moduleIDs, err := assets.ResolveNames(userFS, parsed.positionals)
	if err != nil {
		return err
	}
	resolved, err := assets.ResolveModules(userFS, moduleIDs)
	if err != nil {
		return err
	}
	out := stringFlag(parsed.flags, "out")
	if out == "" {
		data, err := jsonc.Stringify(resolved.Config)
		if err != nil {
			return err
		}
		_, err = options.Stdout.Write(data)
		return err
	}
	outDir, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if info, err := os.Stat(outDir); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("output path exists and is not a directory: %s", outDir)
		}
		entries, err := os.ReadDir(outDir)
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			return fmt.Errorf("output directory is not empty: %s", outDir)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := install.WriteResolved(resolved, outDir); err != nil {
		return err
	}
	fmt.Fprintf(options.Stdout, "Built modules in %s\n", outDir)
	return nil
}

func runStatus(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"json": flagBoolean, "short": flagBoolean, "config-dir": flagString, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, statusHelp)
		return nil
	}
	if err := rejectPositionals("status", parsed); err != nil {
		return err
	}
	result, err := install.StatusWithAssets(options.Env, stringFlag(parsed.flags, "config-dir"), options.Assets)
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "json") {
		if err := printJSON(options.Stdout, result); err != nil {
			return err
		}
	} else if !result.Installed {
		if boolFlag(parsed.flags, "short") {
			fmt.Fprintln(options.Stdout, "not installed")
		} else {
			fmt.Fprintln(options.Stdout, "Not installed.")
		}
	} else if boolFlag(parsed.flags, "short") {
		fmt.Fprintf(options.Stdout, "installed: %s\n", strings.Join(result.Modules, ", "))
	} else {
		fmt.Fprintf(options.Stdout, "Modules: %s\n", strings.Join(result.Modules, ", "))
		fmt.Fprintf(options.Stdout, "Managed tree: %s\n", result.OutputDir)
		if result.UserDir != "" {
			fmt.Fprintf(options.Stdout, "User dir: %s\n", result.UserDir)
		}
		if len(result.Overrides) > 0 {
			fmt.Fprintf(options.Stdout, "User overrides: %s\n", strings.Join(result.Overrides, ", "))
		}
		if len(result.Presets) > 0 {
			fmt.Fprintf(options.Stdout, "Matching presets: %s\n", strings.Join(result.Presets, ", "))
		}
		fmt.Fprintf(options.Stdout, "Updated: %s\n", result.UpdatedAt)
		for _, entry := range result.Entries {
			mark := "FAIL"
			if entry.Status == "ok" {
				mark = "ok"
			}
			fmt.Fprintf(options.Stdout, "  %s  %s -> %s\n", mark, entry.Entry, entry.Target)
		}
		for _, issue := range result.Issues {
			fmt.Fprintf(options.Stdout, "Issue: %s\n", issue)
		}
	}
	if !result.Installed || len(result.Issues) > 0 {
		return &exitError{code: 1}
	}
	return nil
}

type exitError struct{ code int }

func (e *exitError) Error() string { return "" }

func runRefresh(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"dry-run": flagBoolean, "restart-service": flagBoolean, "no-restart-service": flagBoolean,
		"config-dir": flagString, "user-dir": flagString, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, refreshHelp)
		return nil
	}
	if err := rejectPositionals("refresh", parsed); err != nil {
		return err
	}
	if boolFlag(parsed.flags, "restart-service") && boolFlag(parsed.flags, "no-restart-service") {
		return fmt.Errorf("use either --restart-service or --no-restart-service, not both")
	}
	result, err := install.Refresh(install.RefreshOptions{
		DryRun:           boolFlag(parsed.flags, "dry-run"),
		RestartService:   boolFlag(parsed.flags, "restart-service"),
		NoRestartService: boolFlag(parsed.flags, "no-restart-service"),
		ConfigDir:        stringFlag(parsed.flags, "config-dir"),
		Assets:           options.Assets,
		UserDir:          stringFlag(parsed.flags, "user-dir"),
		Env:              options.Env,
		Version:          options.Version,
	})
	if err != nil {
		return err
	}
	writeLines(options.Stdout, result.Messages)
	return nil
}

func runDoctor(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"schema": flagBoolean, "schema-file": flagString, "json": flagBoolean, "config-dir": flagString,
		"user-dir": flagString, "fix": flagBoolean, "dry-run": flagBoolean,
		"restart-service": flagBoolean, "no-restart-service": flagBoolean, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, doctorHelp)
		return nil
	}
	if err := rejectPositionals("doctor", parsed); err != nil {
		return err
	}
	fix := boolFlag(parsed.flags, "fix")
	dryRun := boolFlag(parsed.flags, "dry-run")
	if dryRun && !fix {
		return fmt.Errorf("--dry-run requires --fix")
	}
	if boolFlag(parsed.flags, "restart-service") && boolFlag(parsed.flags, "no-restart-service") {
		return fmt.Errorf("use either --restart-service or --no-restart-service, not both")
	}
	loadedSchema, schemaLabel, err := loadCLISchema(parsed.flags)
	if err != nil {
		return err
	}
	if fix {
		result, err := install.Repair(install.RepairOptions{
			ConfigDir:        stringFlag(parsed.flags, "config-dir"),
			Env:              options.Env,
			Assets:           options.Assets,
			UserDir:          stringFlag(parsed.flags, "user-dir"),
			Schema:           loadedSchema,
			SchemaLabel:      schemaLabel,
			DryRun:           dryRun,
			RestartService:   boolFlag(parsed.flags, "restart-service"),
			NoRestartService: boolFlag(parsed.flags, "no-restart-service"),
			Version:          options.Version,
		})
		if err != nil {
			return err
		}
		if boolFlag(parsed.flags, "json") {
			if err := printJSON(options.Stdout, result); err != nil {
				return err
			}
		} else {
			writeLines(options.Stdout, result.Messages)
			printDoctorChecks(options.Stdout, result.Doctor.Checks)
		}
		if result.Doctor.OK || (result.DryRun && len(result.Messages) > 0) {
			return nil
		}
		return &exitError{code: 1}
	}
	result, err := install.Doctor(install.DoctorOptions{
		ConfigDir:   stringFlag(parsed.flags, "config-dir"),
		Env:         options.Env,
		Assets:      options.Assets,
		UserDir:     stringFlag(parsed.flags, "user-dir"),
		Schema:      loadedSchema,
		SchemaLabel: schemaLabel,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "json") {
		if err := printJSON(options.Stdout, result); err != nil {
			return err
		}
	} else {
		printDoctorChecks(options.Stdout, result.Checks)
	}
	if !result.OK {
		return &exitError{code: 1}
	}
	return nil
}

func runDiff(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"user-dir": flagString, "config-dir": flagString,
		"json": flagBoolean, "exit-code": flagBoolean, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, diffHelp)
		return nil
	}
	result, err := install.Diff(install.DiffOptions{
		Names:     parsed.positionals,
		ConfigDir: stringFlag(parsed.flags, "config-dir"),
		Env:       options.Env,
		Assets:    options.Assets,
		UserDir:   stringFlag(parsed.flags, "user-dir"),
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "json") {
		if err := printJSON(options.Stdout, result); err != nil {
			return err
		}
	} else if !result.HasDifferences {
		fmt.Fprintln(options.Stdout, "No differences.")
	} else {
		fmt.Fprintf(options.Stdout, "Diff: current %s -> target %s\n", strings.Join(result.CurrentModules, ", "), strings.Join(result.Modules, ", "))
		if result.ConfigChanged {
			fmt.Fprint(options.Stdout, result.ConfigDiff)
		}
		for _, file := range result.Files {
			switch file.Change {
			case "added":
				fmt.Fprintf(options.Stdout, "+ %s (%s)\n", file.Path, file.ModeTo)
			case "removed":
				fmt.Fprintf(options.Stdout, "- %s (%s)\n", file.Path, file.ModeFrom)
			case "mode-changed":
				fmt.Fprintf(options.Stdout, "~ %s (mode %s -> %s)\n", file.Path, file.ModeFrom, file.ModeTo)
			default:
				if file.ModeFrom != "" || file.ModeTo != "" {
					fmt.Fprintf(options.Stdout, "~ %s (changed, mode %s -> %s)\n", file.Path, file.ModeFrom, file.ModeTo)
				} else {
					fmt.Fprintf(options.Stdout, "~ %s (changed)\n", file.Path)
				}
			}
		}
	}
	if boolFlag(parsed.flags, "exit-code") && result.HasDifferences {
		return &exitError{code: 1}
	}
	return nil
}

func runValidate(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"schema": flagBoolean, "schema-file": flagString, "json": flagBoolean, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, validateHelp)
		return nil
	}
	if len(parsed.positionals) != 1 {
		return fmt.Errorf("usage: opencode-kit validate <path> [options]")
	}
	loadedSchema, _, err := loadCLISchema(parsed.flags)
	if err != nil {
		return err
	}
	result, err := validate.Validate(parsed.positionals[0], loadedSchema)
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "json") {
		if err := printJSON(options.Stdout, result); err != nil {
			return err
		}
	} else if result.OK {
		fmt.Fprintf(options.Stdout, "ok  %s\n", result.Path)
	} else {
		fmt.Fprintf(options.Stdout, "FAIL  %s\n", result.Path)
		for _, validationError := range result.Errors {
			fmt.Fprintf(options.Stdout, "  - %s\n", validationError)
		}
	}
	if !result.OK {
		return &exitError{code: 1}
	}
	return nil
}

func runUninstall(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"dry-run": flagBoolean, "purge": flagBoolean, "config-dir": flagString, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, uninstallHelp)
		return nil
	}
	if err := rejectPositionals("uninstall", parsed); err != nil {
		return err
	}
	messages, _, err := install.Uninstall(install.UninstallOptions{
		DryRun:    boolFlag(parsed.flags, "dry-run"),
		Purge:     boolFlag(parsed.flags, "purge"),
		ConfigDir: stringFlag(parsed.flags, "config-dir"),
		Env:       options.Env,
	})
	if err != nil {
		return err
	}
	writeLines(options.Stdout, messages)
	return nil
}

func runUpdate(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"check": flagBoolean, "version": flagString, "dry-run": flagBoolean, "json": flagBoolean,
		"restart-service": flagBoolean, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, updateHelp)
		return nil
	}
	if err := rejectPositionals("update", parsed); err != nil {
		return err
	}
	result, err := update.Run(context.Background(), update.Options{
		CurrentVersion:   options.Version,
		RequestedVersion: stringFlag(parsed.flags, "version"),
		CheckOnly:        boolFlag(parsed.flags, "check"),
		DryRun:           boolFlag(parsed.flags, "dry-run"),
		ReleasesBase:     options.Env["OPENCODE_KIT_RELEASE_BASE_URL"],
	})
	if err != nil {
		return err
	}
	if result.Updated && boolFlag(parsed.flags, "restart-service") {
		restartMessages, err := install.RestartService(options.Env)
		if err != nil {
			return err
		}
		result.Messages = append(result.Messages, restartMessages...)
	}
	if boolFlag(parsed.flags, "json") {
		if err := printJSON(options.Stdout, result); err != nil {
			return err
		}
	} else {
		writeLines(options.Stdout, result.Messages)
	}
	return nil
}

func runDrift(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"record": flagBoolean, "quiet": flagBoolean, "upstream-dir": flagString, "modules-dir": flagString, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, driftHelp)
		return nil
	}
	if err := rejectPositionals("drift", parsed); err != nil {
		return err
	}
	modulesDir := stringFlag(parsed.flags, "modules-dir")
	if modulesDir == "" {
		modulesDir = "."
	}
	modulesDir, err = filepath.Abs(modulesDir)
	if err != nil {
		return err
	}
	upstreamDir := stringFlag(parsed.flags, "upstream-dir")
	if upstreamDir == "" {
		home := options.Env["HOME"]
		if home == "" || !filepath.IsAbs(home) {
			home, err = os.UserHomeDir()
			if err != nil {
				return err
			}
		}
		upstreamDir = filepath.Join(home, ".agents", "skills")
	} else {
		upstreamDir, err = filepath.Abs(upstreamDir)
		if err != nil {
			return err
		}
	}
	result, err := drift.Check(modulesDir, upstreamDir, boolFlag(parsed.flags, "record"), boolFlag(parsed.flags, "quiet"))
	if err != nil {
		return err
	}
	for _, skill := range result.Drift {
		fmt.Fprintf(options.Stdout, "DRIFT: %s\n", skill.Name)
		for _, item := range skill.Missing {
			fmt.Fprintf(options.Stdout, "  missing from upstream: %s\n", item)
		}
		for _, item := range skill.Added {
			fmt.Fprintf(options.Stdout, "  added upstream: %s\n", item)
		}
		for _, item := range skill.Changed {
			fmt.Fprintf(options.Stdout, "  changed upstream: %s\n", item)
		}
	}
	writeLines(options.Stdout, result.Messages)
	if !result.OK {
		return &exitError{code: 1}
	}
	return nil
}

func Run(args []string, options Options) int {
	prepared, err := importKit(options)
	if err != nil {
		fmt.Fprintf(options.Stderr, "ERROR: %s\n", err)
		return 1
	}
	options = prepared
	if len(args) == 0 {
		fmt.Fprint(options.Stdout, helpText)
		return 1
	}
	if args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Fprint(options.Stdout, helpText)
		return 0
	}
	if args[0] == "--version" || args[0] == "-v" {
		fmt.Fprintln(options.Stdout, options.Version)
		return 0
	}
	var runErr error
	switch args[0] {
	case "install":
		runErr = runInstall(args[1:], options)
	case "init":
		runErr = runInit(args[1:], options)
	case "modules":
		runErr = runModules(args[1:], options)
	case "presets":
		runErr = runPresets(args[1:], options)
	case "build":
		runErr = runBuild(args[1:], options)
	case "status":
		runErr = runStatus(args[1:], options)
	case "refresh":
		runErr = runRefresh(args[1:], options)
	case "doctor":
		runErr = runDoctor(args[1:], options)
	case "diff":
		runErr = runDiff(args[1:], options)
	case "validate":
		runErr = runValidate(args[1:], options)
	case "uninstall":
		runErr = runUninstall(args[1:], options)
	case "drift":
		runErr = runDrift(args[1:], options)
	case "completion":
		runErr = runCompletion(args[1:], options)
	case "update":
		runErr = runUpdate(args[1:], options)
	default:
		runErr = fmt.Errorf("unknown command: %s", args[0])
	}
	if runErr != nil {
		var exit *exitError
		if errors.As(runErr, &exit) {
			return exit.code
		}
		fmt.Fprintf(options.Stderr, "ERROR: %s\n", runErr)
		return 1
	}
	return 0
}

func SortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
