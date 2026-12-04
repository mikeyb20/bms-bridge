// Package store is cmms-mock's persistence: work orders, the two dedup
// layers, the event-only log and counters (design/07).
//
// Store is the interface the HTTP handlers use; SQLite is the v1 backend.
// Swapping in Postgres or a real CMMS adapter means a new implementation of
// this interface, not new handlers.
package store

import (
	"context"
	"errors"
	"time"
)

// Work-order statuses. The first four are "active": they hold the dedup slot.
const (
	StatusOpen       = "open"
	StatusAssigned   = "assigned"
	StatusInProgress = "in_progress"
	StatusOnHold     = "on_hold"
	StatusCompleted  = "completed"
	StatusClosed     = "closed"
	StatusCancelled  = "cancelled"
)

// IsActive reports whether a status holds the one-active-WO slot (R1).
func IsActive(status string) bool {
	switch status {
	case StatusOpen, StatusAssigned, StatusInProgress, StatusOnHold:
		return true
	}
	return false
}

// ValidStatus reports whether s is a status the contract knows.
func ValidStatus(s string) bool {
	return IsActive(s) || s == StatusCompleted || s == StatusClosed || s == StatusCancelled
}

// Result kinds, as in contracts/cmms-api.openapi.yaml EventResult.
const (
	ResultCreated      = "created"
	ResultDeduplicated = "deduplicated"
	ResultReplay       = "replay"
	ResultNoted        = "noted"
	ResultEventLogged  = "event_logged"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrIllegalTransition = errors.New("illegal status transition")
)

// AlarmEvent is a verified, schema-valid webhook.
type AlarmEvent struct {
	IdempotencyKey string
	EventID        string
	BootID         string
	Seq            int64
	Site           string
	Device         string
	Point          string
	AlarmType      string
	State          string // active | cleared
	Priority       string
	ProblemCode    *string
	AssetID        *string
	Location       *string
	WorkOrder      bool // false = event only
	OccurredAt     time.Time
	Detail         map[string]any // value, units, quality, bridge_id, reason, affected_devices
}

// Result is what the webhook gets back. A replay returns the stored result
// of the first delivery, with Kind replay.
type Result struct {
	Kind        string
	WorkOrderID *int64
	StatusCode  int
}

// WorkOrder is the API view (contract WorkOrder).
type WorkOrder struct {
	ID             int64      `json:"id"`
	Site           string     `json:"site"`
	Point          string     `json:"point"`
	AlarmType      string     `json:"alarm_type"`
	AssetID        *string    `json:"asset_id"`
	Location       *string    `json:"location"`
	ProblemCode    *string    `json:"problem_code"`
	Priority       string     `json:"priority"`
	Status         string     `json:"status"`
	IsActive       bool       `json:"is_active"`
	RelatedTo      *int64     `json:"related_to"`
	RepeatCallback bool       `json:"repeat_callback"`
	OpenedAt       time.Time  `json:"opened_at"`
	ClosedAt       *time.Time `json:"closed_at"`
	EventCount     int64      `json:"event_count"`
	LastSeq        int64      `json:"last_seq"`
}

// Filter selects work orders. Empty fields match everything.
type Filter struct {
	Site   string
	Point  string // device/point
	Status string
	Active *bool
}

// Event is an event-only log row (contract Event).
type Event struct {
	ID         int64          `json:"id"`
	Site       string         `json:"site"`
	Device     string         `json:"device"`
	Point      string         `json:"point"`
	EventType  string         `json:"event_type"`
	State      *string        `json:"state"`
	Detail     map[string]any `json:"detail,omitempty"`
	OccurredAt time.Time      `json:"occurred_at"`
}

// EventFilter selects events.
type EventFilter struct {
	Site   string
	Device string
	Since  *time.Time
}

// Stats are the counters the harness compares with webhook-tap.
type Stats struct {
	Receipts        int64 `json:"receipts"`
	Replays         int64 `json:"replays"`
	Deduplicated    int64 `json:"deduplicated"`
	Created         int64 `json:"created"`
	RepeatCallbacks int64 `json:"repeat_callbacks"`
	Rejected        int64 `json:"rejected"`
}

// Store is cmms-mock's persistence interface.
type Store interface {
	ApplyAlarmEvent(ctx context.Context, ev AlarmEvent) (Result, error)
	ListWorkOrders(ctx context.Context, f Filter) ([]WorkOrder, error)
	SetStatus(ctx context.Context, id int64, status, by string) error
	CloseWorkOrder(ctx context.Context, id int64, by string) error
	ListEvents(ctx context.Context, f EventFilter) ([]Event, error)
	Stats(ctx context.Context) (Stats, error)
	CountRejected(ctx context.Context) error
	Close() error
}
