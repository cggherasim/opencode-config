package cli

import (
	"fmt"
	"strings"
)

type completionFlagSpec struct {
	name        string
	description string
	value       bool
}

type completionCommandSpec struct {
	name        string
	description string
	flags       []completionFlagSpec
}

var completionShells = []string{"bash", "zsh", "fish", "powershell"}

var completionGlobalFlags = []completionFlagSpec{
	{name: "--help", description: "Show help"},
	{name: "--version", description: "Show the package version"},
}

var completionCommands = []completionCommandSpec{
	{name: "install", description: "Resolve and install modules or presets", flags: []completionFlagSpec{
		{name: "--force", description: "Back up and replace conflicting paths"},
		{name: "--dry-run", description: "Show planned actions without changing files"},
		{name: "--restart-service", description: "Force restart the OpenCode background service"},
		{name: "--no-restart-service", description: "Do not restart the OpenCode background service"},
		{name: "--config-dir", description: "Use a custom OpenCode config directory", value: true},
		{name: "--user-dir", description: "Use a custom user modules/presets root", value: true},
	}},
	{name: "init", description: "Create a user module or preset scaffold", flags: []completionFlagSpec{
		{name: "--description", description: "Set description", value: true},
		{name: "--modules", description: "Comma-separated module IDs", value: true},
		{name: "--user-dir", description: "Use a custom user modules/presets root", value: true},
	}},
	{name: "modules", description: "List available modules", flags: []completionFlagSpec{
		{name: "--json", description: "Print modules as JSON"},
		{name: "--user-dir", description: "Use a custom user modules/presets root", value: true},
	}},
	{name: "presets", description: "List available presets", flags: []completionFlagSpec{
		{name: "--json", description: "Print presets as JSON"},
		{name: "--user-dir", description: "Use a custom user modules/presets root", value: true},
	}},
	{name: "build", description: "Render modules/presets or write the full tree", flags: []completionFlagSpec{
		{name: "--out", description: "Write the resolved tree to a directory", value: true},
		{name: "--user-dir", description: "Use a custom user modules/presets root", value: true},
	}},
	{name: "status", description: "Show the active installation and link health", flags: []completionFlagSpec{
		{name: "--json", description: "Print machine-readable JSON"},
		{name: "--short", description: "Print a single-line status summary"},
		{name: "--config-dir", description: "Use a custom OpenCode config directory", value: true},
	}},
	{name: "refresh", description: "Re-render and relink the active modules", flags: []completionFlagSpec{
		{name: "--dry-run", description: "Show planned actions without changing files"},
		{name: "--restart-service", description: "Force restart the OpenCode background service"},
		{name: "--no-restart-service", description: "Do not restart the OpenCode background service"},
		{name: "--config-dir", description: "Use a custom OpenCode config directory", value: true},
		{name: "--user-dir", description: "Override the recorded user content directory", value: true},
	}},
	{name: "doctor", description: "Validate the active installation and config", flags: []completionFlagSpec{
		{name: "--schema", description: "Validate against the OpenCode JSON schema"},
		{name: "--schema-file", description: "Validate against a local JSON schema file", value: true},
		{name: "--json", description: "Print machine-readable JSON"},
		{name: "--config-dir", description: "Use a custom OpenCode config directory", value: true},
		{name: "--user-dir", description: "Override the recorded user content directory", value: true},
		{name: "--fix", description: "Repair safe issues found by doctor"},
		{name: "--dry-run", description: "Show repair actions without changing files"},
		{name: "--restart-service", description: "Force restart the OpenCode background service"},
		{name: "--no-restart-service", description: "Do not restart the OpenCode background service"},
	}},
	{name: "diff", description: "Preview config and file differences", flags: []completionFlagSpec{
		{name: "--user-dir", description: "Use a custom user modules/presets root", value: true},
		{name: "--config-dir", description: "Use a custom OpenCode config directory", value: true},
		{name: "--json", description: "Print machine-readable JSON"},
		{name: "--exit-code", description: "Exit with status 1 when differences exist"},
	}},
	{name: "validate", description: "Validate a config file or rendered tree", flags: []completionFlagSpec{
		{name: "--schema", description: "Validate against the OpenCode JSON schema"},
		{name: "--schema-file", description: "Validate against a local JSON schema file", value: true},
		{name: "--json", description: "Print machine-readable JSON"},
	}},
	{name: "uninstall", description: "Remove symlinks owned by opencode-kit", flags: []completionFlagSpec{
		{name: "--dry-run", description: "Show planned actions without changing files"},
		{name: "--purge", description: "Also remove managed module data"},
		{name: "--config-dir", description: "Use a custom OpenCode config directory", value: true},
	}},
	{name: "drift", description: "Check skill override snapshots against upstream copies", flags: []completionFlagSpec{
		{name: "--record", description: "Record current upstream hashes into the manifest"},
		{name: "--quiet", description: "Suppress the success message"},
		{name: "--upstream-dir", description: "Directory containing upstream copies", value: true},
		{name: "--modules-dir", description: "Repository checkout containing modules/", value: true},
	}},
	{name: "update", description: "Update the opencode-kit binary", flags: []completionFlagSpec{
		{name: "--check", description: "Check whether an update is available"},
		{name: "--version", description: "Install a specific release tag", value: true},
		{name: "--dry-run", description: "Show the planned update without changing the binary"},
		{name: "--restart-service", description: "Restart the OpenCode background service after updating"},
		{name: "--json", description: "Print machine-readable JSON"},
	}},
	{name: "completion", description: "Generate or install shell completion scripts", flags: []completionFlagSpec{
		{name: "--install", description: "Install completion to the shell's standard user location"},
		{name: "--shell", description: "Shell to install completion for", value: true},
		{name: "--dry-run", description: "Show install path without writing files"},
	}},
}

