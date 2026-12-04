package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikeyb20/bms-bridge/cmms/store"
	"github.com/mikeyb20/bms-bridge/internal/clock"
)

var (
	t0     = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	secret = []byte("test-secret")
)

type fixture struct {
	srv   *httptest.Server
	clock *clock.Fake
	store *store.SQLite
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	clk := clock.NewFake(t0)
	st, err := store.OpenSQLite(filepath.Join(t.TempDir(), "cmms.db"), clk)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Server{Store: st, Secret: secret, Clock: clk, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Routes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(func() { srv.Close(); st.Close() })
	return &fixture{srv: srv, clock: clk, store: st}
}

var n int
var nMu sync.Mutex

// body builds a schema-valid webhook. Each call gets a fresh key unless
// key is given.
func body(t *testing.T, mutate func(map[string]any)) map[string]any {
	nMu.Lock()
	n++
	i := n
	nMu.Unlock()
	b := map[string]any{
		"schema_version":  2,
		"event_id":        fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
		"idempotency_key": fmt.Sprintf("%064x", i),
		"boot_id":         "11111111-1111-4111-8111-111111111111",
		"seq":             1,
		"site":            "site-001",
		"device":          "ahu-1",
		"point":           "freeze_stat",
		"alarm_type":      "freeze_stat_trip",
		"state":           "active",
		"priority":        "critical",
		"value":           true,
		"quality":         "good",
		"occurred_at":     t0.Format(time.RFC3339),
		"bridge_id":       "bridge-01",
	}
	if mutate != nil {
		mutate(b)
	}
	return b
}

type sent struct {
	code int
	body map[string]any
}

func (f *fixture) post(t *testing.T, b map[string]any, signWith []byte, at time.Time) sent {
	t.Helper()
	raw, _ := json.Marshal(b)
	tsv := at.Format(time.RFC3339)
	req, _ := http.NewRequest(http.MethodPost, f.srv.URL+"/api/v1/alarm-events", bytes.NewReader(raw))
	if k, ok := b["idempotency_key"].(string); ok {
		req.Header.Set("Idempotency-Key", k)
	}
	req.Header.Set("X-Timestamp", tsv)
	req.Header.Set("X-Signature", Sign(signWith, tsv, raw))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return sent{resp.StatusCode, out}
}

func (f *fixture) get(t *testing.T, path string, v any) {
	t.Helper()
	resp, err := http.Get(f.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET %s: %d", path, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) workOrders(t *testing.T, query string) []store.WorkOrder {
	var wos []store.WorkOrder
	f.get(t, "/api/v1/work-orders"+query, &wos)
	return wos
}

// AC-20: bad signature, or a timestamp more than 5 min old, gets 401 and
// opens nothing.
func TestAC20SignatureAndTimestamp(t *testing.T) {
	f := newFixture(t)
	cases := map[string]sent{
		"wrong secret":        f.post(t, body(t, nil), []byte("wrong"), t0),
		"6 min old":           f.post(t, body(t, nil), secret, t0.Add(-6*time.Minute)),
		"6 min in the future": f.post(t, body(t, nil), secret, t0.Add(6*time.Minute)),
	}
	wantReason := map[string]string{
		"wrong secret":        "bad_signature",
		"6 min old":           "timestamp_out_of_window",
		"6 min in the future": "timestamp_out_of_window",
	}
	for name, r := range cases {
		if r.code != http.StatusUnauthorized || r.body["reason"] != wantReason[name] || r.body["server_time"] != t0.Format(time.RFC3339Nano) {
			t.Errorf("%s: %d %v, want 401 reason %s with server_time", name, r.code, r.body, wantReason[name])
		}
	}
	// A tampered body with the original signature.
	b := body(t, nil)
	raw, _ := json.Marshal(b)
	tsv := t0.Format(time.RFC3339)
	sig := Sign(secret, tsv, raw)
	raw = bytes.Replace(raw, []byte(`"critical"`), []byte(`"low"`), 1)
	req, _ := http.NewRequest(http.MethodPost, f.srv.URL+"/api/v1/alarm-events", bytes.NewReader(raw))
	req.Header.Set("Idempotency-Key", b["idempotency_key"].(string))
	req.Header.Set("X-Timestamp", tsv)
	req.Header.Set("X-Signature", sig)
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("tampered body: %d, want 401", resp.StatusCode)
	}
	// Missing headers.
	resp, _ = http.Post(f.srv.URL+"/api/v1/alarm-events", "application/json", strings.NewReader("{}"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unsigned: %d, want 401", resp.StatusCode)
	}

	if wos := f.workOrders(t, ""); len(wos) != 0 {
		t.Fatalf("rejected requests opened %d WOs", len(wos))
	}
	var st store.Stats
	f.get(t, "/api/v1/stats", &st)
	if st.Rejected != 5 || st.Receipts != 0 {
		t.Fatalf("stats %+v", st)
	}
	// Inside the window is fine.
	if r := f.post(t, body(t, nil), secret, t0.Add(-4*time.Minute)); r.code != 201 {
		t.Fatalf("4 min old: %d", r.code)
	}
}

func TestBadBodies(t *testing.T) {
	f := newFixture(t)
	bad := map[string]map[string]any{
		"schema: unknown state":  body(t, func(b map[string]any) { b["state"] = "open" }),
		"schema: extra field":    body(t, func(b map[string]any) { b["colour"] = "red" }),
		"schema: missing seq":    body(t, func(b map[string]any) { delete(b, "seq") }),
		"schema: bad key format": body(t, func(b map[string]any) { b["idempotency_key"] = "abc" }),
	}
	for name, b := range bad {
		if r := f.post(t, b, secret, t0); r.code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400 (%v)", name, r.code, r.body)
		}
	}
	// Header and body keys disagree.
	b := body(t, nil)
	raw, _ := json.Marshal(b)
	tsv := t0.Format(time.RFC3339)
	req, _ := http.NewRequest(http.MethodPost, f.srv.URL+"/api/v1/alarm-events", bytes.NewReader(raw))
	req.Header.Set("Idempotency-Key", fmt.Sprintf("%064x", 999999))
	req.Header.Set("X-Timestamp", tsv)
	req.Header.Set("X-Signature", Sign(secret, tsv, raw))
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("key mismatch: %d, want 400", resp.StatusCode)
	}
	if wos := f.workOrders(t, ""); len(wos) != 0 {
		t.Fatalf("bad bodies opened %d WOs", len(wos))
	}
}

