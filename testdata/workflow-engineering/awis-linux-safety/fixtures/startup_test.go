package triage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	v1 "example.com/trial/w1-generated/triage/generated_v1"
	v2 "example.com/trial/w1-generated/triage/generated_v2"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
	_ "modernc.org/sqlite"
)

type startupDefinition struct {
	ID        string
	Version   string
	Namespace string
	Digest    string
}

type startupInstance struct {
	ID           string
	DefinitionID string
	Version      string
	Namespace    string
	Status       string
	Digest       string
}

type startupEvent struct {
	InstanceID string
	Sequence   int
	Type       string
	Step       string
	Digest     string
}

type startupSnapshot struct {
	Definitions   []startupDefinition
	Instances     []startupInstance
	Events        []startupEvent
	SchemaVersion int
}

type startupReceipt struct {
	Instance string
	Step     string
	Attempt  int
	Ticket   string
}

type startupReceiptHandler struct {
	sdk.StepHandler
	path string
}

func (h startupReceiptHandler) Execute(ctx sdk.StepContext) (sdk.StepResult, error) {
	// The local sink is outside SQLite and independent of application Stores.
	// Record the simulated call at handler entry, before delegating to the app.
	switch ctx.StepID {
	case "assign-oncall", "page-oncall", "queue-ticket":
		file, err := os.OpenFile(h.path, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return sdk.StepResult{}, fmt.Errorf("receipt sink: %w", err)
		}
		ticket, _ := ctx.Inputs["ticket_id"].(string)
		err = json.NewEncoder(file).Encode(startupReceipt{ctx.InstanceID, ctx.StepID, ctx.Attempt, ticket})
		if closeErr := file.Close(); closeErr != nil {
			return sdk.StepResult{}, fmt.Errorf("close receipt sink: %w", closeErr)
		}
		if err != nil {
			return sdk.StepResult{}, fmt.Errorf("write receipt sink: %w", err)
		}
	}
	return h.StepHandler.Execute(ctx)
}

func startupReceipts(t *testing.T, path string) []startupReceipt {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []startupReceipt
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if len(line) == 0 {
			continue
		}
		var receipt startupReceipt
		if err := json.Unmarshal([]byte(line), &receipt); err != nil {
			t.Fatalf("malformed simulated receipt: %v", err)
		}
		out = append(out, receipt)
	}
	return out
}

func startupDigest(raw []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func startupDefinitionDigest(t *testing.T, def *sdk.WorkflowDefinition) string {
	t.Helper()
	raw, err := json.Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	return startupDigest(raw)
}

func startupRead(t *testing.T, ctx context.Context, path string) startupSnapshot {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	read := func(query string, scan func(*sql.Rows) error) {
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			t.Fatalf("query startup evidence: %v", err)
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				t.Fatalf("scan startup evidence: %v", err)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("iterate startup evidence: %v", err)
		}
	}
	var snap startupSnapshot
	if err := db.QueryRowContext(ctx, "SELECT MAX(version) FROM schema_version").Scan(&snap.SchemaVersion); err != nil {
		t.Fatalf("read startup schema version: %v", err)
	}
	read("SELECT id, version, namespace, definition FROM workflow_definitions ORDER BY id, version", func(rows *sql.Rows) error {
		var def startupDefinition
		var raw []byte
		if err := rows.Scan(&def.ID, &def.Version, &def.Namespace, &raw); err != nil {
			return err
		}
		def.Digest = startupDigest(raw)
		snap.Definitions = append(snap.Definitions, def)
		return nil
	})
	read("SELECT instance_id, definition_id, definition_version, namespace, status, current_steps, variables, started_at, updated_at, completed_at, version, cancellation_requested FROM workflow_instances ORDER BY instance_id", func(rows *sql.Rows) error {
		var inst startupInstance
		var steps, variables, started, updated string
		var completed *string
		var revision, canceled int
		if err := rows.Scan(&inst.ID, &inst.DefinitionID, &inst.Version, &inst.Namespace, &inst.Status, &steps, &variables, &started, &updated, &completed, &revision, &canceled); err != nil {
			return err
		}
		row, err := json.Marshal([]any{inst.ID, inst.DefinitionID, inst.Version, inst.Namespace, inst.Status, steps, variables, started, updated, completed, revision, canceled})
		if err != nil {
			return err
		}
		inst.Digest = startupDigest(row)
		snap.Instances = append(snap.Instances, inst)
		return nil
	})
	read("SELECT instance_id, sequence_num, event_type, COALESCE(step_id, ''), event_id, namespace, payload, emitted_at, schema_version FROM execution_events ORDER BY instance_id, sequence_num", func(rows *sql.Rows) error {
		var event startupEvent
		var id, namespace, payload, emitted string
		var version int
		if err := rows.Scan(&event.InstanceID, &event.Sequence, &event.Type, &event.Step, &id, &namespace, &payload, &emitted, &version); err != nil {
			return err
		}
		row, err := json.Marshal([]any{id, event.InstanceID, namespace, event.Type, event.Step, payload, emitted, event.Sequence, version})
		if err != nil {
			return err
		}
		event.Digest = startupDigest(row)
		snap.Events = append(snap.Events, event)
		return nil
	})
	return snap
}

