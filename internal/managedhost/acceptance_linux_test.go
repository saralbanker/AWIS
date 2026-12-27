package managedhost_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/awis/awis/internal/managedhost"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type fixtureHandler struct {
	id      string
	execute func(sdk.StepContext) (sdk.StepResult, error)
}

func (h fixtureHandler) ID() string { return h.id }
func (h fixtureHandler) Execute(ctx sdk.StepContext) (sdk.StepResult, error) {
	return h.execute(ctx)
}

func fixture(t *testing.T, path string, calls *atomic.Int32) managedhost.Config {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("the managed profile requires a non-root dedicated service UID")
	}
	if path == "" {
		dir, err := os.MkdirTemp(t.TempDir(), "managed-")
		if err != nil {
			t.Fatal(err)
		}
		path = filepath.Join(dir, "workflow.sqlite")
	}
	const intent = `schema_version: 1
kind: graph
id: guarded-work
version: %[1]s
name: Guarded work
graph:
  inputs: {body: string}
  initial: check
  steps:
    - {id: check, name: Check, component: check@%[1]s, inputs: {body: workflow.inputs.body}}
    - {id: finish, name: Finish, component: finish@%[1]s, inputs: {body: steps.check.outputs.body}}
  transitions:
    - {from: check, to: finish}
`
	cfg := managedhost.Config{Path: path, Ownership: managedhost.Ownership{UID: os.Geteuid(), DedicatedUID: true}}
	for _, version := range []string{"1.0.0", "2.0.0"} {
		catalog := map[string]workflowhost.Binding{}
		var required []string
		for _, action := range []string{"check", "finish"} {
			id := action + "@" + version
			required = append(required, id)
			catalog[id] = workflowhost.Binding{
				Contract: workflowhost.Component{
					ID: action, Version: version, Kind: "native", Handler: id,
					Inputs: map[string]string{"body": "string"}, Outputs: map[string]string{"body": "string"},
					Timeout: "1s", MaxAttempts: 1,
				},
				Handler: fixtureHandler{id, func(sc sdk.StepContext) (sdk.StepResult, error) {
					calls.Add(1)
					return sdk.StepResult{Outputs: map[string]any{"body": sc.Inputs["body"]}}, nil
				}},
			}
		}
		def, handlers, _, err := workflowhost.Compile([]byte(fmt.Sprintf(intent, version)), "fixture", catalog)
		if err != nil {
			t.Fatal(err)
		}
		identity := managedhost.Identity{
			Executable: "approved-test-build", Adapter: "simulation/" + version,
			SemanticConfig: "policy-v1", Dependencies: "fixture-deps-v1", DataSchema: "fixture-data-v1",
		}
		cfg.Versions = append(cfg.Versions, managedhost.Version{
			Definition: *def, Expected: identity, Bound: identity, RequiredHandlers: required, Admit: true,
		})
		cfg.Handlers = append(cfg.Handlers, handlers...)
	}
	return cfg
}

func openFixture(t *testing.T, cfg managedhost.Config) *managedhost.Host {
	t.Helper()
	host, err := managedhost.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	return host
}

