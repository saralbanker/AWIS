package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/awis/awis/internal/core"
)

// BenchmarkQualificationConcurrentTicks times a fixed burst of callers on one
// engine against the same on-disk fixture used for NFR native dispatch.
func BenchmarkQualificationConcurrentTicks(b *testing.B) {
	const callers, instances = 4, 16
	ctx := context.Background()
	s := nfrOpenStore(b, filepath.Join(b.TempDir(), "concurrent.db"))
	def := nfrNativeDef("qualification.concurrent", "nfr-noop", nil)
	if err := s.RegisterWorkflow(ctx, def); err != nil {
		b.Fatal(err)
	}
	e := nfrNewEngine(s, &stepHandler{id: "nfr-noop", outputs: map[string]any{}})
	for b.Loop() {
		b.StopTimer()
		ids := make([]core.InstanceID, 0, instances)
		for range instances {
			id, err := e.Submit(ctx, def.ID, def.Version, nil)
			if err != nil {
				b.Fatal(err)
			}
			ids = append(ids, id)
		}
		start := make(chan struct{})
		results := make(chan error, callers)
		for range callers {
			go func() {
				<-start
				results <- e.Tick(ctx)
			}()
		}
		b.StartTimer()
		close(start)
		for range callers {
			if err := <-results; err != nil {
				b.Error(err)
			}
		}
		b.StopTimer()
		for _, id := range ids {
			inst, err := s.GetInstance(ctx, id)
			if err != nil || inst.Status != core.InstanceStatusCompleted {
				b.Fatalf("instance %s did not complete: %v (%v)", id, inst, err)
			}
			events, err := s.ReadEvents(ctx, id, 0)
			if err != nil || c4bCount(events, core.EventTypeStepCompleted, nfrDispatchStepID) != 1 {
				b.Fatalf("instance %s did not settle exactly once: %v", id, err)
			}
		}
		b.StartTimer()
	}
	b.ReportMetric(callers, "callers/burst")
	b.ReportMetric(instances, "workflows/burst")
}