// Create, replay, dedup over HTTP, with the contract's status codes.
func TestCreateReplayDedupHTTP(t *testing.T) {
	f := newFixture(t)
	b := body(t, nil)
	r1 := f.post(t, b, secret, t0)
	if r1.code != 201 || r1.body["result"] != "created" {
		t.Fatalf("create: %+v", r1)
	}
	r2 := f.post(t, b, secret, t0) // same key
	if r2.code != 200 || r2.body["result"] != "replay" || r2.body["work_order_id"] != r1.body["work_order_id"] {
		t.Fatalf("replay: %+v", r2)
	}
	r3 := f.post(t, body(t, nil), secret, t0) // new key, same alarm
	if r3.code != 200 || r3.body["result"] != "deduplicated" {
		t.Fatalf("dedup: %+v", r3)
	}
	var st store.Stats
	f.get(t, "/api/v1/stats", &st)
	if st != (store.Stats{Receipts: 2, Replays: 1, Deduplicated: 1, Created: 1}) {
		t.Fatalf("stats %+v", st)
	}
}

// AC-21 over HTTP: set in_progress through the API, then a new key
// increments event_count and opens nothing.
func TestAC21HTTP(t *testing.T) {
	f := newFixture(t)
	r := f.post(t, body(t, nil), secret, t0)
	id := int(r.body["work_order_id"].(float64))
	resp, _ := http.Post(fmt.Sprintf("%s/api/v1/work-orders/%d/status", f.srv.URL, id), "application/json", strings.NewReader(`{"status":"in_progress","by":"tech"}`))
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	f.post(t, body(t, nil), secret, t0)
	wos := f.workOrders(t, "?site=site-001&point=ahu-1/freeze_stat")
	if len(wos) != 1 || wos[0].Status != "in_progress" || wos[0].EventCount != 2 || !wos[0].IsActive {
		t.Fatalf("%+v", wos)
	}
}

