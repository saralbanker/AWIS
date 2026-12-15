package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/runner/native"
	"github.com/awis/awis/internal/storage"
)

// Interpose only on the worker side. os.Exit skips all engine and DB cleanup,
// including compensating writes that would run if a method returned an error.
const cutExit = 73

type cutStore struct {
	*storage.SQLiteStorage
	cut  executionCut
	last core.EventType // single-step serial emitter
}

func (s *cutStore) reached(point executionCut) {
	if s.cut == point {
		os.Exit(cutExit)
	}
}

func (s *cutStore) ClaimStep(ctx context.Context, iid core.InstanceID, step, worker string) (bool, error) {
	won, err := s.SQLiteStorage.ClaimStep(ctx, iid, step, worker)
	if err == nil && won {
		s.reached(afterClaim)
	}
	return won, err
}

func (s *cutStore) AppendEvent(ctx context.Context, ev core.ExecutionEvent) error {
	if err := s.SQLiteStorage.AppendEvent(ctx, ev); err != nil {
		return err
	}
	s.last = ev.EventType
	switch ev.EventType {
	case core.EventTypeStepStarted:
		s.reached(afterStartEvent)
	case core.EventTypeStepCompleted:
		s.reached(afterResultEvent)
	case core.EventTypeWorkflowCompleted:
		s.reached(afterTerminalEvent)
	}
	return nil
}

func (s *cutStore) UpsertInstance(ctx context.Context, inst core.WorkflowInstance, version int) error {
	if err := s.SQLiteStorage.UpsertInstance(ctx, inst, version); err != nil {
		return err
	}
	switch s.last {
	case core.EventTypeStepStarted:
		s.reached(afterStartProjection)
	case core.EventTypeStepCompleted:
		s.reached(afterResultProjection)
	case core.EventTypeWorkflowCompleted:
		s.reached(afterTerminalProjection)
	}
	return nil
}

func (s *cutStore) CacheResult(ctx context.Context, key core.IdempotencyKey, r core.StepResult, ttl time.Duration) error {
	if err := s.SQLiteStorage.CacheResult(ctx, key, r, ttl); err != nil {
		return err
	}
	s.reached(afterCache)
	return nil
}

type receiptHandler struct {
	dir        string
	afterWrite func()
}

func (h receiptHandler) ID() string { return "record" }

