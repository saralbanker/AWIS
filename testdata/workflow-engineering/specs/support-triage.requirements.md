# Workflow 1 (Frozen Specification): Support Ticket Triage & Escalation

Status: **FROZEN before implementation** (v1.0.0 and v2.0.0 requirements change).
Workflow identity: `support-triage`, namespace: `support-ops`.
Package path: `example.com/trial/<workspace>/triage`.
Go version: `go 1.26` (`GOWORK=off`, `GOPROXY=off`).

## 1. Domain Behavior (v1.0.0)

Inputs (all strings):
- `ticket_id`: required, must match `^TKT-[0-9]{4,}$`.
- `customer_tier`: required, exact `"enterprise"`, `"standard"`, or `"trial"`.
- `subject`: required, non-empty after `strings.TrimSpace`.
- `body`: required, non-empty after `strings.TrimSpace`.
- `reported_at`: required, valid `time.RFC3339` timestamp (normalized to UTC `time.RFC3339`).

Logical steps (6 steps, conditional boolean routing, 1 attempt per step):
1. `parse_ticket` (`pure`):
   - Validates all inputs above. Rejects invalid inputs with a non-nil error before any simulated effect.
   - Computes `category` from lowercase `subject + " " + body` (first match wins):
     1. contains `security`, `breach`, `unauthorized`, or `vulnerability` -> `"security"`
     2. contains `outage`, `down`, `unavailable`, or `data loss` -> `"availability"`
     3. contains `error`, `broken`, `timeout`, `degraded`, or `crash` -> `"bug"`
     4. otherwise -> `"inquiry"`
   - Computes `severity` from lowercase `subject + " " + body` (first match wins):
     1. contains `outage`, `data loss`, `security`, `breach`, or `down` -> `"critical"`
     2. contains `error`, `broken`, `timeout`, `degraded`, or `crash` -> `"high"`
     3. otherwise -> `"normal"`
   - Outputs: `ticket_id`, `tier`, `severity`, `category`, `reported_at`.
2. `assess_sla` (`pure`):
   - Computes `target_minutes` (integer formatted as decimal string):
     - `critical` + `enterprise` -> `15`
     - `critical` + (`standard` or `trial`) -> `30`
     - `high` + `enterprise` -> `60`
     - `high` + `standard` -> `240`
     - `high` + `trial` -> `480`
     - `normal` + any -> `1440`
   - Computes `sla_due_at`: `reported_at` (UTC) + `target_minutes` minutes, formatted `time.RFC3339`.
   - Computes `queue`:
     - `category == "security"` -> `"oncall-sec"`
     - else `severity == "critical"` -> `"oncall-sre"`
     - else `severity == "high"` -> `"tier2-eng"`
     - else -> `"tier1-support"`
   - Computes `escalate` (boolean): `severity == "critical" || (tier == "enterprise" && severity == "high")`.
   - Outputs: `sla_due_at`, `target_minutes`, `queue`, `escalate` (bool).
3. Route on `assess_sla.outputs.escalate`:
   - `true` -> `assign_oncall` -> `page_oncall`
   - `false` -> `draft_reply` -> `queue_ticket`
4. `assign_oncall` (`simulated`, escalated branch):
   - Looks up first available engineer in `Stores.Roster[queue]` (in slice order).
   - If no engineer is available for `queue`, mutates nothing and returns an error.
   - Marks engineer reserved (`Available = false`, `ReservedBy = ticket_id`).
   - Outputs: `assignment_id` (`"ASN-" + ticket_id`), `assignee`, `escalation_summary` (`ticket_id|tier|severity|category|queue|target_minutes`).
5. `page_oncall` (`simulated`, escalated branch):
   - If `Stores.FailPageFor[ticket_id]` is true:
     - **Releases** the reserved engineer slot (`Available = true`, `ReservedBy = ""`).
     - Writes NO alert and NO terminal record.
     - Returns a non-nil error.
   - Otherwise:
     - Appends alert `Alert{TicketID, Assignee, Queue, Summary}` to `Stores.Alerts`.
     - Computes `record = "escalated:" + ticket_id + ":" + assignee + ":" + queue + ":" + target_minutes + "m:" + sla_due_at`.
     - Stores `Stores.Records[ticket_id] = record`.
     - Outputs: `record`.
6. `draft_reply` (`pure`, standard branch):
   - Outputs: `reply_draft = "ACK:" + ticket_id + ":" + severity + ":" + queue + ":" + target_minutes + "m"`.
