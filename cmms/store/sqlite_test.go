package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/clock"
)

var t0 = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

func open(t *testing.T) *SQLite {
	t.Helper()
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "cmms.db"), clock.NewFake(t0))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func key(parts ...any) string {
	h := sha256.Sum256([]byte(fmt.Sprint(parts...)))
	return hex.EncodeToString(h[:])
}

func ev(boot string, seq int64, state string) AlarmEvent {
	return AlarmEvent{
		IdempotencyKey: key(boot, seq, state), EventID: key("ev", boot, seq), BootID: boot, Seq: seq,
		Site: "site-001", Device: "ahu-1", Point: "freeze_stat", AlarmType: "freeze_stat_trip",
		State: state, Priority: "critical", WorkOrder: true, OccurredAt: t0,
	}
}

func mustApply(t *testing.T, s *SQLite, e AlarmEvent) Result {
	t.Helper()
	r, err := s.ApplyAlarmEvent(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func active(t *testing.T, s *SQLite) []WorkOrder {
	t.Helper()
	yes := true
	wos, err := s.ListWorkOrders(context.Background(), Filter{Active: &yes})
	if err != nil {
		t.Fatal(err)
	}
	return wos
}

func TestCreateReplayDedup(t *testing.T) {
	s := open(t)
	r := mustApply(t, s, ev("b1", 1, "active"))
	if r.Kind != ResultCreated || r.StatusCode != 201 || r.WorkOrderID == nil {
		t.Fatalf("first: %+v", r)
	}
	// Same key again: layer 1 returns the stored answer.
	r2 := mustApply(t, s, ev("b1", 1, "active"))
	if r2.Kind != ResultReplay || r2.StatusCode != 200 || *r2.WorkOrderID != *r.WorkOrderID {
		t.Fatalf("replay: %+v", r2)
	}
	// New key, same alarm (a restart: new boot): layer 2 absorbs it.
	r3 := mustApply(t, s, ev("b2", 1, "active"))
	if r3.Kind != ResultDeduplicated || *r3.WorkOrderID != *r.WorkOrderID {
		t.Fatalf("dedup: %+v", r3)
	}
	wos := active(t, s)
	if len(wos) != 1 || wos[0].EventCount != 2 || wos[0].Point != "ahu-1/freeze_stat" || wos[0].Status != "open" {
		t.Fatalf("wos %+v", wos)
	}
	st, _ := s.Stats(context.Background())
	if st != (Stats{Receipts: 2, Replays: 1, Deduplicated: 1, Created: 1}) {
		t.Fatalf("stats %+v", st)
	}
}

// AC-21: a WO a tech has set to in_progress still absorbs new occurrences.
func TestAC21InProgressStillDeduplicates(t *testing.T) {
	s := open(t)
	r := mustApply(t, s, ev("b1", 1, "active"))
	for _, st := range []string{StatusAssigned, StatusInProgress, StatusOnHold} {
		if err := s.SetStatus(context.Background(), *r.WorkOrderID, st, "tech"); err != nil {
			t.Fatal(err)
		}
		before := active(t, s)[0].EventCount
		r2 := mustApply(t, s, ev("b-"+st, 1, "active"))
		wos := active(t, s)
		if r2.Kind != ResultDeduplicated || len(wos) != 1 || wos[0].EventCount != before+1 || wos[0].Status != st {
			t.Fatalf("%s: result %+v wos %+v", st, r2, wos)
		}
	}
}

// AC-23: 20 concurrent webhooks for one alarm with different keys give
// exactly one WO.
func TestAC23ConcurrentWebhooksOneWorkOrder(t *testing.T) {
	s := open(t)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.ApplyAlarmEvent(context.Background(), ev(fmt.Sprintf("boot-%d", i), 1, "active"))
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	wos, _ := s.ListWorkOrders(context.Background(), Filter{})
	if len(wos) != 1 || wos[0].EventCount != 20 {
		t.Fatalf("wos %+v", wos)
	}
	st, _ := s.Stats(context.Background())
	if st.Created != 1 || st.Deduplicated != 19 || st.Receipts != 20 {
		t.Fatalf("stats %+v", st)
	}
}

// AC-24 (store side): work_order false logs an event and never opens a WO.
func TestEventOnly(t *testing.T) {
	s := open(t)
	e := ev("b1", 1, "active")
	e.AlarmType, e.Point, e.Device, e.WorkOrder = "fire_service_phase_1", "mode", "elevator-1", false
	e.Detail = map[string]any{"value": "fire_phase_1", "quality": "good"}
	r := mustApply(t, s, e)
	if r.Kind != ResultEventLogged || r.WorkOrderID != nil {
		t.Fatalf("%+v", r)
	}
	wos, _ := s.ListWorkOrders(context.Background(), Filter{})
	evs, _ := s.ListEvents(context.Background(), EventFilter{Site: "site-001"})
	if len(wos) != 0 || len(evs) != 1 || evs[0].EventType != "fire_service_phase_1" || evs[0].Detail["value"] != "fire_phase_1" {
		t.Fatalf("wos %+v events %+v", wos, evs)
	}
	// A replay of the event is not logged twice.
	if r := mustApply(t, s, e); r.Kind != ResultReplay {
		t.Fatalf("replay %+v", r)
	}
	evs, _ = s.ListEvents(context.Background(), EventFilter{})
	since := t0.Add(time.Second)
	later, _ := s.ListEvents(context.Background(), EventFilter{Since: &since})
	if len(evs) != 1 || len(later) != 0 {
		t.Fatalf("events %d, since-filtered %d", len(evs), len(later))
	}
}

func TestClearedNotesButNeverCloses(t *testing.T) {
	s := open(t)
	mustApply(t, s, ev("b1", 1, "active"))
	r := mustApply(t, s, ev("b1", 2, "cleared"))
	wos := active(t, s)
	if r.Kind != ResultNoted || len(wos) != 1 || wos[0].Status != "open" || wos[0].LastSeq != 2 {
		t.Fatalf("result %+v wos %+v", r, wos)
	}
	// Cleared with no active WO: noted, nothing created.
	other := ev("b1", 1, "cleared")
	other.AlarmType = "fan_fail"
	if r := mustApply(t, s, other); r.Kind != ResultNoted || r.WorkOrderID != nil {
		t.Fatalf("%+v", r)
	}
}

// A2: within one boot, a lower seq never moves the WO backwards. A new
// boot restarts seq at 1 and is accepted.
func TestSeqOrderingPerBoot(t *testing.T) {
	s := open(t)
	mustApply(t, s, ev("b1", 1, "active"))
	mustApply(t, s, ev("b1", 3, "cleared"))
	mustApply(t, s, ev("b1", 2, "active")) // late: ignored for state
	wo := active(t, s)[0]
	if wo.LastSeq != 3 {
		t.Fatalf("last_seq %d, want 3", wo.LastSeq)
	}
	var state string
	s.db.QueryRow(`SELECT last_state FROM work_orders WHERE id = ?`, wo.ID).Scan(&state)
	if state != "cleared" {
		t.Fatalf("state %q moved backwards", state)
	}
	mustApply(t, s, ev("b2", 1, "active")) // bridge restarted
	wo = active(t, s)[0]
	s.db.QueryRow(`SELECT last_state FROM work_orders WHERE id = ?`, wo.ID).Scan(&state)
	if wo.LastSeq != 1 || state != "active" {
		t.Fatalf("after new boot: last_seq %d state %q", wo.LastSeq, state)
	}
}

func TestStatusTransitionsAndClose(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	id := *mustApply(t, s, ev("b1", 1, "active")).WorkOrderID
	if err := s.SetStatus(ctx, 999, StatusClosed, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	if err := s.SetStatus(ctx, id, "bogus", ""); !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("bogus: %v", err)
	}
	if err := s.SetStatus(ctx, id, StatusCompleted, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(ctx, id, StatusOpen, ""); !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("completed -> open: %v", err)
	}
	if err := s.CloseWorkOrder(ctx, id, "tech"); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseWorkOrder(ctx, id, "tech"); err != nil {
		t.Fatalf("closing twice: %v", err)
	}
	wos, _ := s.ListWorkOrders(ctx, Filter{Status: StatusClosed})
	if len(wos) != 1 || wos[0].IsActive || wos[0].ClosedAt == nil {
		t.Fatalf("%+v", wos)
	}
	// The slot is free: the next occurrence opens a new WO (AC-19 store side).
	r := mustApply(t, s, ev("b1", 5, "active"))
	if r.Kind != ResultCreated || *r.WorkOrderID == id {
		t.Fatalf("%+v", r)
	}
}

func TestReopenExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cmms.db")
	s, err := OpenSQLite(path, clock.NewFake(t0))
	if err != nil {
		t.Fatal(err)
	}
	mustApply(t, s, ev("b1", 1, "active"))
	s.Close()
	s2, err := OpenSQLite(path, clock.NewFake(t0))
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if r := mustApply(t, s2, ev("b1", 1, "active")); r.Kind != ResultReplay {
		t.Fatalf("receipts lost across restart: %+v", r)
	}
}
