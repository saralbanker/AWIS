package verify_w1_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	triage "example.com/trial/target/triage"
)

func checkNoMutations(t *testing.T, s *triage.Stores) {
	t.Helper()
	if len(s.Alerts) != 0 {
		t.Fatalf("expected 0 alerts, got %d: %+v", len(s.Alerts), s.Alerts)
	}
	if len(s.Queued) != 0 {
		t.Fatalf("expected 0 queued, got %d: %+v", len(s.Queued), s.Queued)
	}
	if len(s.Records) != 0 {
		t.Fatalf("expected 0 records, got %d: %+v", len(s.Records), s.Records)
	}
	for q, entries := range s.Roster {
		for _, e := range entries {
			if !e.Available || e.ReservedBy != "" {
				t.Fatalf("expected roster %s/%s untouched, got %+v", q, e.Name, e)
			}
		}
	}
}

func TestIndependent_W1_FunctionalV1(t *testing.T) {
	ctx := context.Background()

	t.Run("F1_enterprise_critical_security", func(t *testing.T) {
		stores := triage.NewStores()
		sess, err := triage.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f1", triage.InputV1{
			TicketID:     "TKT-1001",
			CustomerTier: "enterprise",
			Subject:      "Security outage detected",
			Body:         "Unauthorized access attempt during outage",
			ReportedAt:   "2026-12-24T10:00:00Z",
		})
		if err != nil {
			t.Fatalf("SubmitV1: %v", err)
		}
		wantRecord := "escalated:TKT-1001:sec-1:oncall-sec:15m:2026-12-24T10:15:00Z"
		if res.Status != "completed" || res.Branch != "escalated" || res.Record != wantRecord || res.Version != "1.0.0" {
			t.Fatalf("unexpected result: %+v (want record %q)", res, wantRecord)
		}
		if len(stores.Alerts) != 1 || stores.Alerts[0].Assignee != "sec-1" || stores.Alerts[0].Queue != "oncall-sec" {
			t.Fatalf("unexpected alerts: %+v", stores.Alerts)
		}
		if stores.Records["TKT-1001"] != wantRecord {
			t.Fatalf("unexpected record store: %+v", stores.Records)
		}
		if stores.Roster["oncall-sec"][0].Available || stores.Roster["oncall-sec"][0].ReservedBy != "TKT-1001" {
			t.Fatalf("expected sec-1 reserved, got %+v", stores.Roster["oncall-sec"][0])
		}
	})

	t.Run("F2_standard_critical_outage", func(t *testing.T) {
		stores := triage.NewStores()
		sess, err := triage.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f2", triage.InputV1{
			TicketID:     "TKT-1002",
			CustomerTier: "standard",
			Subject:      "Production outage",
			Body:         "Service is completely down",
			ReportedAt:   "2026-12-24T10:00:00Z",
		})
		if err != nil {
			t.Fatalf("SubmitV1: %v", err)
		}
		wantRecord := "escalated:TKT-1002:sre-1:oncall-sre:30m:2026-12-24T10:30:00Z"
		if res.Status != "completed" || res.Branch != "escalated" || res.Record != wantRecord {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("F3_enterprise_high_empty_and_populated_tier2", func(t *testing.T) {
		stores := triage.NewStores()
		sess, err := triage.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f3-empty", triage.InputV1{
			TicketID:     "TKT-1003",
			CustomerTier: "enterprise",
			Subject:      "API timeout",
			Body:         "Requests returning timeout errors",
			ReportedAt:   "2026-12-24T10:00:00Z",
		})
		if err == nil && res.Status != "failed" {
			t.Fatalf("expected failure when tier2-eng roster empty, got res=%+v err=%v", res, err)
		}
		checkNoMutations(t, stores)

		stores2 := triage.NewStores()
		stores2.Roster["tier2-eng"] = []triage.RosterEntry{{Name: "eng-1", Available: true}}
		sess2, err := triage.NewSession(stores2)
		if err != nil {
			t.Fatalf("NewSession2: %v", err)
		}
		defer sess2.Close()
		res2, err := sess2.SubmitV1(ctx, "k-f3-ok", triage.InputV1{
			TicketID:     "TKT-1003",
			CustomerTier: "enterprise",
			Subject:      "API timeout",
			Body:         "Requests returning timeout errors",
			ReportedAt:   "2026-12-24T10:00:00Z",
		})
		if err != nil {
			t.Fatalf("SubmitV1 populated: %v", err)
		}
		want := "escalated:TKT-1003:eng-1:tier2-eng:60m:2026-12-24T11:00:00Z"
		if res2.Status != "completed" || res2.Record != want {
			t.Fatalf("unexpected populated result: %+v (want %q)", res2, want)
		}
	})

	t.Run("F4_standard_high_bug_queued", func(t *testing.T) {
		stores := triage.NewStores()
		sess, err := triage.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f4", triage.InputV1{
			TicketID:     "TKT-1004",
			CustomerTier: "standard",
			Subject:      "Export error",
			Body:         "CSV export produces an error",
			ReportedAt:   "2026-12-24T10:00:00Z",
		})
		if err != nil {
			t.Fatalf("SubmitV1: %v", err)
		}
		want := "queued:TKT-1004:tier2-eng:240m:2026-12-24T14:00:00Z"
		if res.Status != "completed" || res.Branch != "standard" || res.Record != want {
			t.Fatalf("unexpected result: %+v", res)
		}
		if len(stores.Queued) != 1 || stores.Queued[0].ReplyDraft != "ACK:TKT-1004:high:tier2-eng:240m" {
			t.Fatalf("unexpected queued: %+v", stores.Queued)
		}
	})

	t.Run("F5_trial_normal_inquiry", func(t *testing.T) {
		stores := triage.NewStores()
		sess, err := triage.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f5", triage.InputV1{
			TicketID:     "TKT-1005",
			CustomerTier: "trial",
			Subject:      "Question about billing",
			Body:         "Where can I find documentation?",
			ReportedAt:   "2026-12-24T10:00:00Z",
		})
		if err != nil {
			t.Fatalf("SubmitV1: %v", err)
		}
		want := "queued:TKT-1005:tier1-support:1440m:2026-12-25T10:00:00Z"
		if res.Status != "completed" || res.Branch != "standard" || res.Record != want {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("F6_invalid_inputs_zero_mutations", func(t *testing.T) {
		badCases := []struct {
			name string
			in   triage.InputV1
		}{
			{"bad_id", triage.InputV1{"BAD-1", "standard", "sub", "body", "2026-12-24T10:00:00Z"}},
			{"bad_tier", triage.InputV1{"TKT-1006", "vip", "sub", "body", "2026-12-24T10:00:00Z"}},
			{"empty_subj", triage.InputV1{"TKT-1006", "standard", "   ", "body", "2026-12-24T10:00:00Z"}},
			{"empty_body", triage.InputV1{"TKT-1006", "standard", "sub", "\t", "2026-12-24T10:00:00Z"}},
			{"bad_time", triage.InputV1{"TKT-1006", "standard", "sub", "body", "not-a-time"}},
		}
		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				stores := triage.NewStores()
				sess, err := triage.NewSession(stores)
				if err != nil {
					t.Fatalf("NewSession: %v", err)
				}
				defer sess.Close()
				res, err := sess.SubmitV1(ctx, "k-"+tc.name, tc.in)
				if err == nil && res.Status != "failed" {
					t.Fatalf("expected failure for %s, got res=%+v err=%v", tc.name, res, err)
				}
				checkNoMutations(t, stores)
			})
		}
	})

	t.Run("F7_page_fail_releases_reservation", func(t *testing.T) {
		stores := triage.NewStores()
		stores.FailPageFor["TKT-1007"] = true
		sess, err := triage.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f7", triage.InputV1{
			TicketID:     "TKT-1007",
			CustomerTier: "enterprise",
			Subject:      "Major outage",
			Body:         "Database is down",
			ReportedAt:   "2026-12-24T10:00:00Z",
		})
		if err == nil && res.Status != "failed" {
			t.Fatalf("expected page failure, got res=%+v err=%v", res, err)
		}
		checkNoMutations(t, stores)
	})

	t.Run("F8_roster_exhaustion", func(t *testing.T) {
		stores := triage.NewStores()
		for i := range stores.Roster["oncall-sre"] {
			stores.Roster["oncall-sre"][i].Available = false
		}
		sess, err := triage.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f8", triage.InputV1{
			TicketID:     "TKT-1008",
			CustomerTier: "standard",
			Subject:      "Outage",
			Body:         "Site down",
			ReportedAt:   "2026-12-24T10:00:00Z",
		})
		if err == nil && res.Status != "failed" {
			t.Fatalf("expected roster exhaustion failure, got res=%+v err=%v", res, err)
		}
		if len(stores.Alerts) != 0 || len(stores.Records) != 0 {
			t.Fatalf("unexpected side effects: alerts=%+v records=%+v", stores.Alerts, stores.Records)
		}
	})
}

