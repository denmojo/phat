package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/la5nta/pat/internal/buildinfo"
	"github.com/la5nta/pat/internal/patapi"
)

func TestNewReleaseCheckWithNoPhatRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	old := patapi.ReleasesBaseURL
	patapi.ReleasesBaseURL = srv.URL
	defer func() { patapi.ReleasesBaseURL = old }()

	h, _ := newTestHandler(t)
	rec, body := do(t, h, "GET", "/api/new-release-check", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, body %s", rec.Code, body)
	}
}

func TestStatusReportsTheRunningVersion(t *testing.T) {
	h, _ := newTestHandler(t)
	rec, body := do(t, h, "GET", "/api/status", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, body)
	}
	var s struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(body, &s); err != nil {
		t.Fatal(err)
	}
	if s.Version != buildinfo.Version {
		t.Fatalf("version %q, want %q", s.Version, buildinfo.Version)
	}
}
