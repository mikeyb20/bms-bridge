package statusapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/contract"
	"github.com/mikeyb20/bms-bridge/internal/pointstore"
)

func strp(s string) *string { return &s }

func fixture(nPoints int) *Server {
	st := pointstore.New()
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	ahu := pointstore.DeviceState{
		Key: "site-001/ahu-1", Site: "site-001", Family: "ahu", AccessTier: "gateway",
		EndpointID: "ahu-1", Timezone: "America/Toronto", Link: pointstore.LinkUp, LastGoodRead: &now,
		Polls: 7, PollOverruns: 1, LastPollTime: 12 * time.Millisecond,
		Points: []pointstore.PointValue{
			{ID: "sat", Value: 21.5, Units: "degC", Quality: pointstore.Good, UpdatedAt: now},
			{ID: "occ_mode", Value: float64(1), Text: strp("occupied"), Quality: pointstore.Good, UpdatedAt: now},
			{ID: "freeze_stat", Value: false, Quality: pointstore.Good, UpdatedAt: now},
		},
	}
	st.Register(ahu)
	big := pointstore.DeviceState{Key: "site-002/big-1", Site: "site-002", Family: "elevator", AccessTier: "gateway", EndpointID: "gw", Link: pointstore.LinkConnecting}
	for i := range nPoints {
		big.Points = append(big.Points, pointstore.PointValue{ID: fmt.Sprintf("p%04d", i), Quality: pointstore.Stale, Subsystem: "drive"})
	}
	st.Register(big)
	return &Server{BridgeID: "bridge-test", BootID: NewBootID(), ConfigHash: "abc", Store: st, Token: "s3cret"}
}

func serve(s *Server, path, remote, auth string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	s.Routes(mux)
	req := httptest.NewRequest("GET", path, nil)
	req.RemoteAddr = remote
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

const local = "127.0.0.1:50000"

func mustValid(t *testing.T, sch *contract.Schema, body []byte) {
	t.Helper()
	v, err := sch.ValidateJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) > 0 {
		t.Fatalf("response violates contracts/bridge-status.openapi.yaml: %+v\nbody: %s", v, body)
	}
}

func TestStatusMatchesContract(t *testing.T) {
	rec := serve(fixture(3), "/status", local, "")
	if rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	mustValid(t, contract.StatusAPI("/status", "get", "200"), rec.Body.Bytes())
	var body statusBody
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Sites) != 2 || body.Sites[0].Devices[0].Mode == nil || *body.Sites[0].Devices[0].Mode != "occupied" {
		t.Fatalf("%s", rec.Body)
	}
}

func TestDeviceMatchesContractWithEncodedSlash(t *testing.T) {
	for _, path := range []string{"/status/devices/site-001%2Fahu-1", "/status/devices/site-001/ahu-1"} {
		rec := serve(fixture(3), path, local, "")
		if rec.Code != 200 {
			t.Fatal(path, rec.Code, rec.Body)
		}
		mustValid(t, contract.StatusAPI("/status/devices/{id}", "get", "200"), rec.Body.Bytes())
		if !strings.Contains(rec.Body.String(), `"id":"sat","value":21.5`) || !strings.Contains(rec.Body.String(), `"quality":"good"`) {
			t.Fatalf("%s: %s", path, rec.Body)
		}
	}
}

// A contract check that can't fail proves nothing: break a response on
// purpose and make sure the validator notices.
func TestContractCheckCatchesBadBody(t *testing.T) {
	sch := contract.StatusAPI("/status/devices/{id}", "get", "200")
	bad := `{"device":{"id":"x","family":"chiller","access_tier":"gateway","link":"up","quality":"good","active_alarms":0},"points":[{"id":"sat","value":1,"quality":"good","updated_at":"yesterday"}]}`
	v, err := sch.ValidateJSON([]byte(bad))
	if err != nil || len(v) < 2 {
		t.Fatalf("want family and updated_at violations, got %+v %v", v, err)
	}
}

func TestUnknownDevice404(t *testing.T) {
	if rec := serve(fixture(3), "/status/devices/site-001%2Fnope", local, ""); rec.Code != 404 {
		t.Fatal(rec.Code)
	}
}