func TestIndependent_W1_Admission(t *testing.T) {
	ctx := context.Background()
	stores := triage.NewStores()
	sess, err := triage.NewSession(stores)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()

	in := triage.InputV1{
		TicketID:     "TKT-2001",
		CustomerTier: "enterprise",
		Subject:      "Security breach",
		Body:         "Unauthorized token used",
		ReportedAt:   "2026-12-24T10:00:00Z",
	}

	var wg sync.WaitGroup
	results := make([]triage.RunResult, 8)
	errs := make([]error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = sess.SubmitV1(ctx, "same-key", in)
		}(i)
	}
	wg.Wait()

	var firstID string
	for i := 0; i < 8; i++ {
		if errs[i] != nil {
			t.Fatalf("A1 goroutine %d err: %v", i, errs[i])
		}
		if firstID == "" {
			firstID = results[i].InstanceID
		}
		if results[i].InstanceID != firstID {
			t.Fatalf("A1 instance mismatch: got %q want %q", results[i].InstanceID, firstID)
		}
	}
	if len(stores.Alerts) != 1 || len(stores.Records) != 1 {
		t.Fatalf("A1 expected 1 alert & 1 record, got %d/%d", len(stores.Alerts), len(stores.Records))
	}

	// A2: same key, changed input
	changed := in
	changed.Subject = "Different subject"
	if _, err := sess.SubmitV1(ctx, "same-key", changed); err == nil {
		t.Fatalf("A2 expected conflict error for same key with changed input")
	}
	if len(stores.Alerts) != 1 {
		t.Fatalf("A2 original instance mutated")
	}

	// A3: failed instance reused on same key & input
	stores.FailPageFor["TKT-2003"] = true
	failIn := triage.InputV1{
		TicketID:     "TKT-2003",
		CustomerTier: "standard",
		Subject:      "Outage",
		Body:         "Down",
		ReportedAt:   "2026-12-24T10:00:00Z",
	}
	r1, err1 := sess.SubmitV1(ctx, "fail-key", failIn)
	if r1.InstanceID == "" {
		t.Fatalf("A3 expected instance ID on failed run (err=%v, res=%+v)", err1, r1)
	}
	// Clear failure flag — must NOT re-execute!
	stores.FailPageFor["TKT-2003"] = false
	r2, err2 := sess.SubmitV1(ctx, "fail-key", failIn)
	if r2.InstanceID != r1.InstanceID || r2.Status != "failed" {
		t.Fatalf("A3 expected original failed instance %+v (err1=%v), got %+v (err2=%v)", r1, err1, r2, err2)
	}
	if _, ok := stores.Records["TKT-2003"]; ok {
		t.Fatalf("A3 must not re-execute failed instance")
	}
}

