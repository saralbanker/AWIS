package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/foundation"
)

type pilotDiagnostic struct {
	code    string
	message string
}

func (e pilotDiagnostic) Error() string { return e.message }

func listOperations(enc *json.Encoder, catalog foundation.Catalog) error {
	refs := make([]string, 0, len(catalog.Operations))
	for _, operation := range catalog.Operations {
		refs = append(refs, operation.Ref)
	}
	return enc.Encode(struct {
		Namespace string   `json:"namespace"`
		Admission string   `json:"admission"`
		Refs      []string `json:"refs"`
	}{catalog.Namespace, catalog.Admission, refs})
}

func inspectOperation(enc *json.Encoder, catalog foundation.Catalog, ref string) error {
	for _, operation := range catalog.Operations {
		if operation.Ref == ref {
			catalog.Operations = []foundation.Operation{operation}
			return enc.Encode(catalog)
		}
	}
	return pilotDiagnostic{"unresolved_component", fmt.Sprintf("no declaration for exact reference %q", ref)}
}

type changedDependency struct {
	Ref           string `json:"ref"`
	Status        string `json:"status"`
	LockedSHA256  string `json:"locked_sha256"`
	CatalogSHA256 string `json:"catalog_sha256,omitempty"`
}

// Report drift against the selected contracts recorded in a local lock.
// The report is advisory. Build and verify still enforce the trusted inputs.
func reportDrift(enc *json.Encoder, catalog foundation.Catalog, ws *workspace.Workspace, directory string) error {
	raw, err := ws.Read(directory + "/foundation.lock.json")
	if err != nil {
		return err
	}
	var lock foundation.Lock
	if err := json.Unmarshal(raw, &lock); err != nil || lock.SchemaVersion != 1 || lock.Profile != catalog.Profile ||
		lock.Namespace != catalog.Namespace || len(lock.Dependencies) == 0 || len(lock.Dependencies) != len(lock.Components) {
		return pilotDiagnostic{"invalid_lock", "provide a version 1 foundation lock for this catalog namespace and profile"}
	}

	current := make(map[string]string, len(catalog.Operations))
	for _, operation := range catalog.Operations {
		current[operation.Ref] = operation.SHA256
	}
	changes := make([]changedDependency, 0)
	for i, selected := range lock.Dependencies {
		if selected.Ref != lock.Components[i] || len(selected.ContractSHA256) != 64 {
			return pilotDiagnostic{"invalid_lock", "the lock requires matching exact component references and contract digests"}
		}
		actual := current[selected.Ref]
		if actual == selected.ContractSHA256 {
			continue
		}
		status := "changed"
		if actual == "" {
			status = "missing"
		}
		changes = append(changes, changedDependency{selected.Ref, status, selected.ContractSHA256, actual})
	}
	slices.SortFunc(changes, func(a, b changedDependency) int { return strings.Compare(a.Ref, b.Ref) })
	return enc.Encode(struct {
		Namespace string              `json:"namespace"`
		Workflow  string              `json:"workflow"`
		Version   string              `json:"version"`
		Checked   int                 `json:"checked"`
		Changes   []changedDependency `json:"changes"`
	}{lock.Namespace, lock.ID, lock.Version, len(lock.Dependencies), changes})
}
