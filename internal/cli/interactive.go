package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"unicode"

	"github.com/cggherasim/opencode-kit/internal/assets"
)

func splitPromptTokens(line string) []string {
	return strings.FieldsFunc(line, func(r rune) bool {
		return r == ',' || unicode.IsSpace(r)
	})
}

func promptLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimSpace(strings.TrimRight(line, "\r\n")), nil
}

func promptInstallNames(stdin io.Reader, stdout io.Writer, fsys fs.FS) ([]string, error) {
	if stdin == nil {
		return nil, fmt.Errorf("interactive selection requires stdin; pass preset or module names")
	}
	presets, err := assets.ListPresets(fsys)
	if err != nil {
		return nil, err
	}
	modules, err := assets.ListModules(fsys)
	if err != nil {
		return nil, err
	}
	fmt.Fprintln(stdout, "Select presets (comma-separated numbers or IDs, 0 for custom modules only):")
	for index, preset := range presets {
		fmt.Fprintf(stdout, "  %d. %s - %s [%s]\n", index+1, preset.Name, preset.Description, strings.Join(preset.Modules, ", "))
	}
	fmt.Fprintln(stdout, "  0. custom modules only")
	fmt.Fprint(stdout, "Selection [starter]: ")

	reader := bufio.NewReader(stdin)
	line, err := promptLine(reader)
	if err != nil {
		if errors.Is(err, io.EOF) {
			names := make([]string, 0, len(presets))
			for _, preset := range presets {
				names = append(names, preset.Name)
			}
			return nil, fmt.Errorf("no selection provided; pass preset or module names (available presets: %s)", strings.Join(names, ", "))
		}
		return nil, err
	}

	var selected []string
	tokens := splitPromptTokens(line)
	if len(tokens) == 0 {
		selected = append(selected, "starter")
	} else {
		for _, token := range tokens {
			if token == "0" || strings.EqualFold(token, "custom") {
				continue
			}
			if index, convErr := strconv.Atoi(token); convErr == nil {
				if index < 1 || index > len(presets) {
					return nil, fmt.Errorf("invalid preset selection: %s", token)
				}
				selected = append(selected, presets[index-1].Name)
				continue
			}
			found := false
			for _, preset := range presets {
				if preset.Name == token {
					selected = append(selected, token)
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("unknown preset: %s", token)
			}
		}
	}

	fmt.Fprintln(stdout, "Optional extra modules (comma-separated numbers or IDs, blank for none):")
	for index, module := range modules {
		fmt.Fprintf(stdout, "  %d. %s - %s\n", index+1, module.Name, module.Description)
	}
	fmt.Fprint(stdout, "Extra modules: ")
	line, err = promptLine(reader)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	for _, token := range splitPromptTokens(line) {
		if index, convErr := strconv.Atoi(token); convErr == nil {
			if index < 1 || index > len(modules) {
				return nil, fmt.Errorf("invalid module selection: %s", token)
			}
			selected = append(selected, modules[index-1].Name)
			continue
		}
		found := false
		for _, module := range modules {
			if module.Name == token {
				selected = append(selected, token)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown module: %s", token)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("no presets or modules selected")
	}
	return selected, nil
}
