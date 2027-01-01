package install

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/cggherasim/opencode-kit/internal/schema"
)

type RepairOptions struct {
	ConfigDir        string
	Env              Env
	Assets           fs.FS
	UserDir          string
	Schema           *schema.LoadedSchema
	SchemaLabel      string
	DryRun           bool
	RestartService   bool
	NoRestartService bool
	Version          string
}

type RepairResult struct {
	Repaired bool         `json:"repaired"`
	DryRun   bool         `json:"dryRun"`
	Messages []string     `json:"messages,omitempty"`
	Doctor   DoctorResult `json:"doctor"`
}

func doctorNeedsRepair(result DoctorResult) bool {
	for _, check := range result.Checks {
		if check.OK {
			continue
		}
		if check.Name == "config schema" || strings.HasPrefix(check.Name, "config schema (") ||
			check.Name == "content registry" || check.Name == "user overrides" {
			continue
		}
		return true
	}
	return false
}

// Repair runs doctor checks and, when the installation has repairable
// issues, safely re-renders the managed tree and relinks owned entries without
// forcing over non-owned paths.
func Repair(options RepairOptions) (RepairResult, error) {
	doctorOptions := DoctorOptions{
		ConfigDir:   options.ConfigDir,
		Env:         options.Env,
		Assets:      options.Assets,
		UserDir:     options.UserDir,
		Schema:      options.Schema,
		SchemaLabel: options.SchemaLabel,
	}
	initial, err := Doctor(doctorOptions)
	if err != nil {
		return RepairResult{}, err
	}
	if initial.OK || !doctorNeedsRepair(initial) {
		return RepairResult{DryRun: options.DryRun, Doctor: initial}, nil
	}
	refresh, err := Refresh(RefreshOptions{
		DryRun:           options.DryRun,
		RestartService:   options.RestartService,
		NoRestartService: options.NoRestartService,
		ConfigDir:        options.ConfigDir,
		Assets:           options.Assets,
		UserDir:          options.UserDir,
		Env:              options.Env,
		Version:          options.Version,
	})
	if err != nil {
		return RepairResult{}, fmt.Errorf("repair failed: %w", err)
	}
	final, err := Doctor(doctorOptions)
	if err != nil {
		return RepairResult{}, err
	}
	return RepairResult{
		Repaired: !options.DryRun,
		DryRun:   options.DryRun,
		Messages: refresh.Messages,
		Doctor:   final,
	}, nil
}
