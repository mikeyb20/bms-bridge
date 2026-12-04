// Package api is cmms-mock's HTTP surface (contracts/cmms-api.openapi.yaml).
package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mikeyb20/bms-bridge/cmms/store"
	"github.com/mikeyb20/bms-bridge/internal/clock"
	"github.com/mikeyb20/bms-bridge/internal/contract"
)

// MaxSkew is how far X-Timestamp may be from the CMMS clock, past or
// future (R14, D-39): older requests are replays, and a future bound stops a
// captured request being held and replayed later.
const MaxSkew = 5 * time.Minute

const maxBody = 1 << 20

// Server holds the handlers' dependencies.
type Server struct {
	Store  store.Store
	Secret []byte
	Clock  clock.Clock
	Log    *slog.Logger
}

// Routes registers every endpoint on mux.
func (s *Server) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/alarm-events", s.alarmEvent)
	mux.HandleFunc("GET /api/v1/work-orders", s.listWorkOrders)
	mux.HandleFunc("POST /api/v1/work-orders/{id}/status", s.setStatus)
	mux.HandleFunc("POST /api/v1/work-orders/{id}/close", s.closeWorkOrder)
	mux.HandleFunc("GET /api/v1/events", s.listEvents)
	mux.HandleFunc("GET /api/v1/stats", s.stats)
}

// Sign returns the X-Signature for a timestamp and body: hex HMAC-SHA256
// over "<timestamp>.<body>" (contracts/webhook-event.schema.json).
func Sign(secret []byte, timestamp string, body []byte) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(timestamp))
	m.Write([]byte("."))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) reject(ctx context.Context, w http.ResponseWriter, code int, msg string, attrs ...any) {
	if err := s.Store.CountRejected(ctx); err != nil {
		s.Log.Error("count rejected", "error", err)
	}
	s.Log.Warn("webhook rejected", append([]any{"status", code, "reason", msg}, attrs...)...)
	writeJSON(w, code, map[string]any{"error": msg})
}

// Auth failure reasons in the 401 body (D-39, cmms-api AuthError).
const (
	ReasonBadSignature = "bad_signature"
	ReasonOutOfWindow  = "timestamp_out_of_window"
)

// verify checks the signature first, then the time window (D-39): only a
// request that is provably from the bridge can tell us its clock is off.
// Both failures are 401 (AC-20). A missing or unparseable timestamp can't
// be signed meaningfully, so it counts as a bad signature.
func (s *Server) verify(r *http.Request, body []byte) (reason string, ok bool) {
	tsHeader := r.Header.Get("X-Timestamp")
	got, err := hex.DecodeString(r.Header.Get("X-Signature"))
	if err != nil || len(got) == 0 || tsHeader == "" {
		return ReasonBadSignature, false
	}
	want, _ := hex.DecodeString(Sign(s.Secret, tsHeader, body))
	if !hmac.Equal(got, want) {
		return ReasonBadSignature, false
	}
	t, err := time.Parse(time.RFC3339Nano, tsHeader)
	if err != nil {
		return ReasonBadSignature, false
	}
	if d := s.Clock.Now().Sub(t); d > MaxSkew || d < -MaxSkew {
		// M-17 (D-39): also open the clock_skew WO for the bridge's sites.
		return ReasonOutOfWindow, false
	}
	return "", true
}

func (s *Server) unauthorized(ctx context.Context, w http.ResponseWriter, r *http.Request, reason string) {
	if err := s.Store.CountRejected(ctx); err != nil {
		s.Log.Error("count rejected", "error", err)
	}
	s.Log.Warn("webhook rejected", "status", 401, "reason", reason, "remote", r.RemoteAddr)
	writeJSON(w, http.StatusUnauthorized, map[string]any{
		"reason":      reason,
		"server_time": s.Clock.Now().Format(time.RFC3339Nano),
	})
}

// webhook mirrors contracts/webhook-event.schema.json. The schema has
// already been checked when this is decoded.
type webhook struct {
	SchemaVersion   int       `json:"schema_version"`
	EventID         string    `json:"event_id"`
	IdempotencyKey  string    `json:"idempotency_key"`
	BootID          string    `json:"boot_id"`
	Seq             int64     `json:"seq"`
	Site            string    `json:"site"`
	Device          string    `json:"device"`
	Point           string    `json:"point"`
	AssetID         *string   `json:"asset_id"`
	Location        *string   `json:"location"`
	AlarmType       string    `json:"alarm_type"`
	ProblemCode     *string   `json:"problem_code"`
	State           string    `json:"state"`
	Priority        string    `json:"priority"`
	WorkOrder       *bool     `json:"work_order"`
	Value           any       `json:"value"`
	Units           *string   `json:"units"`
	Quality         string    `json:"quality"`
	OccurredAt      time.Time `json:"occurred_at"`
	BridgeID        string    `json:"bridge_id"`
	AffectedDevices []string  `json:"affected_devices"`
	Reason          *string   `json:"reason"`
}