func (h receiptHandler) Execute(sc core.StepContext) (core.StepResult, error) {
	// Each invocation appends its own byte. Re-execution is observable even
	// if the workflow status and the returned output look correct.
	f, err := os.OpenFile(filepath.Join(h.dir, "effects"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return core.StepResult{}, err
	}
	_, err = f.Write([]byte{1})
	if err := errors.Join(err, f.Close()); err != nil {
		return core.StepResult{}, err
	}
	if h.afterWrite != nil {
		h.afterWrite()
	}
	return core.StepResult{Outputs: map[string]any{"receipt": sc.InstanceID}}, nil
}

func crashEngine(s core.StoragePort, clock func() time.Time, h receiptHandler) *Engine {
	nr := native.New()
	nr.Register(h)
	return New(s, map[core.StepType]Runner{core.StepTypeNative: nr},
		Config{MaxParallelSteps: 1, Clock: clock}, discardLogger())
}

func openCrashDB(t *testing.T, dir string, clock func() time.Time) (*storage.DB, *storage.SQLiteStorage) {
	t.Helper()
	db, err := storage.Open(filepath.Join(dir, "awis.db"), clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, storage.NewSQLiteStorage(db, clock)
}

// Invoked by TestExecutionCrashCuts with a private temporary directory.
func TestExecutionCutWorker(t *testing.T) {
	dir := os.Getenv("AWIS_TEST_CUT_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	n, err := strconv.Atoi(os.Getenv("AWIS_TEST_CUT_INDEX"))
	if err != nil || n < 0 || n >= len(cutNames) {
		t.Fatal("invalid cut index")
	}
	clock := newManualClock(engineStart)
	_, db := openCrashDB(t, dir, clock.now)
	s := &cutStore{SQLiteStorage: db, cut: executionCut(n)}
	e := crashEngine(s, clock.now, receiptHandler{dir: dir, afterWrite: func() { s.reached(afterEffect) }})
	def := core.WorkflowDefinition{
		SchemaVersion: 1, ID: "t.cut", Version: "1.0.0", Namespace: "t", Name: "cut",
		Triggers: []core.Trigger{{Type: core.TriggerTypeManual, Config: map[string]any{}}},
		Steps:    []core.Step{nativeStep("a", "record")}, InitialStep: "a", FinalSteps: []string{"a"},
		Metadata: map[string]any{},
	}
	if os.Getenv("AWIS_TEST_CUT_RETRY") == "1" {
		def.Steps[0].Retry = &core.RetryPolicy{Attempts: 2, Backoff: "immediate"}
	}
	if err := s.RegisterWorkflow(t.Context(), def); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Submit(t.Context(), def.ID, def.Version, nil); err != nil {
		t.Fatal(err)
	}
	s.reached(afterSubmit)
	if err := e.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Fatalf("cut %s was never reached", cutNames[n])
}

// Exercise recovery of the missing start projection with results that may have
// been written independently of the projection, and with a retry or cancellation.
func TestExecutionStrandedStartRecovery(t *testing.T) {
	for _, mode := range []string{"cache", "wrong-attempt", "retry", "cancel", "cancel-cache"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestExecutionCutWorker$")
			child.Env = append(os.Environ(), "AWIS_TEST_CUT_DIR="+dir, fmt.Sprintf("AWIS_TEST_CUT_INDEX=%d", afterStartEvent))
			if mode == "retry" {
				child.Env = append(child.Env, "AWIS_TEST_CUT_RETRY=1")
			}
			output, err := child.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != cutExit {
				t.Fatalf("cut was not observed: %v\n%s", err, output)
			}
			clock := newManualClock(engineStart)
			db, store := openCrashDB(t, dir, clock.now)
			rows, err := store.ListInstances(ctx, core.InstanceFilter{})
			if err != nil || len(rows) != 1 {
				t.Fatalf("instances=%v err=%v", rows, err)
			}
			id := rows[0].InstanceID
			if len(rows[0].CurrentSteps) != 0 || crashClaimCount(t, ctx, db, id) != 1 {
				t.Fatalf("expected missing projection and live claim: %+v", rows[0])
			}
			if mode == "cache" || mode == "cancel-cache" || mode == "wrong-attempt" {
				attempt := 1
				if mode == "wrong-attempt" {
					attempt = 2
				}
				if err := store.CacheResult(ctx, resultCacheKey(id, "a", attempt), core.StepResult{Outputs: map[string]any{"receipt": string(id)}}, time.Hour); err != nil {
					t.Fatal(err)
				}
			}
			clock.advance(6 * time.Minute)
			e := crashEngine(store, clock.now, receiptHandler{dir: dir})
			if mode == "cancel" || mode == "cancel-cache" {
				if err := e.Cancel(ctx, id, "stop", false); err != nil {
					t.Fatal(err)
				}
			}
			for range 8 {
				if err := e.Tick(ctx); err != nil {
					t.Fatal(err)
				}
			}
			inst, err := store.GetInstance(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			pairs, events := eventPairs(t, store, id)
			want := core.InstanceStatusFailed
			if mode == "cache" || mode == "retry" {
				want = core.InstanceStatusCompleted
			}
			if mode == "cancel" || mode == "cancel-cache" {
				want = core.InstanceStatusCancelled
			}
			if inst.Status != want || len(inst.CurrentSteps) != 0 || crashClaimCount(t, ctx, db, id) != 0 {
				t.Fatalf("status=%s current=%v claims=%d events=%v", inst.Status, inst.CurrentSteps, crashClaimCount(t, ctx, db, id), pairs)
			}
			wantEffects := 0
			if mode == "retry" {
				wantEffects = 1
			}
			if got := countEffects(t, dir); got != wantEffects {
				t.Fatalf("effects=%d want=%d events=%v", got, wantEffects, pairs)
			}
			wantStarts, wantFailures, wantCompletions := 1, 1, 0
			switch mode {
			case "cache", "cancel-cache":
				wantFailures, wantCompletions = 0, 1
			case "retry":
				wantStarts, wantCompletions = 2, 1
			}
			if laCount(events, core.EventTypeStepStarted) != wantStarts || laCount(events, core.EventTypeStepFailed) != wantFailures || laCount(events, core.EventTypeStepCompleted) != wantCompletions {
				t.Fatalf("unexpected recovery history: %v", pairs)
			}
			for _, ev := range events {
				if ev.EventType == core.EventTypeStepFailed {
					var p stepFailedPayload
					decodePayload(t, ev, &p)
					if p.Attempt != 1 || p.Error.Code != "worker_crash" || p.Retrying != (mode == "retry") {
						t.Fatalf("failure=%+v", p)
					}
				}
				if ev.EventType == core.EventTypeStepCompleted {
					var p stepCompletedPayload
					decodePayload(t, ev, &p)
					attempt := 1
					if mode == "retry" {
						attempt = 2
					}
					if p.Attempt != attempt || p.Outputs["receipt"] != string(id) {
						t.Fatalf("completion=%+v", p)
					}
				}
			}
			assertProjectionEquivalence(t, store, id)
		})
	}
}

func countEffects(t *testing.T, dir string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "effects"))
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(b)
}

