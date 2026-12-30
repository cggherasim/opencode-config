package install

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Env map[string]string

func EnvFromOS() Env {
	env := Env{}
	for _, pair := range os.Environ() {
		if index := strings.IndexByte(pair, '='); index >= 0 {
			env[pair[:index]] = pair[index+1:]
		}
	}
	return env
}

func (e Env) List() []string {
	keys := make([]string, 0, len(e))
	for key := range e {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	list := make([]string, 0, len(keys))
	for _, key := range keys {
		list = append(list, key+"="+e[key])
	}
	return list
}

type Paths struct {
	Home          string
	ConfigBase    string
	DataBase      string
	StateBase     string
	ConfigDir     string
	DataDir       string
	ProfilesDir   string
	UserAssetsDir string
	StateDir      string
	StateFile     string
}

func xdgBase(env Env, name, fallback string) string {
	if value := env[name]; value != "" && filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return fallback
}

func ResolvePaths(env Env, configDirOverride string) (Paths, error) {
	if env == nil {
		env = EnvFromOS()
	}
	home := env["HOME"]
	if home == "" || !filepath.IsAbs(home) {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return Paths{}, err
		}
	}
	configBase := xdgBase(env, "XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	dataBase := xdgBase(env, "XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	stateBase := xdgBase(env, "XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	configDir := filepath.Join(configBase, "opencode")
	if configDirOverride != "" {
		abs, err := filepath.Abs(configDirOverride)
		if err != nil {
			return Paths{}, err
		}
		configDir = abs
	}
	dataDir := filepath.Join(dataBase, "opencode-kit")
	stateDir := filepath.Join(stateBase, "opencode-kit")
	return Paths{
		Home:          home,
		ConfigBase:    configBase,
		DataBase:      dataBase,
		StateBase:     stateBase,
		ConfigDir:     configDir,
		DataDir:       dataDir,
		ProfilesDir:   filepath.Join(dataDir, "profiles"),
		UserAssetsDir: filepath.Join(configBase, "opencode-kit"),
		StateDir:      stateDir,
		StateFile:     filepath.Join(stateDir, "state.json"),
	}, nil
}
