package health

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandlerAndCheck(t *testing.T) {
	for _, status := range []string{StatusOK, StatusDegraded} {
		srv := httptest.NewServer(Handler(func() Report {
			return Report{Component: "bridge", Status: status, Version: "test"}
		}))
		resp, err := http.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 || r.Status != status || r.Component != "bridge" {
			t.Fatalf("status %q: got HTTP %d body %+v", status, resp.StatusCode, r)
		}
		// Degraded must still pass the container healthcheck (design/15).
		if err := Check(context.Background(), srv.URL); err != nil {
			t.Fatalf("status %q: Check: %v", status, err)
		}
		srv.Close()
	}
}

func TestCheckFailsOnNon200AndNoServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	if err := Check(context.Background(), srv.URL); err == nil {
		t.Fatal("want error on 503")
	}
	if err := Check(context.Background(), "http://127.0.0.1:1/healthz"); err == nil {
		t.Fatal("want error when nothing listens")
	}
}

func TestLocalURL(t *testing.T) {
	cases := map[string]string{
		":8080":          "http://127.0.0.1:8080/healthz",
		"0.0.0.0:9000":   "http://127.0.0.1:9000/healthz",
		"127.0.0.1:8081": "http://127.0.0.1:8081/healthz",
		"[::]:8080":      "http://127.0.0.1:8080/healthz",
	}
	for in, want := range cases {
		if got := LocalURL(in); got != want {
			t.Errorf("LocalURL(%q) = %q, want %q", in, got, want)
		}
	}
}