// AC-09: >500 points come back in pages of at most 500 with a token, and
// walking the tokens returns every point exactly once, in order.
func TestAC09Pagination(t *testing.T) {
	s := fixture(1203)
	sch := contract.StatusAPI("/status/devices/{id}", "get", "200")
	var got []string
	tok, pages := "", 0
	for {
		path := "/status/devices/site-002%2Fbig-1?page_size=500"
		if tok != "" {
			path += "&page_token=" + tok
		}
		rec := serve(s, path, local, "")
		if rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
		mustValid(t, sch, rec.Body.Bytes())
		var body deviceBody
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if len(body.Points) > 500 {
			t.Fatalf("page of %d", len(body.Points))
		}
		for _, p := range body.Points {
			got = append(got, p.ID)
		}
		pages++
		if body.NextPageToken == nil {
			break
		}
		tok = *body.NextPageToken
	}
	if pages != 3 || len(got) != 1203 || got[0] != "p0000" || got[1202] != "p1202" {
		t.Fatalf("pages %d, points %d", pages, len(got))
	}

	// Default page size is 200 and always carries a token when more remain.
	rec := serve(s, "/status/devices/site-002%2Fbig-1", local, "")
	var body deviceBody
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Points) != DefaultPageSize || body.NextPageToken == nil {
		t.Fatalf("default page: %d points, token %v", len(body.Points), body.NextPageToken)
	}
	for _, bad := range []string{"page_size=501", "page_size=0", "page_size=x", "page_token=zzz", "page_token=" + encodeToken(5000)} {
		if rec := serve(s, "/status/devices/site-002%2Fbig-1?"+bad, local, ""); rec.Code != 400 {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
}

// AC-08: every metric series is labelled {site, device} and nothing else.
func TestAC08MetricsLabels(t *testing.T) {
	rec := serve(fixture(10), "/metrics", local, "")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Fatal(rec.Code, rec.Header())
	}
	series := regexp.MustCompile(`^([a-z_]+)\{([^}]*)\} (\S+)$`)
	labels := regexp.MustCompile(`([a-z_]+)="`)
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(rec.Body.String()), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		m := series.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("unparsable series line %q", line)
		}
		var names []string
		for _, l := range labels.FindAllStringSubmatch(m[2], -1) {
			names = append(names, l[1])
		}
		if strings.Join(names, ",") != "site,device" {
			t.Fatalf("series %q has labels %v, want exactly site,device", line, names)
		}
		n++
	}
	if n != 2*len(families) || strings.Contains(rec.Body.String(), "point=") {
		t.Fatalf("%d series\n%s", n, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `bridge_device_poll_overruns_total{site="site-001",device="ahu-1"} 1`) {
		t.Fatalf("%s", rec.Body)
	}
}

func TestRemoteNeedsToken(t *testing.T) {
	s := fixture(1)
	for _, path := range []string{"/status", "/status/devices/site-001%2Fahu-1", "/metrics"} {
		if rec := serve(s, path, "10.0.0.5:4000", ""); rec.Code != 401 {
			t.Errorf("%s remote no token: %d", path, rec.Code)
		}
		if rec := serve(s, path, "10.0.0.5:4000", "Bearer wrong"); rec.Code != 401 {
			t.Errorf("%s remote wrong token: %d", path, rec.Code)
		}
		if rec := serve(s, path, "10.0.0.5:4000", "Bearer s3cret"); rec.Code != 200 {
			t.Errorf("%s remote with token: %d", path, rec.Code)
		}
		if rec := serve(s, path, "[::1]:4000", ""); rec.Code != 200 {
			t.Errorf("%s ipv6 loopback: %d", path, rec.Code)
		}
	}
	s.Token = ""
	if rec := serve(s, "/status", "10.0.0.5:4000", "Bearer "); rec.Code != 401 {
		t.Errorf("empty configured token must refuse remote callers: %d", rec.Code)
	}
}

func TestBootIDIsUUIDv4(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	a, b := NewBootID(), NewBootID()
	if !re.MatchString(a) || a == b {
		t.Fatal(a, b)
	}
}
