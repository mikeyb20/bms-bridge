package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure Go, no cgo (NF-06)

	"github.com/mikeyb20/bms-bridge/internal/clock"
)

//go:embed schema.sql
var schemaSQL string

const timeFmt = time.RFC3339Nano

// SQLite is the v1 Store. One connection: SQLite allows one writer at a
// time anyway, and a single connection makes every webhook transaction
// strictly serial, which is the simplest correct answer for a mock.
type SQLite struct {
	db    *sql.DB
	clock clock.Clock
}

// OpenSQLite opens (or creates) the database at path. ":memory:" works for
// tests.
func OpenSQLite(path string, clk clock.Clock) (*SQLite, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &SQLite{db: db, clock: clk}, nil
}

func (s *SQLite) Close() error { return s.db.Close() }

func ts(t time.Time) string { return t.UTC().Format(timeFmt) }

func bump(ctx context.Context, tx *sql.Tx, name string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO counters (name, value) VALUES (?, 1)
		ON CONFLICT (name) DO UPDATE SET value = value + 1`, name)
	return err
}

// ApplyAlarmEvent is one transaction per webhook (design/07):
//  1. receipt lookup: a known idempotency key returns the stored answer;
//  2. event-only (work_order false): log to events, never a WO;
//  3. active: upsert on the active-WO partial index;
//     cleared: note on the active WO, never close it;
//  4. record the event row and the receipt.
func (s *SQLite) ApplyAlarmEvent(ctx context.Context, ev AlarmEvent) (res Result, err error) {
	now := s.clock.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	// Layer 1: idempotency key.
	var woID sql.NullInt64
	var code int
	var kind string
	err = tx.QueryRowContext(ctx, `SELECT work_order_id, status_code, result FROM webhook_receipts WHERE idempotency_key = ?`,
		ev.IdempotencyKey).Scan(&woID, &code, &kind)
	switch {
	case err == nil:
		if err = bump(ctx, tx, "replays"); err != nil {
			return res, err
		}
		res = Result{Kind: ResultReplay, StatusCode: 200}
		if woID.Valid {
			res.WorkOrderID = &woID.Int64
		}
		return res, tx.Commit()
	case !errors.Is(err, sql.ErrNoRows):
		return res, err
	}

	detail, _ := json.Marshal(ev.Detail)
	switch {
	case !ev.WorkOrder:
		// Event only (fire service, emergency power, shelve, clock_skew...).
		_, err = tx.ExecContext(ctx, `INSERT INTO events (site, device, point, event_type, state, detail, occurred_at, received_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			ev.Site, ev.Device, ev.Point, ev.AlarmType, ev.State, string(detail), ts(ev.OccurredAt), ts(now))
		if err != nil {
			return res, err
		}
		res = Result{Kind: ResultEventLogged, StatusCode: 200}

	case ev.State == "active":
		res, err = s.applyActive(ctx, tx, ev, now)
		if err != nil {
			return res, err
		}

	default: // cleared
		res, err = s.applyCleared(ctx, tx, ev, now)
		if err != nil {
			return res, err
		}
	}

	var id any
	if res.WorkOrderID != nil {
		id = *res.WorkOrderID
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO webhook_receipts (idempotency_key, received_at, work_order_id, status_code, result)
		VALUES (?, ?, ?, ?, ?)`, ev.IdempotencyKey, ts(now), id, res.StatusCode, res.Kind); err != nil {
		return res, err
	}
	if err = bump(ctx, tx, "receipts"); err != nil {
		return res, err
	}
	return res, tx.Commit()
}

type activeWO struct {
	id     int64
	bootID string
	seq    int64
}

func (s *SQLite) findActive(ctx context.Context, tx *sql.Tx, ev AlarmEvent) (*activeWO, error) {
	var a activeWO
	err := tx.QueryRowContext(ctx, `SELECT id, last_boot_id, last_seq FROM work_orders
		WHERE site = ? AND point = ? AND alarm_type = ? AND is_active = 1`,
		ev.Site, ev.Device+"/"+ev.Point, ev.AlarmType).Scan(&a.id, &a.bootID, &a.seq)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &a, err
}

// inOrder: seq only orders events within one bridge boot. A new boot_id
// restarts seq at 1, and that must not be mistaken for an old event (A1, A2).
func inOrder(prev *activeWO, ev AlarmEvent) bool {
	return prev == nil || prev.bootID != ev.BootID || ev.Seq > prev.seq
}

func (s *SQLite) applyActive(ctx context.Context, tx *sql.Tx, ev AlarmEvent, now time.Time) (Result, error) {
	prev, err := s.findActive(ctx, tx, ev)
	if err != nil {
		return Result{}, err
	}
	applied := inOrder(prev, ev)

	// Layer 2: the partial unique index decides between insert and update.
	// The CASE keeps last_seq/last_boot_id/last_state from moving backwards.
	var id, count int64
	err = tx.QueryRowContext(ctx, `INSERT INTO work_orders
		(site, point, alarm_type, asset_id, location, problem_code, priority, status,
		 opened_at, event_count, last_seq, last_boot_id, last_state, last_event_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'open', ?, 1, ?, ?, 'active', ?)
		ON CONFLICT (site, point, alarm_type) WHERE is_active = 1 DO UPDATE SET
		  event_count   = event_count + 1,
		  last_event_at = excluded.last_event_at,
		  last_seq      = CASE WHEN excluded.last_boot_id <> last_boot_id OR excluded.last_seq > last_seq THEN excluded.last_seq ELSE last_seq END,
		  last_state    = CASE WHEN excluded.last_boot_id <> last_boot_id OR excluded.last_seq > last_seq THEN 'active' ELSE last_state END,
		  last_boot_id  = CASE WHEN excluded.last_boot_id <> last_boot_id OR excluded.last_seq > last_seq THEN excluded.last_boot_id ELSE last_boot_id END
		RETURNING id, event_count`,
		ev.Site, ev.Device+"/"+ev.Point, ev.AlarmType, ev.AssetID, ev.Location, ev.ProblemCode, ev.Priority,
		ts(now), ev.Seq, ev.BootID, ts(now)).Scan(&id, &count)
	if err != nil {
		return Result{}, err
	}
	if err := s.addEvent(ctx, tx, id, ev, applied, now); err != nil {
		return Result{}, err
	}
	if count == 1 {
		return Result{Kind: ResultCreated, WorkOrderID: &id, StatusCode: 201}, bump(ctx, tx, "created")
	}
	return Result{Kind: ResultDeduplicated, WorkOrderID: &id, StatusCode: 200}, bump(ctx, tx, "deduplicated")
}

// applyCleared adds a note to the active WO. It never closes it: a
// technician closes work orders (industry norm, design/07).
func (s *SQLite) applyCleared(ctx context.Context, tx *sql.Tx, ev AlarmEvent, now time.Time) (Result, error) {
	prev, err := s.findActive(ctx, tx, ev)
	if err != nil || prev == nil {
		return Result{Kind: ResultNoted, StatusCode: 200}, err
	}
	applied := inOrder(prev, ev)
	if applied {
		if _, err := tx.ExecContext(ctx, `UPDATE work_orders SET last_seq = ?, last_boot_id = ?, last_state = 'cleared', last_event_at = ? WHERE id = ?`,
			ev.Seq, ev.BootID, ts(now), prev.id); err != nil {
			return Result{}, err
		}
	}
	if err := s.addEvent(ctx, tx, prev.id, ev, applied, now); err != nil {
		return Result{}, err
	}
	return Result{Kind: ResultNoted, WorkOrderID: &prev.id, StatusCode: 200}, nil
}

func (s *SQLite) addEvent(ctx context.Context, tx *sql.Tx, woID int64, ev AlarmEvent, applied bool, now time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO work_order_events
		(work_order_id, event_id, boot_id, seq, state, source, applied, occurred_at, received_at)
		VALUES (?, ?, ?, ?, ?, 'bridge_rule', ?, ?, ?)`,
		woID, ev.EventID, ev.BootID, ev.Seq, ev.State, applied, ts(ev.OccurredAt), ts(now))
	return err
}