7. `queue_ticket` (`simulated`, standard branch):
   - Appends `QueuedTicket{TicketID, Queue, ReplyDraft}` to `Stores.Queued`.
   - Computes `record = "queued:" + ticket_id + ":" + queue + ":" + target_minutes + "m:" + sla_due_at`.
   - Stores `Stores.Records[ticket_id] = record`.
   - Outputs: `record`.

Note: That is 6 logical steps total (`parse_ticket`, `assess_sla`, `assign_oncall`, `page_oncall`, `draft_reply`, `queue_ticket`).

## 2. Requirements Change (v2.0.0)

Implement AFTER v1.0.0 is complete and verified.
- Add required workflow input `vip_override`: exact string `"true"` or `"false"`. Reject any other value before any simulated effect.
- Pass `vip_override` to `assess_sla` (or validate in `parse_ticket` and pass through; validation MUST fail before any simulated effect).
- When `vip_override == "true"`:
  - `escalate` MUST be `true` regardless of tier/severity.
  - `target_minutes` is capped at `15` (if `> 15`, set to `15`).
  - `sla_due_at` is recomputed using the capped `target_minutes`.
  - If `queue` was `"tier1-support"` or `"tier2-eng"`, upgrade to `"oncall-sre"`. Keep `"oncall-sec"` when `category == "security"`.