func completionCommandFlags(command completionCommandSpec) []completionFlagSpec {
	flags := make([]completionFlagSpec, 0, len(command.flags)+1)
	flags = append(flags, command.flags...)
	flags = append(flags, completionFlagSpec{name: "--help", description: "Show help"})
	return flags
}

func completionCommandNames() []string {
	names := make([]string, 0, len(completionCommands))
	for _, command := range completionCommands {
		names = append(names, command.name)
	}
	return names
}

func completionFlagNames(command completionCommandSpec) []string {
	flags := completionCommandFlags(command)
	names := make([]string, 0, len(flags)+len(completionShells))
	for _, flag := range flags {
		names = append(names, flag.name)
	}
	if command.name == "completion" {
		names = append(names, completionShells...)
	}
	return names
}

func bashCompletion() string {
	var builder strings.Builder
	builder.WriteString("# bash completion for opencode-kit\n")
	builder.WriteString("_opencode_kit() {\n")
	builder.WriteString("    local cur cmd\n")
	builder.WriteString("    COMPREPLY=()\n")
	builder.WriteString("    cur=\"${COMP_WORDS[COMP_CWORD]}\"\n")
	builder.WriteString("    if [ \"$COMP_CWORD\" -eq 1 ]; then\n")
	topLevel := append(completionCommandNames(), "--help", "--version")
	fmt.Fprintf(&builder, "        COMPREPLY=( $(compgen -W %q -- \"$cur\") )\n", strings.Join(topLevel, " "))
	builder.WriteString("        return 0\n")
	builder.WriteString("    fi\n")
	builder.WriteString("    cmd=\"${COMP_WORDS[1]}\"\n")
	builder.WriteString("    case \"$cmd\" in\n")
	for _, command := range completionCommands {
		fmt.Fprintf(&builder, "        %s)\n", command.name)
		fmt.Fprintf(&builder, "            COMPREPLY=( $(compgen -W %q -- \"$cur\") )\n", strings.Join(completionFlagNames(command), " "))
		builder.WriteString("            ;;\n")
	}
	builder.WriteString("    esac\n")
	builder.WriteString("}\n")
	builder.WriteString("complete -F _opencode_kit opencode-kit\n")
	return builder.String()
}

func zshCompletion() string {
	var builder strings.Builder
	builder.WriteString("#compdef opencode-kit\n\n")
	builder.WriteString("_opencode_kit() {\n")
	builder.WriteString("  local -a commands\n")
	builder.WriteString("  commands=(\n")
	for _, command := range completionCommands {
		fmt.Fprintf(&builder, "    '%s:%s'\n", command.name, command.description)
	}
	builder.WriteString("  )\n")
	builder.WriteString("  _arguments -C \\\n")
	builder.WriteString("    '1:command:->command' \\\n")
	builder.WriteString("    '*::arg:->args'\n")
	builder.WriteString("  case $state in\n")
	builder.WriteString("    command)\n")
	builder.WriteString("      _describe 'command' commands\n")
	builder.WriteString("      ;;\n")
	builder.WriteString("    args)\n")
	builder.WriteString("      case $words[1] in\n")
	for _, command := range completionCommands {
		fmt.Fprintf(&builder, "        %s)\n", command.name)
		if command.name == "completion" {
			fmt.Fprintf(&builder, "          _values 'shell' %s\n", strings.Join(completionShells, " "))
		} else {
			builder.WriteString("          _arguments \\\n")
			flags := completionCommandFlags(command)
			for index, flag := range flags {
				if flag.value {
					fmt.Fprintf(&builder, "            '%s[%s]:value:_files'", flag.name, flag.description)
				} else {
					fmt.Fprintf(&builder, "            '%s[%s]'", flag.name, flag.description)
				}
				if index < len(flags)-1 {
					builder.WriteString(" \\\n")
				} else {
					builder.WriteString("\n")
				}
			}
		}
		builder.WriteString("          ;;\n")
	}
	builder.WriteString("      esac\n")
	builder.WriteString("      ;;\n")
	builder.WriteString("  esac\n")
	builder.WriteString("}\n")
	builder.WriteString("_opencode_kit \"$@\"\n")
	return builder.String()
}