func (s *SQLite) ListWorkOrders(ctx context.Context, f Filter) ([]WorkOrder, error) {
	var where []string
	var args []any
	if f.Site != "" {
		where, args = append(where, "site = ?"), append(args, f.Site)
	}
	if f.Point != "" {
		where, args = append(where, "point = ?"), append(args, f.Point)
	}
	if f.Status != "" {
		where, args = append(where, "status = ?"), append(args, f.Status)
	}
	if f.Active != nil {
		where, args = append(where, "is_active = ?"), append(args, *f.Active)
	}
	q := `SELECT id, site, point, alarm_type, asset_id, location, problem_code, priority, status, is_active,
		related_to, repeat_callback, opened_at, closed_at, event_count, last_seq FROM work_orders`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	rows, err := s.db.QueryContext(ctx, q+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkOrder{}
	for rows.Next() {
		var w WorkOrder
		var opened string
		var closed sql.NullString
		if err := rows.Scan(&w.ID, &w.Site, &w.Point, &w.AlarmType, &w.AssetID, &w.Location, &w.ProblemCode,
			&w.Priority, &w.Status, &w.IsActive, &w.RelatedTo, &w.RepeatCallback, &opened, &closed,
			&w.EventCount, &w.LastSeq); err != nil {
			return nil, err
		}
		w.OpenedAt, _ = time.Parse(timeFmt, opened)
		if closed.Valid {
			t, _ := time.Parse(timeFmt, closed.String)
			w.ClosedAt = &t
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// allowed lists legal moves. Active statuses move freely; completed may
// still be closed; closed and cancelled are final.
func allowed(from, to string) bool {
	switch {
	case from == to:
		return true
	case IsActive(from):
		return true
	case from == StatusCompleted:
		return to == StatusClosed
	}
	return false
}

func (s *SQLite) SetStatus(ctx context.Context, id int64, status, by string) (err error) {
	if !ValidStatus(status) {
		return fmt.Errorf("%w: unknown status %q", ErrIllegalTransition, status)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	var from string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM work_orders WHERE id = ?`, id).Scan(&from); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if !allowed(from, status) {
		return fmt.Errorf("%w: %s to %s", ErrIllegalTransition, from, status)
	}
	if from == status {
		return tx.Commit()
	}
	var closedAt any
	if !IsActive(status) {
		closedAt = ts(s.clock.Now())
	}
	if _, err = tx.ExecContext(ctx, `UPDATE work_orders SET status = ?, closed_at = COALESCE(closed_at, ?) WHERE id = ?`,
		status, closedAt, id); err != nil {
		return err
	}
	return tx.Commit()
}

// CloseWorkOrder closes an active or completed WO; closing a WO that is
// already closed or cancelled changes nothing.
func (s *SQLite) CloseWorkOrder(ctx context.Context, id int64, by string) error {
	err := s.SetStatus(ctx, id, StatusClosed, by)
	if errors.Is(err, ErrIllegalTransition) {
		return nil // already final
	}
	return err
}

func (s *SQLite) ListEvents(ctx context.Context, f EventFilter) ([]Event, error) {
	var where []string
	var args []any
	if f.Site != "" {
		where, args = append(where, "site = ?"), append(args, f.Site)
	}
	if f.Device != "" {
		where, args = append(where, "device = ?"), append(args, f.Device)
	}
	if f.Since != nil {
		where, args = append(where, "occurred_at >= ?"), append(args, ts(*f.Since))
	}
	q := `SELECT id, site, device, point, event_type, state, detail, occurred_at FROM events`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	rows, err := s.db.QueryContext(ctx, q+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		var detail sql.NullString
		var occ string
		if err := rows.Scan(&e.ID, &e.Site, &e.Device, &e.Point, &e.EventType, &e.State, &detail, &occ); err != nil {
			return nil, err
		}
		e.OccurredAt, _ = time.Parse(timeFmt, occ)
		if detail.Valid && detail.String != "" && detail.String != "null" {
			_ = json.Unmarshal([]byte(detail.String), &e.Detail)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *SQLite) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	rows, err := s.db.QueryContext(ctx, `SELECT name, value FROM counters`)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var v int64
		if err := rows.Scan(&name, &v); err != nil {
			return st, err
		}
		switch name {
		case "receipts":
			st.Receipts = v
		case "replays":
			st.Replays = v
		case "deduplicated":
			st.Deduplicated = v
		case "created":
			st.Created = v
		case "rejected":
			st.Rejected = v
		}
	}
	if err := rows.Err(); err != nil {
		return st, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM work_orders WHERE repeat_callback = 1`).Scan(&st.RepeatCallbacks)
	return st, err
}

func (s *SQLite) CountRejected(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO counters (name, value) VALUES ('rejected', 1)
		ON CONFLICT (name) DO UPDATE SET value = value + 1`)
	return err
}