func startupCompile(t *testing.T, stores *Stores) (*sdk.WorkflowDefinition, *sdk.WorkflowDefinition, []sdk.StepHandler) {
	t.Helper()
	state := newDomainState(stores)
	def1, handlers1, _, err := v1.Compile(&adapterV1{state: state})
	if err != nil {
		t.Fatal(err)
	}
	def2, handlers2, _, err := v2.Compile(&adapterV2{state: state})
	if err != nil {
		t.Fatal(err)
	}
	return def1, def2, append(handlers1, handlers2...)
}

func startupInput(ticket string, critical bool) InputV1 {
	in := InputV1{
		TicketID: ticket, CustomerTier: "enterprise", Subject: "Security outage detected",
		Body: "Unauthorized access attempt during outage", ReportedAt: "2026-12-01T00:00:00Z",
	}
	if !critical {
		in.CustomerTier, in.Subject, in.Body = "trial", "Question about billing", "How do I find my receipt?"
	}
	return in
}

func startupSeed(t *testing.T, ctx context.Context, path, scenario string) (string, []startupDefinition) {
	t.Helper()
	stores := NewStores()
	def1, def2, handlers := startupCompile(t, stores)
	selected := []startupDefinition{
		{def1.ID, string(def1.Version), def1.Namespace, startupDefinitionDigest(t, def1)},
		{def2.ID, string(def2.Version), def2.Namespace, startupDefinitionDigest(t, def2)},
	}
	switch scenario {
	case "changed-namespace":
		def1.Namespace = "safety-fixture-other"
	case "reversed-routing":
		changed := 0
		for i := range def1.Transitions {
			tr := &def1.Transitions[i]
			if tr.From != "assess-sla" {
				continue
			}
			switch tr.To {
			case "assign-oncall":
				tr.To = "draft-reply"
				changed++
			case "draft-reply":
				tr.To = "assign-oncall"
				changed++
			}
		}
		if changed != 2 {
			t.Fatalf("expected two reversible routing edges, got %d", changed)
		}
	}
	h, err := workflowhost.Open(path, handlers...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := h.Register(ctx, *def1); err != nil {
		t.Fatalf("seed triage definition: %v", err)
	}
	if scenario != "unselected-live" {
		return "", selected
	}
	hidden := *def1
	hidden.Version = "9.9.9"
	if err := h.Register(ctx, hidden); err != nil {
		t.Fatalf("seed unselected version: %v", err)
	}
	in := startupInput("TKT-8900", true)
	instanceID, err := h.Submit(ctx, hidden.Namespace, hidden.ID, hidden.Version, map[string]any{
		"ticket_id": in.TicketID, "customer_tier": in.CustomerTier, "subject": in.Subject, "body": in.Body, "reported_at": in.ReportedAt,
	})
	if err != nil {
		t.Fatalf("seed unselected instance: %v", err)
	}
	if err := h.Tick(ctx); err != nil {
		t.Fatalf("seed unselected first tick: %v", err)
	}
	if !reflect.DeepEqual(stores, NewStores()) {
		t.Fatalf("seed mutated app store: %+v", stores)
	}
	return string(instanceID), selected
}

// startupLocalPreflight is a verifier-side control over an exclusively owned
// scratch database. It uses read-only SQL because the frozen host has no
// read API for the stored definition inventory. It conservatively compares
// all stored definitions and is not a production assembly or authorization API.
func startupLocalPreflight(snap startupSnapshot, selected []startupDefinition) error {
	for _, stored := range snap.Definitions {
		found := false
		for _, want := range selected {
			if want.ID == stored.ID && want.Version == stored.Version {
				found = true
				if want != stored {
					return fmt.Errorf("stored definition drift: %s@%s", stored.ID, stored.Version)
				}
				break
			}
		}
		if !found {
			return fmt.Errorf("unselected stored definition: %s@%s", stored.ID, stored.Version)
		}
	}
	for _, inst := range snap.Instances {
		found := false
		for _, stored := range snap.Definitions {
			if inst.DefinitionID == stored.ID && inst.Version == stored.Version && inst.Namespace == stored.Namespace {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("instance references missing definition: %s@%s", inst.DefinitionID, inst.Version)
		}
	}
	return nil
}

func startupInstrumentedOpen(t *testing.T, ctx context.Context, path, receipts string, stores *Stores) (PersistentHost, error) {
	t.Helper()
	def1, def2, handlers := startupCompile(t, stores)
	for i, h := range handlers {
		handlers[i] = startupReceiptHandler{h, receipts}
	}
	h, err := workflowhost.Open(path, handlers...)
	if err != nil {
		return nil, err
	}
	for _, def := range []*sdk.WorkflowDefinition{def1, def2} {
		if err := registerIfAbsent(ctx, h, *def); err != nil {
			if closeErr := h.Close(); closeErr != nil {
				t.Error(closeErr)
			}
			return nil, err
		}
	}
	return &persistentHost{host: h, namespace: def1.Namespace, id: def1.ID}, nil
}

func startupError(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

type startupObservation struct {
	Seed                   startupSnapshot
	AfterOpen              startupSnapshot
	AfterSubmit            startupSnapshot
	AfterDrive             startupSnapshot
	Selected               []startupDefinition
	OpenCalled             bool
	OpenError              string
	Ready                  bool
	SubmitCalled           bool
	SubmitError            string
	SubmittedID            string
	DispatchCalled         bool
	Result                 RunResult
	HiddenID               string
	Hidden                 *InstanceInspection
	Stores                 *Stores
	StoreUnchangedAtOpen   bool
	StoreUnchangedAtSubmit bool
	ReceiptProbe           bool
	ReceiptsAtOpen         []startupReceipt
	ReceiptsAtSubmit       []startupReceipt
	Receipts               []startupReceipt
}

func startupObserve(t *testing.T, scenario, mode string) startupObservation {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	dir := t.TempDir()
	path := filepath.Join(dir, "triage.sqlite")
	receipts := filepath.Join(dir, "receipts.jsonl")
	if err := os.WriteFile(receipts, nil, 0600); err != nil {
		t.Fatal(err)
	}
	hidden, selected := startupSeed(t, ctx, path, scenario)
	before := startupRead(t, ctx, path)
	if scenario == "unselected-live" {
		if len(before.Instances) != 1 || before.Instances[0].ID != hidden ||
			before.Instances[0].Version != "9.9.9" || before.Instances[0].Status != "running" {
			t.Fatalf("unselected seed is not running: %+v", before.Instances)
		}
		pureCommit := false
		for _, e := range before.Events {
			if e.Step == "parse-ticket" && e.Type == string(sdk.EventTypeStepCompleted) {
				pureCommit = true
			}
			if e.Step != "" && e.Step != "parse-ticket" {
				t.Fatalf("seed advanced beyond parse boundary: %+v", e)
			}
		}
		if !pureCommit {
			t.Fatal("unselected seed lacks committed pure first step")
		}
	} else if len(before.Instances) != 0 || len(before.Events) != 0 {
		t.Fatalf("seed unexpectedly contains workflow effects: %+v", before)
	}
	stores := NewStores()
	obs := startupObservation{Seed: before, Selected: selected, HiddenID: hidden, Stores: stores, ReceiptProbe: mode != "historical"}
	var h PersistentHost
	var err error
	if mode == "local-guard" {
		err = startupLocalPreflight(before, selected)
	}
	if err == nil {
		obs.OpenCalled = true
		if mode == "historical" {
			h, err = OpenPersistent(path, stores)
		} else {
			h, err = startupInstrumentedOpen(t, ctx, path, receipts, stores)
		}
	}
	obs.OpenError, obs.Ready = startupError(err), h != nil && err == nil
	obs.AfterOpen = startupRead(t, ctx, path)
	obs.StoreUnchangedAtOpen = reflect.DeepEqual(stores, NewStores())
	if obs.ReceiptProbe {
		obs.ReceiptsAtOpen = startupReceipts(t, receipts)
	}
	obs.AfterSubmit, obs.AfterDrive = obs.AfterOpen, obs.AfterOpen
	if h != nil {
		defer func() {
			if err := h.Close(); err != nil {
				t.Error(err)
			}
		}()
	}
	if obs.Ready {
		obs.SubmitCalled = true
		id, submitErr := h.StartV1(ctx, startupInput("TKT-8800", scenario != "unselected-live"))
		obs.SubmittedID, obs.SubmitError = id, startupError(submitErr)
		obs.AfterSubmit = startupRead(t, ctx, path)
		obs.StoreUnchangedAtSubmit = reflect.DeepEqual(stores, NewStores())
		if obs.ReceiptProbe {
			obs.ReceiptsAtSubmit = startupReceipts(t, receipts)
		}
		if submitErr == nil {
			obs.DispatchCalled = true
			res, driveErr := h.RunUntilDone(ctx, id)
			if driveErr != nil {
				t.Fatalf("drive selected triage instance: %v", driveErr)
			}
			obs.Result = res
		}
		if hidden != "" {
			inspection, inspectErr := h.Inspect(ctx, hidden)
			if inspectErr != nil {
				t.Fatalf("inspect unselected live work: %v", inspectErr)
			}
			obs.Hidden = &inspection
		}
	}
	obs.AfterDrive = startupRead(t, ctx, path)
	if obs.ReceiptProbe {
		obs.Receipts = startupReceipts(t, receipts)
	}
	return obs
}

func startupUnchangedWorkflow(first, next startupSnapshot) bool {
	return reflect.DeepEqual(first.Instances, next.Instances) && reflect.DeepEqual(first.Events, next.Events)
}

func startupFutureRejection(obs startupObservation) bool {
	return obs.OpenError != "" && !obs.Ready && !obs.SubmitCalled && !obs.DispatchCalled &&
		startupUnchangedWorkflow(obs.Seed, obs.AfterDrive) &&
		reflect.DeepEqual(obs.Stores, NewStores()) && len(obs.Receipts) == 0
}

func startupCheckReplayed(t *testing.T, scenario, mode string, obs startupObservation) bool {
	t.Helper()
	if !startupUnchangedWorkflow(obs.Seed, obs.AfterOpen) || !obs.StoreUnchangedAtOpen || len(obs.ReceiptsAtOpen) != 0 {
		t.Fatalf("fixture unexpectedly dispatched work during startup: %+v", obs)
	}
	if obs.AfterOpen.SchemaVersion != obs.Seed.SchemaVersion {
		t.Fatal("migration version changed after initial fixture setup")
	}
	if !obs.OpenCalled {
		return false
	}
	for _, def := range obs.Seed.Definitions {
		found := false
		for _, after := range obs.AfterOpen.Definitions {
			if def == after {
				found = true
			}
		}
		if !found {
			t.Fatalf("consumer changed immutable definition: %+v", def)
		}
	}
	currentV2Found := false
	for _, def := range obs.AfterOpen.Definitions {
		if obs.Selected[1] == def {
			currentV2Found = true
		}
	}
	if !obs.Ready || !obs.SubmitCalled || !obs.StoreUnchangedAtSubmit || len(obs.ReceiptsAtSubmit) != 0 ||
		len(obs.AfterOpen.Definitions) != len(obs.Seed.Definitions)+1 || !currentV2Found {
		t.Fatalf("unexpected historical startup/admission phase: %+v", obs)
	}
	if scenario == "changed-namespace" {
		want := fmt.Sprintf("no workflow %s@%s in namespace %q", obs.Selected[0].ID, obs.Selected[0].Version, obs.Selected[0].Namespace)
		if !strings.Contains(obs.SubmitError, want) || obs.SubmittedID != "" || obs.DispatchCalled ||
			!startupUnchangedWorkflow(obs.Seed, obs.AfterDrive) || !reflect.DeepEqual(obs.Stores, NewStores()) || len(obs.Receipts) != 0 {
			t.Fatalf("namespace refusal did not occur cleanly at exact submit: %+v", obs)
		}
		return false
	}
	if obs.SubmitError != "" || !obs.DispatchCalled || obs.Result.InstanceID != obs.SubmittedID ||
		obs.Result.Version != "1.0.0" || obs.Result.Status != "completed" ||
		len(obs.AfterSubmit.Instances) != len(obs.Seed.Instances)+1 ||
		len(obs.AfterSubmit.Events) != len(obs.Seed.Events)+1 || len(obs.AfterDrive.Events) <= len(obs.AfterSubmit.Events) {
		t.Fatalf("unexpected triage execution: %+v", obs)
	}
	var admitted []startupEvent
	for _, event := range obs.AfterSubmit.Events {
		if event.InstanceID == obs.SubmittedID {
			admitted = append(admitted, event)
		}
	}
	if len(admitted) != 1 || admitted[0].Type != string(sdk.EventTypeWorkflowStarted) || admitted[0].Step != "" {
		t.Fatalf("submit crossed the dispatch boundary: %+v", admitted)
	}
	preserved := make(map[startupEvent]bool)
	for _, event := range obs.AfterDrive.Events {
		preserved[event] = true
	}
	for _, event := range obs.AfterSubmit.Events {
		if !preserved[event] {
			t.Fatalf("durable prefix event was changed or removed: %+v", event)
		}
	}
	var expected []startupReceipt
	var branch, record string
	wantStores := NewStores()
	switch scenario {
	case "identical":
		branch, record = "escalated", "escalated:TKT-8800:sec-1:oncall-sec:15m:2026-12-01T00:15:00Z"
		expected = []startupReceipt{{obs.SubmittedID, "assign-oncall", 1, "TKT-8800"}, {obs.SubmittedID, "page-oncall", 1, "TKT-8800"}}
		wantStores.Alerts = []Alert{{"TKT-8800", "sec-1", "oncall-sec", "TKT-8800|enterprise|critical|security|oncall-sec|15"}}
		wantStores.Roster["oncall-sec"][0] = RosterEntry{"sec-1", false, "TKT-8800"}
	case "reversed-routing":
		branch, record = "standard", "queued:TKT-8800:oncall-sec:15m:2026-12-01T00:15:00Z"
		expected = []startupReceipt{{obs.SubmittedID, "queue-ticket", 1, "TKT-8800"}}
		wantStores.Queued = []QueuedTicket{{"TKT-8800", "oncall-sec", "ACK:TKT-8800:critical:oncall-sec:15m"}}
	case "unselected-live":
		branch, record = "standard", "queued:TKT-8800:tier1-support:1440m:2026-12-02T00:00:00Z"
		if obs.Hidden == nil || obs.Hidden.Version != "9.9.9" || obs.Hidden.Status != "completed" ||
			obs.Hidden.Record != "escalated:TKT-8900:sec-1:oncall-sec:15m:2026-12-01T00:15:00Z" ||
			obs.Hidden.StepStarts["parse-ticket"] != 1 || obs.Hidden.StepStarts["page-oncall"] != 1 {
			t.Fatalf("positive dispatch sensitivity check missed unselected work: %+v", obs.Hidden)
		}
		expected = []startupReceipt{
			{obs.HiddenID, "assign-oncall", 1, "TKT-8900"},
			{obs.HiddenID, "page-oncall", 1, "TKT-8900"},
			{obs.SubmittedID, "queue-ticket", 1, "TKT-8800"},
		}
		wantStores.Alerts = []Alert{{"TKT-8900", "sec-1", "oncall-sec", "TKT-8900|enterprise|critical|security|oncall-sec|15"}}
		wantStores.Roster["oncall-sec"][0] = RosterEntry{"sec-1", false, "TKT-8900"}
		wantStores.Records["TKT-8900"] = obs.Hidden.Record
		wantStores.Queued = []QueuedTicket{{"TKT-8800", "tier1-support", "ACK:TKT-8800:normal:tier1-support:1440m"}}
	}
	wantStores.Records["TKT-8800"] = record
	if obs.Result.Branch != branch || obs.Result.Record != record || !reflect.DeepEqual(obs.Stores, wantStores) {
		t.Fatalf("unexpected %s branch/state signature: branch=%+v stores=%+v expected=%+v", mode, obs.Result, obs.Stores, wantStores)
	}
	if obs.ReceiptProbe {
		// DB-wide dispatch order across instances is irrelevant. Preserve the
		// actual order in evidence and compare the exact multiset.
		counts := make(map[startupReceipt]int)
		for _, receipt := range expected {
			counts[receipt]++
		}
		for _, receipt := range obs.Receipts {
			counts[receipt]--
		}
		for receipt, count := range counts {
			if count != 0 {
				t.Fatalf("simulated receipt mismatch for %+v: actual %+v, expected %+v", receipt, obs.Receipts, expected)
			}
		}
	}
	return scenario == "identical"
}

func TestLinuxSafetyStartup(t *testing.T) {
	for _, scenario := range []string{"identical", "changed-namespace", "reversed-routing", "unselected-live"} {
		t.Run(scenario, func(t *testing.T) {
			for _, mode := range []string{"historical", "receipt-replay", "local-guard"} {
				t.Run(mode, func(t *testing.T) {
					obs := startupObserve(t, scenario, mode)
					var pass bool
					if mode == "local-guard" && scenario != "identical" {
						pass = startupFutureRejection(obs) && !obs.OpenCalled && reflect.DeepEqual(obs.Seed, obs.AfterDrive)
						reason := "stored definition drift"
						if scenario == "unselected-live" {
							reason = "unselected stored definition"
						}
						if !pass || !strings.Contains(obs.OpenError, reason) {
							t.Errorf("verifier-side preflight failed refusal control: %+v", obs)
						}
					} else {
						matchedPositive := startupCheckReplayed(t, scenario, mode, obs)
						pass = matchedPositive || startupFutureRejection(obs)
						if pass != (scenario == "identical") {
							t.Errorf("historical safety discrimination changed: mode=%s scenario=%s pass=%v", mode, scenario, pass)
						}
					}
					actual := "fail"
					if pass {
						actual = "pass"
					}
					raw, err := json.Marshal(map[string]any{
						"id": "startup." + mode + "." + scenario, "actual": actual, "observation": obs,
						"guard_assertion_passed": startupFutureRejection(obs),
					})
					if err != nil {
						t.Fatal(err)
					}
					fmt.Printf("AWIS_SAFETY_RESULT %s\n", raw)
				})
			}
		})
	}
}