func submit(t *testing.T, host *managedhost.Host, version sdk.SemVer) sdk.InstanceID {
	t.Helper()
	id, err := host.Submit(t.Context(), "fixture", "guarded-work", version, map[string]any{"body": "test"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func mutate(t *testing.T, path, statement string, args ...any) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := db.Exec(statement, args...); err != nil {
		t.Fatal(err)
	}
}

func retainedSnapshot(t *testing.T, path string) map[string][][]any {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	result := make(map[string][][]any)
	for _, table := range []string{
		"workflow_definitions", "managed_host_versions", "managed_host_instances", "workflow_instances", "execution_events",
		"schema_version", "audit_log", "step_claims", "signal_inbox", "wait_records", "step_results_cache", "domain_events",
	} {
		rows, err := db.Query("SELECT * FROM " + table + " ORDER BY rowid")
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			_ = rows.Close()
			t.Fatal(err)
		}
		for rows.Next() {
			row := make([]any, len(columns))
			fields := make([]any, len(columns))
			for i := range row {
				fields[i] = &row[i]
			}
			if err := rows.Scan(fields...); err != nil {
				_ = rows.Close()
				t.Fatal(err)
			}
			result[table] = append(result[table], row)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
	}
	return result
}

func TestGuardedStartupRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, sql, diagnostic string
		change                func(*managedhost.Config)
	}{
		{name: "namespace drift", sql: "UPDATE workflow_definitions SET namespace='other' WHERE version='1.0.0'", diagnostic: "definition inventory"},
		{name: "same identity routing drift", sql: "UPDATE workflow_definitions SET definition=json_set(definition,'$.transitions[0].to','check') WHERE version='1.0.0'", diagnostic: "definition inventory"},
		{name: "unknown field", sql: "UPDATE workflow_definitions SET definition=json_set(definition,'$.opaque_capability',true) WHERE version='1.0.0'", diagnostic: "definition inventory"},
		{name: "duplicate field", sql: "UPDATE workflow_definitions SET definition='{\"schema_version\":1,' || substr(definition,2) WHERE version='1.0.0'", diagnostic: "definition inventory"},
		{name: "corrupted definition", sql: "UPDATE workflow_definitions SET definition='{' WHERE version='1.0.0'", diagnostic: "definition inventory"},
		{name: "payload identity", sql: "UPDATE workflow_definitions SET definition=json_set(definition,'$.version','3.0.0') WHERE version='1.0.0'", diagnostic: "definition inventory"},
		{name: "definition schema", sql: "UPDATE workflow_definitions SET definition=json_set(definition,'$.schema_version',2) WHERE version='1.0.0'", diagnostic: "definition inventory"},
		{name: "unsupported database schema", sql: "INSERT INTO schema_version VALUES(9,'2026-12-26T01:01:01Z')", diagnostic: "managed SQLite schema"},
		{name: "missing handler on retained version", diagnostic: "missing native handler", change: func(cfg *managedhost.Config) {
			cfg.Handlers = cfg.Handlers[1:]
		}},
		{name: "same ID executable drift", diagnostic: "executable", change: func(cfg *managedhost.Config) {
			cfg.Versions[0].Bound.Executable = "replacement-build"
			old := cfg.Handlers[0]
			cfg.Handlers[0] = fixtureHandler{old.ID(), func(sdk.StepContext) (sdk.StepResult, error) {
				panic("replacement handler ran before readiness")
			}}
		}},
		{name: "configuration drift", diagnostic: "semantic configuration", change: func(cfg *managedhost.Config) {
			cfg.Versions[0].Bound.SemanticConfig = "changed-policy"
		}},
		{name: "persisted compatibility", diagnostic: "compatibility provenance differs", change: func(cfg *managedhost.Config) {
			cfg.Versions[0].Expected.DataSchema = "changed-schema"
			cfg.Versions[0].Bound.DataSchema = "changed-schema"
		}},
		{name: "unapproved live definition", diagnostic: "definition inventory", change: func(cfg *managedhost.Config) {
			cfg.Versions = cfg.Versions[1:]
			cfg.Handlers = cfg.Handlers[2:]
		}},
		{name: "unapproved dormant trigger", sql: `INSERT INTO workflow_definitions
			SELECT id,'9.9.9',namespace,json_set(definition,'$.version','9.9.9','$.triggers',json('[{"type":"event","config":{"event_type":"invoice"}}]')),registered_at
			FROM workflow_definitions WHERE version='2.0.0'`, diagnostic: "definition inventory"},
		{name: "missing compatibility record", sql: "DELETE FROM managed_host_versions WHERE version='1.0.0'", diagnostic: "definition inventory"},
		{name: "unsupported cancellation", sql: "UPDATE workflow_instances SET cancellation_requested=1", diagnostic: "retained state"},
		{name: "unresolved workflow reference", sql: "UPDATE workflow_instances SET definition_version='9.9.9'", diagnostic: "retained state"},
		{name: "unsupported wait", sql: "INSERT INTO wait_records VALUES('unowned','check','wake','2026-12-26T01:01:01Z',NULL,'fail')", diagnostic: "retained state"},
		{name: "retarget to another approved version", sql: "UPDATE workflow_instances SET definition_version='2.0.0'", diagnostic: "retained state"},
		{name: "unresolved native start", sql: `INSERT INTO execution_events
			SELECT 'stranded-start',instance_id,namespace,'StepStarted','check','{"step_id":"check","attempt":1,"inputs":{"body":"test"}}',emitted_at,2,1
			FROM execution_events WHERE event_type='WorkflowStarted'`, diagnostic: "retained state"},
		{name: "post-handler cache before completion", sql: `INSERT INTO execution_events
			SELECT 'stranded-start',instance_id,namespace,'StepStarted','check','{"step_id":"check","attempt":1,"inputs":{"body":"test"}}',emitted_at,2,1
			FROM execution_events WHERE event_type='WorkflowStarted';
			INSERT INTO step_results_cache
			SELECT instance_id || '/check/1','{"Outputs":{"body":"ambiguous"}}',emitted_at,'2099-12-26T01:02:01Z'
			FROM execution_events WHERE event_type='WorkflowStarted'`, diagnostic: "retained state"},
		{name: "unknown recovery status", sql: "UPDATE workflow_instances SET status='future-status'", diagnostic: "retained state"},
		{name: "orphan claim", sql: "INSERT INTO step_claims VALUES('unowned','check','old-worker','2026-12-26T01:01:01Z','2026-12-26T01:01:02Z')", diagnostic: "retained state"},
		{name: "wait and signal", sql: "INSERT INTO signal_inbox VALUES('signal-1','unowned','wake','{}',NULL,'2026-12-26T01:01:01Z')", diagnostic: "retained state"},
		{name: "pending domain event", sql: "INSERT INTO domain_events VALUES('event-1','fixture','invoice','test','{}','2026-12-26T01:01:01Z',NULL)", diagnostic: "retained state"},
		{name: "cached result", sql: "INSERT INTO step_results_cache VALUES('key','{}','2026-12-26T01:01:01Z','2026-12-26T01:02:01Z')", diagnostic: "retained state"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			cfg := fixture(t, "", &calls)
			host := openFixture(t, cfg)
			submit(t, host, "1.0.0")
			if err := host.Close(); err != nil {
				t.Fatal(err)
			}
			cfg.Versions[0].Admit = false
			if tc.sql != "" {
				mutate(t, cfg.Path, tc.sql)
			}
			if tc.change != nil {
				tc.change(&cfg)
			}
			before := retainedSnapshot(t, cfg.Path)
			refused, err := managedhost.Open(t.Context(), cfg)
			if refused != nil {
				_ = refused.Close()
			}
			if refused != nil || err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("expected refusal containing %q, got %v", tc.diagnostic, err)
			}
			if calls.Load() != 0 || !reflect.DeepEqual(before, retainedSnapshot(t, cfg.Path)) {
				t.Fatal("startup refusal changed stored workflow state or ran a handler")
			}
		})
	}
}

