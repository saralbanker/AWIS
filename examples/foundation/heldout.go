package main

import (
	"errors"
	"strings"

	"github.com/awis/awis/internal/foundation"
)

// These pins are reviewed independently of the supplied manifest.
func heldoutApprovals() map[string]foundation.Approval {
	return map[string]foundation.Approval{
		"normalize-species@1.0.0": {ContractSHA256: "ecb216c1ceb029e461bc3e711440438fd1ff714c034bf1983c3b8a2b4df6427e", Handler: fixtureHandler(normalizeSpecies)},
		"classify-species@1.0.0":  {ContractSHA256: "67c1e33fd97cfebd56722184cbf87093e73ca62b961178df7eba14fd97be76a4", Handler: fixtureHandler(classifySpecies)},
		"label-observation@1.0.0": {ContractSHA256: "c39a8f46948fb2bce871e588ed317a0c6a3a68cbd0d20a5eabbac7fcf55ef600", Handler: fixtureHandler(labelObservation)},
	}
}

func normalizeSpecies(in map[string]any) (map[string]any, error) {
	name := strings.ToLower(strings.TrimSpace(in["name"].(string)))
	if name == "" {
		return nil, errors.New("empty synthetic species name")
	}
	return map[string]any{"species": name}, nil
}

// The lookup is a deliberately small synthetic fixture, not a taxonomy service.
func classifySpecies(in map[string]any) (map[string]any, error) {
	group := "other"
	if in["species"].(string) == "robin" {
		group = "bird"
	}
	return map[string]any{"group": group}, nil
}

func labelObservation(in map[string]any) (map[string]any, error) {
	return map[string]any{"label": in["group"].(string) + ": " + in["species"].(string)}, nil
}
