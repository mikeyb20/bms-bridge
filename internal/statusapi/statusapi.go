// Package statusapi serves the bridge's read-only HTTP surface:
// GET /status, GET /status/devices/{site/device} and GET /metrics
// (contracts/bridge-status.openapi.yaml). /healthz lives in internal/health.
//
// Access rule (design/02 C4): a request from loopback is served as is; any
// other caller must send "Authorization: Bearer <BRIDGE_API_TOKEN>". With no
// token configured, remote callers are always refused.
package statusapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/pointstore"
)

// Page sizes for /status/devices/{id} (AC-09).
const (
	DefaultPageSize = 200
	MaxPageSize     = 500
)

// Server holds what the handlers read. All fields are set before Routes.
type Server struct {
	BridgeID   string
	BootID     string
	ConfigHash string
	Store      pointstore.PointStore
	Token      string // BRIDGE_API_TOKEN; empty = loopback only
}

// NewBootID returns a random UUID v4. A new one per process start lets the
// CMMS tell a restart from a replay (design/08).
func NewBootID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Routes registers the handlers on mux.
func (s *Server) Routes(mux *http.ServeMux) {
	mux.Handle("GET /status", s.guard(http.HandlerFunc(s.status)))
	mux.Handle("GET /status/devices/{id...}", s.guard(http.HandlerFunc(s.device)))
	mux.Handle("GET /metrics", s.guard(http.HandlerFunc(s.metrics)))
}