func fishFlagLine(condition string, flag completionFlagSpec) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "complete -c opencode-kit %s -l %s", condition, strings.TrimPrefix(flag.name, "--"))
	if flag.value {
		builder.WriteString(" -r")
	}
	fmt.Fprintf(&builder, " -d %q", flag.description)
	return builder.String()
}

func fishCompletion() string {
	var builder strings.Builder
	builder.WriteString("# fish completion for opencode-kit\n")
	for _, command := range completionCommands {
		fmt.Fprintf(&builder, "complete -c opencode-kit -n \"__fish_use_subcommand\" -a %s -d %q\n", command.name, command.description)
	}
	for _, flag := range completionGlobalFlags {
		builder.WriteString(fishFlagLine("", flag))
		builder.WriteString("\n")
	}
	for _, command := range completionCommands {
		condition := fmt.Sprintf("-n \"__fish_seen_subcommand_from %s\"", command.name)
		for _, flag := range completionCommandFlags(command) {
			builder.WriteString(fishFlagLine(condition, flag))
			builder.WriteString("\n")
		}
		if command.name == "completion" {
			for _, shell := range completionShells {
				fmt.Fprintf(&builder, "complete -c opencode-kit %s -a %s\n", condition, shell)
			}
		}
	}
	return builder.String()
}

func powershellCompletion() string {
	var builder strings.Builder
	builder.WriteString("# PowerShell completion for opencode-kit\n")
	builder.WriteString("Register-ArgumentCompleter -Native -CommandName opencode-kit -ScriptBlock {\n")
	builder.WriteString("    param($wordToComplete, $commandAst, $cursorPosition)\n")
	builder.WriteString("    $tokens = @($commandAst.CommandElements | ForEach-Object { $_.Extent.Text })\n")
	builder.WriteString("    $command = if ($tokens.Count -ge 2) { $tokens[1] } else { '' }\n")
	builder.WriteString("    $commands = @(")
	for index, name := range completionCommandNames() {
		if index > 0 {
			builder.WriteString(", ")
		}
		fmt.Fprintf(&builder, "'%s'", name)
	}
	builder.WriteString(")\n")
	builder.WriteString("    $flags = @{\n")
	for _, command := range completionCommands {
		fmt.Fprintf(&builder, "        '%s' = @(", command.name)
		for index, name := range completionFlagNames(command) {
			if index > 0 {
				builder.WriteString(", ")
			}
			fmt.Fprintf(&builder, "'%s'", name)
		}
		builder.WriteString(")\n")
	}
	builder.WriteString("    }\n")
	builder.WriteString("    if (-not $command -or $command.StartsWith('-')) {\n")
	builder.WriteString("        $candidates = @($commands) + @('--help', '--version')\n")
	builder.WriteString("    } elseif ($flags.ContainsKey($command)) {\n")
	builder.WriteString("        $candidates = $flags[$command]\n")
	builder.WriteString("    } else {\n")
	builder.WriteString("        $candidates = @()\n")
	builder.WriteString("    }\n")
	builder.WriteString("    $candidates | Where-Object { $_ -like \"$wordToComplete*\" } | ForEach-Object {\n")
	builder.WriteString("        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)\n")
	builder.WriteString("    }\n")
	builder.WriteString("}\n")
	return builder.String()
}

func completionScript(shell string) (string, error) {
	switch strings.ToLower(shell) {
	case "bash":
		return bashCompletion(), nil
	case "zsh":
		return zshCompletion(), nil
	case "fish":
		return fishCompletion(), nil
	case "powershell":
		return powershellCompletion(), nil
	default:
		return "", fmt.Errorf("unsupported shell: %s (supported: %s)", shell, strings.Join(completionShells, ", "))
	}
}

func runCompletion(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"install": flagBoolean, "shell": flagString, "dry-run": flagBoolean, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, completionHelp)
		return nil
	}
	if boolFlag(parsed.flags, "install") {
		if len(parsed.positionals) > 1 {
			return fmt.Errorf("completion --install accepts at most one shell argument")
		}
		shell := stringFlag(parsed.flags, "shell")
		if len(parsed.positionals) == 1 {
			if shell != "" {
				return fmt.Errorf("use either --shell or a positional shell, not both")
			}
			shell = parsed.positionals[0]
		}
		if shell == "" {
			shell = detectShell(options.Env)
			if shell == "" {
				return fmt.Errorf("could not detect shell from SHELL; use --shell bash|zsh|fish|powershell")
			}
		}
		script, err := completionScript(shell)
		if err != nil {
			return err
		}
		return installCompletion(strings.ToLower(shell), script, options, boolFlag(parsed.flags, "dry-run"))
	}
	if len(parsed.positionals) != 1 {
		return fmt.Errorf("usage: opencode-kit completion <bash|zsh|fish|powershell>")
	}
	script, err := completionScript(parsed.positionals[0])
	if err != nil {
		return err
	}
	fmt.Fprint(options.Stdout, script)
	return nil
}