func (s *Server) alarmEvent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		s.reject(ctx, w, http.StatusBadRequest, "body too large or unreadable")
		return
	}
	// Authenticate before parsing anything (AC-20): an unsigned request
	// never reaches the schema validator or the database.
	if reason, ok := s.verify(r, body); !ok {
		s.unauthorized(ctx, w, r, reason)
		return
	}
	vs, err := contract.WebhookEvent.ValidateJSON(body)
	if err != nil {
		s.reject(ctx, w, http.StatusBadRequest, "malformed JSON: "+err.Error())
		return
	}
	if len(vs) > 0 {
		msgs := make([]string, len(vs))
		for i, v := range vs {
			msgs[i] = v.Path + ": " + v.Msg
		}
		s.reject(ctx, w, http.StatusBadRequest, "schema: "+strings.Join(msgs, "; "))
		return
	}
	var wh webhook
	if err := json.Unmarshal(body, &wh); err != nil {
		s.reject(ctx, w, http.StatusBadRequest, err.Error())
		return
	}
	if r.Header.Get("Idempotency-Key") != wh.IdempotencyKey {
		s.reject(ctx, w, http.StatusBadRequest, "Idempotency-Key header does not match body idempotency_key")
		return
	}

	detail := map[string]any{"value": wh.Value, "quality": wh.Quality, "bridge_id": wh.BridgeID, "priority": wh.Priority}
	if wh.Units != nil {
		detail["units"] = *wh.Units
	}
	if wh.Reason != nil {
		detail["reason"] = *wh.Reason
	}
	if len(wh.AffectedDevices) > 0 {
		detail["affected_devices"] = wh.AffectedDevices
	}
	res, err := s.Store.ApplyAlarmEvent(ctx, store.AlarmEvent{
		IdempotencyKey: wh.IdempotencyKey, EventID: wh.EventID, BootID: wh.BootID, Seq: wh.Seq,
		Site: wh.Site, Device: wh.Device, Point: wh.Point, AlarmType: wh.AlarmType, State: wh.State,
		Priority: wh.Priority, ProblemCode: wh.ProblemCode, AssetID: wh.AssetID, Location: wh.Location,
		WorkOrder: wh.WorkOrder == nil || *wh.WorkOrder, OccurredAt: wh.OccurredAt, Detail: detail,
	})
	if err != nil {
		// 5xx: the bridge retries with the same key, and the receipt table
		// makes the retry safe.
		s.Log.Error("apply alarm event", "error", err, "key", wh.IdempotencyKey)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "store failure"})
		return
	}
	s.Log.Info("alarm event", "result", res.Kind, "work_order_id", res.WorkOrderID,
		"site", wh.Site, "device", wh.Device, "point", wh.Point, "alarm_type", wh.AlarmType, "state", wh.State, "seq", wh.Seq)
	writeJSON(w, res.StatusCode, map[string]any{"result": res.Kind, "work_order_id": res.WorkOrderID})
}

func (s *Server) listWorkOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.Filter{Site: q.Get("site"), Point: q.Get("point"), Status: q.Get("status")}
	if f.Status != "" && !store.ValidStatus(f.Status) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown status"})
		return
	}
	if a := q.Get("active"); a != "" {
		b, err := strconv.ParseBool(a)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "active must be true or false"})
			return
		}
		f.Active = &b
	}
	wos, err := s.Store.ListWorkOrders(r.Context(), f)
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wos)
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) setStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such work order"})
		return
	}
	var body struct {
		Status string `json:"status"`
		By     string `json:"by"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&body); err != nil || !store.ValidStatus(body.Status) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "body must be {\"status\": <status>}"})
		return
	}
	s.statusResult(w, s.Store.SetStatus(r.Context(), id, body.Status, body.By))
}

func (s *Server) closeWorkOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such work order"})
		return
	}
	s.statusResult(w, s.Store.CloseWorkOrder(r.Context(), id, "api"))
}

func (s *Server) statusResult(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such work order"})
	case errors.Is(err, store.ErrIllegalTransition):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
	default:
		s.serverError(w, err)
	}
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.EventFilter{Site: q.Get("site"), Device: q.Get("device")}
	if v := q.Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "since must be RFC 3339"})
			return
		}
		f.Since = &t
	}
	evs, err := s.Store.ListEvents(r.Context(), f)
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, evs)
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.Stats(r.Context())
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) serverError(w http.ResponseWriter, err error) {
	s.Log.Error("request failed", "error", err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal error"})
}