func (s *Server) guard(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.allowed(r) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="bms-bridge"`)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bearer token required for non-local requests"})
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (s *Server) allowed(r *http.Request) bool {
	if isLoopback(r.RemoteAddr) {
		return true
	}
	if s.Token == "" {
		return false
	}
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && subtle.ConstantTimeCompare([]byte(got), []byte(s.Token)) == 1
}

func isLoopback(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ---- wire types (field names follow the contract) ----

type deviceSummary struct {
	ID           string     `json:"id"`
	Family       string     `json:"family"`
	AccessTier   string     `json:"access_tier"`
	Link         string     `json:"link"`
	LastGoodRead *time.Time `json:"last_good_read"`
	Quality      string     `json:"quality"`
	Mode         *string    `json:"mode"`
	ActiveAlarms int        `json:"active_alarms"`
	PollOverruns int64      `json:"poll_overruns"`
	EndpointID   string     `json:"endpoint_id"`
	Timezone     string     `json:"timezone,omitempty"`
}

type point struct {
	ID        string    `json:"id"`
	Value     any       `json:"value"`
	Text      *string   `json:"text"`
	Units     *string   `json:"units"`
	Quality   string    `json:"quality"`
	Subsystem *string   `json:"subsystem"`
	UpdatedAt time.Time `json:"updated_at"`
}

type siteBlock struct {
	Site    string          `json:"site"`
	Devices []deviceSummary `json:"devices"`
}

type statusBody struct {
	BridgeID   string      `json:"bridge_id"`
	BootID     string      `json:"boot_id"`
	ConfigHash string      `json:"config_hash"`
	Sites      []siteBlock `json:"sites"`
	Notify     notify      `json:"notify"`
	Clock      clockBody   `json:"clock"`
}

// notify and clock are placeholders until the notifier (M-08) and the
// heartbeat clock check (M-17) exist; the contract requires them now.
type notify struct {
	QueueDepth  int `json:"queue_depth"`
	DeadLetters int `json:"dead_letters"`
}

type clockBody struct {
	OffsetS *float64 `json:"offset_s"`
	State   string   `json:"state"`
}

type deviceBody struct {
	Device        deviceSummary `json:"device"`
	Points        []point       `json:"points"`
	Alarms        []any         `json:"alarms"`
	NextPageToken *string       `json:"next_page_token"`
}

// modePoints are the points whose text is shown as the device "mode":
// elevator operating mode, AHU occupancy (contract DeviceSummary.mode).
var modePoints = []string{"mode", "occ_mode"}

func summarize(d pointstore.DeviceState) deviceSummary {
	sum := deviceSummary{
		ID: d.Key, Family: d.Family, AccessTier: d.AccessTier, Link: string(d.Link),
		LastGoodRead: d.LastGoodRead, Quality: string(d.Quality()), PollOverruns: d.PollOverruns,
		EndpointID: d.EndpointID, Timezone: d.Timezone,
	}
	for _, id := range modePoints {
		if p, ok := d.Point(id); ok && p.Text != nil && p.Quality == pointstore.Good {
			t := *p.Text
			sum.Mode = &t
			break
		}
	}
	return sum
}

func (s *Server) status(w http.ResponseWriter, _ *http.Request) {
	body := statusBody{
		BridgeID: s.BridgeID, BootID: s.BootID, ConfigHash: s.ConfigHash,
		Sites: []siteBlock{}, Clock: clockBody{State: "unknown"},
	}
	bySite := map[string]int{}
	for _, d := range s.Store.Devices() {
		i, ok := bySite[d.Site]
		if !ok {
			i = len(body.Sites)
			bySite[d.Site] = i
			body.Sites = append(body.Sites, siteBlock{Site: d.Site, Devices: []deviceSummary{}})
		}
		body.Sites[i].Devices = append(body.Sites[i].Devices, summarize(d))
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) device(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id") // "site-001/ahu-1", whether or not the slash was %2F
	d, ok := s.Store.Device(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown device " + strconv.Quote(id)})
		return
	}
	size, err := pageSize(r.URL.Query().Get("page_size"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	start, err := decodeToken(r.URL.Query().Get("page_token"), len(d.Points))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	end := min(start+size, len(d.Points))
	body := deviceBody{Device: summarize(d), Points: make([]point, 0, end-start), Alarms: []any{}}
	for _, p := range d.Points[start:end] {
		body.Points = append(body.Points, point{
			ID: p.ID, Value: p.Value, Text: p.Text, Units: nonEmpty(p.Units), Quality: string(p.Quality),
			Subsystem: nonEmpty(p.Subsystem), UpdatedAt: p.UpdatedAt,
		})
	}
	if end < len(d.Points) {
		t := encodeToken(end)
		body.NextPageToken = &t
	}
	writeJSON(w, http.StatusOK, body)
}

func pageSize(q string) (int, error) {
	if q == "" {
		return DefaultPageSize, nil
	}
	n, err := strconv.Atoi(q)
	if err != nil || n < 1 || n > MaxPageSize {
		return 0, fmt.Errorf("page_size must be 1..%d", MaxPageSize)
	}
	return n, nil
}

// Page tokens are opaque to clients: base64 of the next offset. A token
// from before a config reload that now points past the end is refused.
func encodeToken(off int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o:" + strconv.Itoa(off)))
}

func decodeToken(tok string, n int) (int, error) {
	if tok == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err == nil {
		if s, ok := strings.CutPrefix(string(raw), "o:"); ok {
			if off, err := strconv.Atoi(s); err == nil && off >= 0 && off < n {
				return off, nil
			}
		}
	}
	return 0, fmt.Errorf("invalid page_token")
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// ---- /metrics ----

// metric families, all labelled {site, device} and nothing else (AC-08,
// design/02 A5). A point label would multiply series by ~2,000 per device.
type family struct {
	name, help, kind string
	value            func(d pointstore.DeviceState) float64
}

var families = []family{
	{"bridge_device_polls_total", "Poll cycles completed.", "counter", func(d pointstore.DeviceState) float64 { return float64(d.Polls) }},
	{"bridge_device_poll_errors_total", "Poll cycles that failed at the link.", "counter", func(d pointstore.DeviceState) float64 { return float64(d.PollErrors) }},
	{"bridge_device_poll_overruns_total", "Polls that took longer than their interval.", "counter", func(d pointstore.DeviceState) float64 { return float64(d.PollOverruns) }},
	{"bridge_device_poll_duration_seconds", "Duration of the last poll cycle.", "gauge", func(d pointstore.DeviceState) float64 { return d.LastPollTime.Seconds() }},
	{"bridge_device_link_up", "1 when the last poll reached the device.", "gauge", func(d pointstore.DeviceState) float64 {
		if d.Link == pointstore.LinkUp {
			return 1
		}
		return 0
	}},
	{"bridge_device_points", "Mapped points.", "gauge", func(d pointstore.DeviceState) float64 { return float64(len(d.Points)) }},
	{"bridge_device_points_not_good", "Points whose quality is not good.", "gauge", func(d pointstore.DeviceState) float64 {
		n := 0
		for _, p := range d.Points {
			if p.Quality != pointstore.Good {
				n++
			}
		}
		return float64(n)
	}},
	{"bridge_device_last_good_read_timestamp_seconds", "Unix time of the last poll with at least one good point (0 = never).", "gauge", func(d pointstore.DeviceState) float64 {
		if d.LastGoodRead == nil {
			return 0
		}
		return float64(d.LastGoodRead.UnixMilli()) / 1000
	}},
}

func (s *Server) metrics(w http.ResponseWriter, _ *http.Request) {
	devs := s.Store.Devices()
	sort.Slice(devs, func(i, j int) bool { return devs[i].Key < devs[j].Key })
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	var b strings.Builder
	for _, f := range families {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n", f.name, f.help, f.name, f.kind)
		for _, d := range devs {
			dev := strings.TrimPrefix(d.Key, d.Site+"/")
			fmt.Fprintf(&b, "%s{site=%s,device=%s} %s\n", f.name, label(d.Site), label(dev),
				strconv.FormatFloat(f.value(d), 'g', -1, 64))
		}
	}
	_, _ = w.Write([]byte(b.String()))
}

// label quotes a Prometheus label value (escapes \, " and newline).
func label(v string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(v) + `"`
}