// Done-when: 20 concurrent webhooks with different keys → 1 WO (AC-23,
// through HTTP this time).
func TestAC23HTTPConcurrent(t *testing.T) {
	f := newFixture(t)
	var wg sync.WaitGroup
	codes := make(chan int, 20)
	for i := 0; i < 20; i++ {
		b := body(t, nil)
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- f.post(t, b, secret, t0).code
		}()
	}
	wg.Wait()
	close(codes)
	created := 0
	for c := range codes {
		if c == 201 {
			created++
		} else if c != 200 {
			t.Fatalf("status %d", c)
		}
	}
	if wos := f.workOrders(t, ""); created != 1 || len(wos) != 1 || wos[0].EventCount != 20 {
		t.Fatalf("created %d, wos %+v", created, wos)
	}
}

// AC-24: fire service Phase I is event-only: 0 WOs, 1 event in /events.
func TestAC24FireServiceEventOnly(t *testing.T) {
	f := newFixture(t)
	r := f.post(t, body(t, func(b map[string]any) {
		b["device"], b["point"], b["alarm_type"] = "elevator-1", "mode", "fire_service_phase_1"
		b["priority"], b["value"], b["work_order"] = "high", "fire_phase_1", false
	}), secret, t0)
	if r.code != 200 || r.body["result"] != "event_logged" || r.body["work_order_id"] != nil {
		t.Fatalf("%+v", r)
	}
	var evs []store.Event
	f.get(t, "/api/v1/events?site=site-001&device=elevator-1&since="+t0.Add(-time.Minute).Format(time.RFC3339), &evs)
	if len(evs) != 1 || evs[0].EventType != "fire_service_phase_1" || evs[0].Point != "mode" {
		t.Fatalf("events %+v", evs)
	}
	if wos := f.workOrders(t, ""); len(wos) != 0 {
		t.Fatalf("event-only opened %d WOs", len(wos))
	}
}

func TestStatusAndCloseEndpoints(t *testing.T) {
	f := newFixture(t)
	r := f.post(t, body(t, nil), secret, t0)
	id := int(r.body["work_order_id"].(float64))
	post := func(path, payload string) int {
		resp, err := http.Post(f.srv.URL+path, "application/json", strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := post("/api/v1/work-orders/999/status", `{"status":"closed"}`); c != 404 {
		t.Errorf("missing WO: %d", c)
	}
	if c := post(fmt.Sprintf("/api/v1/work-orders/%d/status", id), `{"status":"bogus"}`); c != 400 {
		t.Errorf("bogus status: %d", c)
	}
	if c := post(fmt.Sprintf("/api/v1/work-orders/%d/close", id), ``); c != 200 {
		t.Errorf("close: %d", c)
	}
	if c := post(fmt.Sprintf("/api/v1/work-orders/%d/status", id), `{"status":"open"}`); c != 409 {
		t.Errorf("reopen closed: %d", c)
	}
	if c := post("/api/v1/work-orders/999/close", ``); c != 404 {
		t.Errorf("close missing: %d", c)
	}
	if wos := f.workOrders(t, "?active=true"); len(wos) != 0 {
		t.Fatalf("%+v", wos)
	}
	if wos := f.workOrders(t, "?status=closed"); len(wos) != 1 || wos[0].ClosedAt == nil {
		t.Fatalf("%+v", wos)
	}
}