func TestRecheckBeforeRegisteringMissingVersion(t *testing.T) {
	var calls atomic.Int32
	cfg := fixture(t, "", &calls)
	initial := cfg
	initial.Versions = cfg.Versions[:1]
	initial.Handlers = cfg.Handlers[:2]
	host := openFixture(t, initial)
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	mutate(t, cfg.Path, "UPDATE workflow_definitions SET definition='{}'")
	before := retainedSnapshot(t, cfg.Path)
	refused, err := managedhost.Open(t.Context(), cfg)
	if refused != nil {
		_ = refused.Close()
	}
	if refused != nil || err == nil || !strings.Contains(err.Error(), "definition inventory") {
		t.Fatalf("invalid prior registration was admitted: %v", err)
	}
	if !reflect.DeepEqual(before, retainedSnapshot(t, cfg.Path)) || calls.Load() != 0 {
		t.Fatal("refusal changed retained work or registered the remaining version")
	}

	// The fixture restores the bytes as an explicit maintenance action. The
	// managed lifecycle itself never rewrites a registered definition.
	data, err := json.Marshal(cfg.Versions[0].Definition)
	if err != nil {
		t.Fatal(err)
	}
	mutate(t, cfg.Path, "UPDATE workflow_definitions SET definition=?", string(data))
	host = openFixture(t, cfg)
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	after := retainedSnapshot(t, cfg.Path)
	if len(after["workflow_definitions"]) != 2 || len(after["managed_host_versions"]) != 2 ||
		len(after["workflow_instances"]) != 0 || calls.Load() != 0 {
		t.Fatal("restart did not register the missing version without execution")
	}
}