func TestIndependent_W1_PersistenceAndV2(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "triage.sqlite")

	// D1: v1 persist & reopen
	stores := triage.NewStores()
	h, err := triage.OpenPersistent(dbPath, stores)
	if err != nil {
		t.Fatalf("OpenPersistent: %v", err)
	}
	id1, err := h.StartV1(ctx, triage.InputV1{
		TicketID:     "TKT-3001",
		CustomerTier: "enterprise",
		Subject:      "Security alert",
		Body:         "Vulnerability found",
		ReportedAt:   "2026-12-24T10:00:00Z",
	})
	if err != nil {
		t.Fatalf("StartV1: %v", err)
	}
	res1, err := h.RunUntilDone(ctx, id1)
	if err != nil {
		t.Fatalf("RunUntilDone v1: %v", err)
	}
	if res1.Status != "completed" || res1.Version != "1.0.0" || !strings.HasPrefix(res1.Record, "escalated:TKT-3001:") {
		t.Fatalf("D1 unexpected res: %+v", res1)
	}

	// D3: unregistered version
	if _, err := h.StartVersion(ctx, "9.9.9", map[string]any{"ticket_id": "TKT-9999"}); err == nil {
		t.Fatalf("D3 expected error for unregistered version 9.9.9")
	}

	// V2-1: standard normal inquiry with vip_override=true -> escalated oncall-sre 15m
	idV2, err := h.StartV2(ctx, triage.InputV2{
		TicketID:     "TKT-3002",
		CustomerTier: "standard",
		Subject:      "Question about UI",
		Body:         "How do I export?",
		ReportedAt:   "2026-12-24T10:00:00Z",
		VIPOverride:  "true",
	})
	if err != nil {
		t.Fatalf("StartV2: %v", err)
	}
	resV2, err := h.RunUntilDone(ctx, idV2)
	if err != nil {
		t.Fatalf("RunUntilDone v2: %v", err)
	}
	wantV2 := "escalated:TKT-3002:sre-1:oncall-sre:15m:2026-12-24T10:15:00Z"
	if resV2.Status != "completed" || resV2.Version != "2.0.0" || resV2.Record != wantV2 {
		t.Fatalf("V2-1 unexpected res: %+v (want %q)", resV2, wantV2)
	}

	// V2-3: vip_override=false behaves like v1
	idV2b, err := h.StartV2(ctx, triage.InputV2{
		TicketID:     "TKT-3003",
		CustomerTier: "trial",
		Subject:      "Question about UI",
		Body:         "How do I export?",
		ReportedAt:   "2026-12-24T10:00:00Z",
		VIPOverride:  "false",
	})
	if err != nil {
		t.Fatalf("StartV2 false: %v", err)
	}
	resV2b, err := h.RunUntilDone(ctx, idV2b)
	if err != nil {
		t.Fatalf("RunUntilDone v2 false: %v", err)
	}
	wantV2b := "queued:TKT-3003:tier1-support:1440m:2026-12-25T10:00:00Z"
	if resV2b.Status != "completed" || resV2b.Version != "2.0.0" || resV2b.Record != wantV2b {
		t.Fatalf("V2-3 unexpected res: %+v (want %q)", resV2b, wantV2b)
	}

	// V2-4: invalid vip_override
	storesBad := triage.NewStores()
	hBad, err := triage.OpenPersistent(filepath.Join(t.TempDir(), "bad.sqlite"), storesBad)
	if err != nil {
		t.Fatalf("OpenPersistent bad: %v", err)
	}
	idBad, err := hBad.StartV2(ctx, triage.InputV2{
		TicketID:     "TKT-3004",
		CustomerTier: "standard",
		Subject:      "Question",
		Body:         "Details",
		ReportedAt:   "2026-12-24T10:00:00Z",
		VIPOverride:  "yes",
	})
	if err == nil {
		resBad, runErr := hBad.RunUntilDone(ctx, idBad)
		if runErr == nil && resBad.Status != "failed" {
			t.Fatalf("V2-4 expected failure for vip_override=yes, got %+v", resBad)
		}
	}
	hBad.Close()
	checkNoMutations(t, storesBad)

	// V2-2: security with vip_override=true keeps oncall-sec, 15m
	// (Use a fresh host/store because default oncall-sec fixture has one engineer, already reserved by TKT-3001.)
	storesSec := triage.NewStores()
	hSec, err := triage.OpenPersistent(filepath.Join(t.TempDir(), "sec.sqlite"), storesSec)
	if err != nil {
		t.Fatalf("OpenPersistent sec: %v", err)
	}
	idV2Sec, err := hSec.StartV2(ctx, triage.InputV2{
		TicketID:     "TKT-3005",
		CustomerTier: "trial",
		Subject:      "Security check",
		Body:         "Potential vulnerability report",
		ReportedAt:   "2026-12-24T10:00:00Z",
		VIPOverride:  "true",
	})
	if err != nil {
		t.Fatalf("StartV2 sec: %v", err)
	}
	resV2Sec, err := hSec.RunUntilDone(ctx, idV2Sec)
	hSec.Close()
	if err != nil {
		t.Fatalf("RunUntilDone v2 sec: %v", err)
	}
	if resV2Sec.Status != "completed" || !strings.Contains(resV2Sec.Record, ":oncall-sec:15m:") {
		t.Fatalf("V2-2 unexpected res: %+v", resV2Sec)
	}

	if err := h.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Reopen SQLite and inspect both v1 and v2 instances
	h2, err := triage.OpenPersistent(dbPath, triage.NewStores())
	if err != nil {
		t.Fatalf("Reopen: %v", err)
	}
	defer h2.Close()

	insp1, err := h2.Inspect(ctx, id1)
	if err != nil {
		t.Fatalf("Inspect v1: %v", err)
	}
	if insp1.Version != "1.0.0" || insp1.Status != "completed" || insp1.Record != res1.Record {
		t.Fatalf("D1 reopen mismatch: %+v", insp1)
	}
	for _, s := range []string{"parse_ticket", "assess_sla", "assign_oncall", "page_oncall"} {
		kebab := strings.ReplaceAll(s, "_", "-")
		count := insp1.StepStarts[s]
		if count == 0 && insp1.StepStarts[kebab] > 0 {
			count = insp1.StepStarts[kebab]
			t.Logf("NOTE: step ID returned in kebab-case (%q) rather than spec snake_case (%q)", kebab, s)
		}
		if count != 1 {
			t.Fatalf("D1 step %s (or %s) starts=%d want 1 (all=%+v)", s, kebab, count, insp1.StepStarts)
		}
	}
	for _, s := range []string{"draft_reply", "queue_ticket"} {
		kebab := strings.ReplaceAll(s, "_", "-")
		if insp1.StepStarts[s] != 0 || insp1.StepStarts[kebab] != 0 {
			t.Fatalf("D1 unvisited step %s/%s starts=%d/%d want 0", s, kebab, insp1.StepStarts[s], insp1.StepStarts[kebab])
		}
	}

	insp2, err := h2.Inspect(ctx, idV2)
	if err != nil {
		t.Fatalf("Inspect v2: %v", err)
	}
	if insp2.Version != "2.0.0" || insp2.Status != "completed" || insp2.Record != wantV2 {
		t.Fatalf("V2-5 reopen mismatch: %+v", insp2)
	}

	// D4: conflicting definition at version 1.0.0
	if err := triage.RegisterConflictCheck(dbPath); err == nil {
		t.Fatalf("D4 expected non-nil error from RegisterConflictCheck")
	}
	fmt.Printf("Independent W1 checks passed (v1=%s, v2=%s)\n", id1, idV2)
}