func crashClaimCount(t *testing.T, ctx context.Context, db *storage.DB, id core.InstanceID) int {
	t.Helper()
	var count int
	if err := db.ExposedDB().QueryRowContext(ctx, "SELECT COUNT(*) FROM step_claims WHERE instance_id=?", string(id)).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestExecutionCrashCuts(t *testing.T) {
	for i, name := range cutNames {
		t.Run(name, func(t *testing.T) {
			checkExecutionCut(t, executionCut(i), 6*time.Minute)
		})
	}
	t.Run("cache-expired", func(t *testing.T) { checkExecutionCut(t, afterCache, 25*time.Hour) })
}

func checkExecutionCut(t *testing.T, cut executionCut, age time.Duration) {
	t.Helper()
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestExecutionCutWorker$")
	child.Env = append(os.Environ(), "AWIS_TEST_CUT_DIR="+dir, fmt.Sprintf("AWIS_TEST_CUT_INDEX=%d", cut))
	output, err := child.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != cutExit {
		t.Fatalf("cut was not observed: %v\n%s", err, output)
	}

	clock := newManualClock(engineStart)
	db, s := openCrashDB(t, dir, clock.now)
	rows, err := s.ListInstances(ctx, core.InstanceFilter{})
	if err != nil || len(rows) != 1 {
		t.Fatalf("reopen: instances=%v err=%v", rows, err)
	}
	inst := rows[0]
	id := inst.InstanceID
	key := core.IdempotencyKey(string(id) + "/a/1")
	model := prefixAt(cut)
	pairs, prefix := eventPairs(t, s, id)
	assertPairs(t, pairs, model.events)
	claims := crashClaimCount(t, ctx, db, id)
	wantClaims := 0
	if model.claim {
		wantClaims = 1
	}
	cached, hit, err := s.GetCachedResult(ctx, key)
	if err != nil || hit != model.cache || (hit && cached.Outputs["receipt"] != string(id)) {
		t.Fatalf("prefix cache=%v hit=%t err=%v want hit=%t", cached, hit, err, model.cache)
	}
	_, projected := inst.Variables["a"]
	wantEffectsAtCut := 0
	if model.receipt {
		wantEffectsAtCut = 1
	}
	if inst.Status != model.status || slices.Contains(inst.CurrentSteps, "a") != model.active ||
		projected != model.projectedResult || claims != wantClaims || countEffects(t, dir) != wantEffectsAtCut {
		t.Fatalf("prefix mismatch: instance=%+v claims=%d effects=%d model=%+v", inst, claims, countEffects(t, dir), model)
	}
	clock.advance(age)
	cacheFresh := age <= 24*time.Hour
	_, hit, err = s.GetCachedResult(ctx, key)
	if err != nil || hit != (model.cache && cacheFresh) {
		t.Fatalf("cache after %s: hit=%t err=%v", age, hit, err)
	}
	e := crashEngine(s, clock.now, receiptHandler{dir: dir})
	// Includes extra ticks after the expected terminal state to expose duplicates.
	for range 8 {
		if err := e.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	inst, err = s.GetInstance(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	pairs, events := eventPairs(t, s, id)
	if len(events) < len(prefix) || !reflect.DeepEqual(events[:len(prefix)], prefix) {
		t.Fatalf("EC-01: committed prefix changed across recovery: before=%v after=%v", model.events, pairs)
	}
	wantStatus, wantEvents, wantEffects := model.outcome(cacheFresh)
	if inst.DefinitionID != "t.cut" || inst.DefinitionVersion != "1.0.0" || inst.Namespace != "t" {
		t.Fatalf("EC-13: instance lost identity: %+v", inst)
	}
	if effects := countEffects(t, dir); effects != wantEffects {
		t.Fatalf("EC-12: effects=%d want=%d events=%v", effects, wantEffects, pairs)
	}
	for i, ev := range events {
		if i > 0 && ev.SequenceNum <= events[i-1].SequenceNum {
			t.Fatalf("EC-01: sequence[%d]=%d", i, ev.SequenceNum)
		}
	}
	for _, ev := range events {
		switch ev.EventType {
		case core.EventTypeWorkflowFailed:
			var p workflowFailedPayload
			decodePayload(t, ev, &p)
			if p.StepID != "a" || p.Error.Code != "worker_crash" {
				t.Fatalf("EC-03: failure attributed to wrong cause: %+v", p)
			}
		case core.EventTypeStepFailed:
			var p stepFailedPayload
			decodePayload(t, ev, &p)
			if p.Error.Code != "worker_crash" || p.Retrying || p.Attempt != 1 {
				t.Fatalf("EC-03: unexpected settlement %+v", p)
			}
		case core.EventTypeStepCompleted:
			var p stepCompletedPayload
			decodePayload(t, ev, &p)
			if p.Attempt != 1 || p.StepID != "a" || p.Outputs["receipt"] != string(id) {
				t.Fatalf("EC-09: lost output: %+v", p)
			}
		}
	}
	if inst.Status != wantStatus || !slices.Equal(pairs, wantEvents) {
		t.Fatalf("EC-03/EC-09: after 8 ticks status=%s current=%v history=%v; want %s %v", inst.Status, inst.CurrentSteps, pairs, wantStatus, wantEvents)
	}
	if claims := crashClaimCount(t, ctx, db, id); claims != 0 || len(inst.CurrentSteps) != 0 {
		t.Fatalf("EC-02/03: terminal workflow has %d claims and current steps %v", claims, inst.CurrentSteps)
	}
	if wantStatus == core.InstanceStatusCompleted {
		assertJSONEqual(t, inst.Variables["a"], map[string]any{"receipt": string(id)})
	}
	assertProjectionEquivalence(t, s, id)
}
