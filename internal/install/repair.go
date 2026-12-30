package install

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/cggherasim/opencode-kit/internal/schema"
)

type RepairOptions struct {
	ConfigDir   string
	Env         Env
	Assets      fs.FS
	AssetsDir   string
	Schema      *schema.LoadedSchema
	SchemaLabel string
	DryRun      bool
	Version     string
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
		if check.Name == "config schema" || strings.HasPrefix(check.Name, "config schema (") {
			continue
		}
		return true
	}
	return false
}

// RepairProfile runs doctor checks and, when the installation has repairable
// issues, safely re-renders the managed tree and relinks owned entries without
// forcing over non-owned paths.
func RepairProfile(options RepairOptions) (RepairResult, error) {
	doctorOptions := DoctorOptions{
		ConfigDir:   options.ConfigDir,
		Env:         options.Env,
		Assets:      options.Assets,
		AssetsDir:   options.AssetsDir,
		Schema:      options.Schema,
		SchemaLabel: options.SchemaLabel,
	}
	initial, err := DoctorProfile(doctorOptions)
	if err != nil {
		return RepairResult{}, err
	}
	if initial.OK || !doctorNeedsRepair(initial) {
		return RepairResult{DryRun: options.DryRun, Doctor: initial}, nil
	}
	refresh, err := RefreshProfile(RefreshOptions{
		DryRun:    options.DryRun,
		ConfigDir: options.ConfigDir,
		Assets:    options.Assets,
		AssetsDir: options.AssetsDir,
		Env:       options.Env,
		Version:   options.Version,
	})
	if err != nil {
		return RepairResult{}, fmt.Errorf("repair failed: %w", err)
	}
	final, err := DoctorProfile(doctorOptions)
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
