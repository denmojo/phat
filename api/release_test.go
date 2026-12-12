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

func TestNewReleaseCheckPassesTheNoticeThrough(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"## Before you upgrade\n- Reopen open forms.\n## Changes\n- More.", "- Reopen open forms."},
		{"## Changes\n- More.", ""},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]string{"tag_name": "v999.0.0", "html_url": "https://example.invalid/r", "body": tc.body})
		}))
		old := patapi.ReleasesBaseURL
		patapi.ReleasesBaseURL = srv.URL

		h, _ := newTestHandler(t)
		rec, body := do(t, h, "GET", "/api/new-release-check", nil)
		patapi.ReleasesBaseURL = old
		srv.Close()
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d, body %s", rec.Code, body)
		}
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if got["version"] != "999.0.0" {
			t.Errorf("version = %v", got["version"])
		}
		n, present := got["notice"]
		if tc.want == "" && present {
			t.Errorf("notice present with no section: %v", n)
		}
		if tc.want != "" && n != tc.want {
			t.Errorf("notice = %v, want %q", n, tc.want)
		}
	}
}