func TestRetainedVersionReopen(t *testing.T) {
	var calls atomic.Int32
	cfg := fixture(t, "", &calls)
	ctx := t.Context()
	host := openFixture(t, cfg)
	original := submit(t, host, "1.0.0")
	if err := host.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	prefix, err := host.Events(ctx, original)
	if err != nil || len(prefix) != 3 {
		t.Fatalf("expected a committed first step, got %v: %v", prefix, err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.Versions[0].Admit = false
	host = openFixture(t, cfg)
	if _, err := host.Submit(ctx, "fixture", "guarded-work", "1.0.0", nil); !errors.Is(err, managedhost.ErrNotAdmitted) {
		t.Fatalf("retained-only v1 admission: %v", err)
	}
	newID := submit(t, host, "2.0.0")
	for range 3 {
		if err := host.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for id, version := range map[sdk.InstanceID]sdk.SemVer{original: "1.0.0", newID: "2.0.0"} {
		inst, err := host.Instance(ctx, id)
		if err != nil || inst.Status != sdk.InstanceStatusCompleted || inst.DefinitionVersion != version {
			t.Fatalf("id %s: instance %v, error %v", id, inst, err)
		}
	}
	history, err := host.Events(ctx, original)
	if err != nil || len(history) != 6 || !reflect.DeepEqual(history[:3], prefix) || calls.Load() != 4 {
		t.Fatalf("wrong recovered prefix or handler count %d: %v", calls.Load(), err)
	}
}

func TestOwnerProbe(t *testing.T) {
	path := os.Getenv("AWIS_TEST_MANAGED_OWNER_PATH")
	if path == "" {
		t.Skip("subprocess owner probe")
	}
	var calls atomic.Int32
	cfg := fixture(t, path, &calls)
	host, err := managedhost.Open(t.Context(), cfg)
	if os.Getenv("AWIS_TEST_MANAGED_OWNER_FREE") == "yes" {
		if err != nil {
			t.Fatal(err)
		}
		if err := host.Close(); err != nil {
			t.Fatal(err)
		}
	} else if !errors.Is(err, managedhost.ErrOwned) {
		if host != nil {
			_ = host.Close()
		}
		t.Fatalf("expected an occupied lease, got %v", err)
	}
}

func ownerProbe(t *testing.T, path, free string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestOwnerProbe$")
	cmd.Env = append(os.Environ(), "AWIS_TEST_MANAGED_OWNER_PATH="+path, "AWIS_TEST_MANAGED_OWNER_FREE="+free)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("owner probe: %v\n%s", err, out)
	}
}

func TestOwnershipPrecedesDatabaseInitialization(t *testing.T) {
	var calls atomic.Int32
	cfg := fixture(t, "", &calls)
	cfg.Ownership.DedicatedUID = false
	if host, err := managedhost.Open(t.Context(), cfg); host != nil || err == nil ||
		!strings.Contains(err.Error(), "ownership") {
		t.Fatalf("unattested ownership was accepted: %v", err)
	}
	if _, err := os.Stat(cfg.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unattested startup touched the database path: %v", err)
	}
	cfg.Ownership.DedicatedUID = true
	openFixture(t, cfg)
	other := filepath.Join(filepath.Dir(cfg.Path), "another.db")
	ownerProbe(t, other, "no")
	if _, err := os.Stat(other); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("competing startup touched a sibling path: %v", err)
	}
}

func TestOwnerRemainsHeldUntilTimedOutHandlerDrains(t *testing.T) {
	var calls atomic.Int32
	cfg := fixture(t, "", &calls)
	enter := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	cfg.Handlers[0] = fixtureHandler{cfg.Handlers[0].ID(), func(sc sdk.StepContext) (sdk.StepResult, error) {
		close(enter)
		<-release
		return sdk.StepResult{Outputs: map[string]any{"body": sc.Inputs["body"]}}, nil
	}}
	host := openFixture(t, cfg)
	ownerProbe(t, cfg.Path, "no")
	submit(t, host, "1.0.0")
	ticked := make(chan error, 1)
	go func() { ticked <- host.Tick(t.Context()) }()
	select {
	case <-enter:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not enter")
	}
	select {
	case err := <-ticked:
		if err != nil {
			t.Fatalf("tick: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("native timeout did not return from Tick")
	}
	closed := make(chan error, 1)
	go func() { closed <- host.Close() }()
	ownerProbe(t, cfg.Path, "no")
	select {
	case err := <-closed:
		t.Fatalf("close returned before handler drained: %v", err)
	default:
	}
	release <- struct{}{}
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("close did not return after drain")
	}
	ownerProbe(t, cfg.Path, "yes")
}

func TestHostOperationsRequireReadiness(t *testing.T) {
	var host managedhost.Host
	ctx := t.Context()
	if _, err := host.Submit(ctx, "fixture", "guarded-work", "1.0.0", nil); !errors.Is(err, managedhost.ErrNotReady) {
		t.Fatalf("submit before readiness: %v", err)
	}
	for _, err := range []error{host.Tick(ctx), host.Signal(ctx, "test", "wake", nil), host.Cancel(ctx, "test", "cancel", false)} {
		if !errors.Is(err, managedhost.ErrNotReady) {
			t.Fatalf("operation before readiness: %v", err)
		}
	}
}