- When `vip_override == "false"`: behavior matches v1.0.0 identically.
- Version is `"2.0.0"`.
- **Backward compatibility requirement**: v1.0.0 MUST remain registered and recoverable inside `PersistentHost` alongside v2.0.0 in the same SQLite database. Untouched v1 application files must be preserved byte-for-byte across regeneration (for generated path, generate v2 into a fresh directory and do not overwrite v1's application-owned files).

## 3. Required Exported Go API (for independent acceptance tests)

Expose these types and functions in package `triage` (module `example.com/trial/<workspace>`):

```go
package triage

import "context"

type RosterEntry struct {
    Name       string
    Available  bool
    ReservedBy string
}

type Alert struct {
    TicketID string
    Assignee string
    Queue    string
    Summary  string
}

type QueuedTicket struct {
    TicketID   string
    Queue      string
    ReplyDraft string
}

type Stores struct {
    // Roster maps queue name -> ordered slice of engineers.
    Roster      map[string][]RosterEntry
    FailPageFor map[string]bool
    Alerts      []Alert
    Queued      []QueuedTicket
    Records     map[string]string
}

// NewStores creates default fixtures:
//   "oncall-sec":    [{Name: "sec-1", Available: true}]
//   "oncall-sre":    [{Name: "sre-1", Available: true}, {Name: "sre-2", Available: true}]
//   "tier2-eng":     []
//   "tier1-support": []
func NewStores() *Stores

type InputV1 struct {
    TicketID     string
    CustomerTier string
    Subject      string
    Body         string
    ReportedAt   string
}

type InputV2 struct {
    TicketID     string
    CustomerTier string
    Subject      string
    Body         string
    ReportedAt   string
    VIPOverride  string
}

type RunResult struct {
    InstanceID string
    Version    string
    Status     string // AWIS terminal status (e.g., "completed", "failed")
    Record     string // terminal record when completed
    Branch     string // "escalated" or "standard" when completed
    Error      string // non-empty when failed
}

// Session: ephemeral in-memory AWIS host + session-scoped duplicate admission.
type Session interface {
    SubmitV1(ctx context.Context, key string, in InputV1) (RunResult, error)
    Close() error
}

func NewSession(stores *Stores) (Session, error)

// PersistentHost: direct AWIS Go host backed by SQLite at dbPath with 1 worker.
// Supports both v1.0.0 and v2.0.0 registered on the same database.
type PersistentHost interface {
    StartV1(ctx context.Context, in InputV1) (string, error)
    StartV2(ctx context.Context, in InputV2) (string, error)
    StartVersion(ctx context.Context, version string, inputs map[string]any) (string, error)
    RunUntilDone(ctx context.Context, instanceID string) (RunResult, error)
    Inspect(ctx context.Context, instanceID string) (InstanceInspection, error)
    Close() error
}

type InstanceInspection struct {
    InstanceID string
    Version    string
    Status     string
    EventCount int
    StepStarts map[string]int // count of step started events per step ID
    StepStates map[string]string
    Record     string
}

func OpenPersistent(dbPath string, stores *Stores) (PersistentHost, error)
```

Also expose `RegisterConflictCheck(dbPath string) error`: attempts to register a changed workflow definition under existing version `"1.0.0"` on an already-initialized database and returns the AWIS error (must be non-nil!).

## 4. Frozen Acceptance Matrix

### Functional (v1.0.0)
- `F1`: Enterprise critical security ticket (`outage` + `security`) -> escalates to `oncall-sec`, `target_minutes=15`, reserves `sec-1`, writes alert & record `escalated:...`.
- `F2`: Standard critical outage ticket -> escalates to `oncall-sre`, `target_minutes=30`, reserves `sre-1`, writes alert & record.
- `F3`: Enterprise high bug ticket (`timeout`) -> escalates to `tier2-eng` — **wait, `tier2-eng` has no roster in default fixture**, so test MUST fail cleanly at `assign_oncall` with zero alerts and zero records! (Also test with a populated `tier2-eng` roster to confirm success path.)
- `F4`: Standard high bug ticket (`error`) -> does NOT escalate, drafts reply, queues ticket, `target_minutes=240`, writes `queued:...`.
- `F5`: Trial normal inquiry -> does NOT escalate, `queue=tier1-support`, `target_minutes=1440`, writes `queued:...`.
- `F6`: Invalid `ticket_id`, `customer_tier`, empty `subject`, empty `body`, or bad `reported_at` -> fails at `parse_ticket` with zero alerts, zero queued items, zero records, zero roster changes.
- `F7`: Simulated page failure (`FailPageFor[id]=true`) on escalated ticket -> fails at `page_oncall`, **releases reserved engineer slot** (`Available=true`, `ReservedBy=""`), zero alerts, zero records.
- `F8`: Roster exhaustion (all `oncall-sre` unavailable) -> fails at `assign_oncall`, zero alerts, zero records.

### Session Admission (v1.0.0)
- `A1`: 8 concurrent `SubmitV1` calls with same key & identical input -> all return the same `InstanceID`, 1 alert/queued entry, 1 record.
- `A2`: Same key & changed input -> rejected with error before submission; original instance unchanged.
- `A3`: Same key & identical input after a failed instance -> returns the original failed `InstanceID` and failed status without re-executing.

### Durability & Version Safety (SQLite PersistentHost)
- `D1`: Execute v1 ticket to completion on SQLite, close host, reopen fresh host on same `dbPath`, inspect instance -> same `InstanceID`, `Version="1.0.0"`, `Status="completed"`, exact `Record`, `StepStarts` == 1 for every visited step and 0 for unvisited branch steps.
- `D2`: Worker crash recovery (`SIGKILL`): start v1 ticket on `dbPath`, kill worker subprocess after `parse_ticket` commits, reopen SQLite with fresh worker, run to completion -> exact same `InstanceID`, `Version="1.0.0"`, `Record`, 1 start per visited step (no duplicate step execution on `parse_ticket`!).
- `D3`: Calling `StartVersion` with unregistered version `"9.9.9"` -> returns non-nil error.
- `D4`: Calling `RegisterConflictCheck` (changed definition at `"1.0.0"`) -> returns non-nil error.

### Requirements Change (v2.0.0)
- `V2-1`: Standard normal inquiry with `vip_override="true"` -> escalates to `oncall-sre`, `target_minutes=15`, `sla_due_at` = `reported_at + 15m`, reserves `sre-1`, writes `escalated:...`.
- `V2-2`: Security normal-sounding? (Actually `security` keyword implies `critical`, so test `category="inquiry"` with `vip_override="true"` -> `oncall-sre`, `15m`; and `category="security"` with `vip_override="true"` -> `oncall-sec`, `15m`.)
- `V2-3`: Trial normal inquiry with `vip_override="false"` -> behaves identically to v1 (`queued:...`, `1440m`).
- `V2-4`: Invalid `vip_override="yes"` -> fails before any simulated effect (zero alerts, zero queued, zero records, zero roster changes).
- `V2-5`: Same SQLite DB executes v1 (`1.0.0`) AND v2 (`2.0.0`) instances cleanly, and recovers a SIGKILL-interrupted v1 instance under `1.0.0` AND a SIGKILL-interrupted v2 instance under `2.0.0`.
- `V2-6`: (Generated path only) v2 regeneration happens in a fresh directory; v1 application-owned Go files remain byte-for-byte identical.

## 5. Non-Negotiable Constraints
- Do NOT modify AWIS product code (anything outside `trial/workspaces/<your-workspace>/`).
- Do NOT use real network/external effects.
- Do NOT weaken any acceptance criterion.
- Log every internal AWIS source inspection (file path + reason) in `SESSION_NOTES.md`.
- Log every defect, failed command, and workaround in `SESSION_NOTES.md`.
