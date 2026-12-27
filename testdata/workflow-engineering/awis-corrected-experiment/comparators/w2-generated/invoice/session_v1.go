package invoice

import (
	"context"
	"fmt"
	"sync"

	wfv1 "github.com/awis/awis/fixtures/w2-generated/invoice/generated_v1"
)

type generatedSession struct {
	inner *wfv1.Session
	mu    sync.Mutex // serializes Tick driving so concurrent SubmitV1 calls remain safe
}

func NewSession(stores *Stores) (Session, error) {
	if stores == nil {
		return nil, fmt.Errorf("stores is nil")
	}
	s, err := wfv1.Open(context.Background(), &adapterV1{stores: stores})
	if err != nil {
		return nil, err
	}
	return &generatedSession{inner: s}, nil
}

func (s *generatedSession) SubmitV1(ctx context.Context, key string, in InputV1) (RunResult, error) {
	genIn := wfv1.Inputs{
		InvoiceId:     in.InvoiceID,
		VendorId:      in.VendorID,
		Currency:      in.Currency,
		LineItemsJson: in.LineItemsJSON,
		CostCenter:    in.CostCenter,
		Scenario:      in.Scenario,
	}
	id, err := s.inner.Submit(ctx, key, genIn)
	if err != nil {
		return RunResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return driveUntilDone(ctx, id, s.inner.Tick, s.inner.Instance, s.inner.Events)
}

func (s *generatedSession) Close() error {
	return s.inner.Close()
}
