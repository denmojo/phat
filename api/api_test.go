package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
)

func newTestCrossOriginProtection() *http.CrossOriginProtection {
	protection := http.NewCrossOriginProtection()
	protection.AddInsecureBypassPattern("/api/form")
	return protection
}

func TestCrossOriginProtection(t *testing.T) {
	handler := newTestCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	tests := []struct {
		name         string
		method       string
		path         string
		secFetchSite string
		origin       string
		wantStatus   int
	}{
		{"same-origin POST", http.MethodPost, "/api/mailbox/out", "same-origin", "", http.StatusNoContent},
		{"cross-site POST", http.MethodPost, "/api/mailbox/out", "cross-site", "", http.StatusForbidden},
		{"same-site POST", http.MethodPost, "/api/mailbox/out", "same-site", "", http.StatusForbidden},
		{"null origin POST", http.MethodPost, "/api/mailbox/out", "", "null", http.StatusForbidden},
		{"sandboxed form POST", http.MethodPost, "/api/form", "cross-site", "null", http.StatusNoContent},
		{"headerless POST", http.MethodPost, "/api/mailbox/out", "", "", http.StatusNoContent},
		{"cross-site GET", http.MethodGet, "/api/connect", "cross-site", "", http.StatusNoContent},
		{"cross-site PUT", http.MethodPut, "/api/config", "cross-site", "", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Host = "example.com"
			if tt.secFetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tt.secFetchSite)
			}
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestCrossOriginProtectionWrapsRouterBeforeRoutes(t *testing.T) {
	router := mux.NewRouter()
	handler := newTestCrossOriginProtection().Handler(router)
	router.HandleFunc("/test", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestSandboxHandlerCSP(t *testing.T) {
	rec := httptest.NewRecorder()
	sandboxHandler(func(http.ResponseWriter, *http.Request) {})(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "allow-downloads") {
		t.Errorf("Content-Security-Policy %q does not allow downloads", csp)
	}
	if strings.Contains(csp, "allow-same-origin") {
		t.Errorf("Content-Security-Policy %q must not allow same-origin", csp)
	}
	// Phat: a form's URL carries its form instance key.
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q, want no-referrer", got)
	}
}

// Phat: Pat tests the middleware alone (above). This runs the same
// rule through NewHandler, so it also covers Phat-only routes and shows
// the production router is the one wrapped.
func TestNewHandlerRefusesCrossOriginWrites(t *testing.T) {
	h, _ := newTestHandler(t)
	tests := []struct {
		name, path, secFetchSite, origin string
		body                             any
		forbidden                        bool
	}{
		{"cross-site post to the outbox", "/api/mailbox/out", "cross-site", "", nil, true},
		{"cross-site bulk delete", "/api/messages/delete", "cross-site", "", map[string]any{"mids": []string{}}, true},
		{"null-origin bulk delete", "/api/messages/delete", "", "null", map[string]any{"mids": []string{}}, true},
		{"same-origin post to the outbox", "/api/mailbox/out", "same-origin", "", nil, false},
		{"same-origin bulk delete", "/api/messages/delete", "same-origin", "", map[string]any{"mids": []string{}}, false},
		// No template, so the form handler answers 400 before it reads
		// anything; what matters is that it was reached.
		{"sandboxed form post", "/api/form", "cross-site", "null", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var rd io.Reader
			if tt.body != nil {
				b, _ := json.Marshal(tt.body)
				rd = bytes.NewReader(b)
			}
			req := httptest.NewRequest(http.MethodPost, tt.path, rd)
			req.Header.Set("Content-Type", "application/json")
			if tt.secFetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tt.secFetchSite)
			}
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if got := rec.Code == http.StatusForbidden; got != tt.forbidden {
				t.Errorf("status = %d, forbidden = %v, want forbidden = %v; body: %s", rec.Code, got, tt.forbidden, rec.Body.String())
			}
		})
	}
}

// Phat: Pat v1.1.0 makes these two routes POST-only. Phat keeps GET for
// 0.1.9 (Dennis's ruling, 2026-12-12), so both methods must reach the
// handlers. With no url and no session each answers as it always has.
func TestConnectAndDisconnectTakeGETAndPOST(t *testing.T) {
	h, _ := newTestHandler(t)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			rec, body := do(t, h, method, "/api/connect?url=", nil)
			if rec.Code != http.StatusInternalServerError || strings.TrimSpace(string(body)) != "Session failure" {
				t.Errorf("connect: %d %q, want the handler's 500 Session failure", rec.Code, body)
			}
			rec, body = do(t, h, method, "/api/disconnect?dirty=false", nil)
			if rec.Code != http.StatusBadRequest || strings.TrimSpace(string(body)) != "{}" {
				t.Errorf("disconnect: %d %q, want the handler's 400 {}", rec.Code, body)
			}
		})
	}
}

// Phat: Pat dropped its Access-Control-Allow-Origin assertion with the
// header. This holds the header gone, so a sandboxed form or attachment
// cannot read API responses through fetch or XHR.
func TestSandboxHandlerSetsNoAccessControlAllowOrigin(t *testing.T) {
	rec := httptest.NewRecorder()
	sandboxHandler(func(http.ResponseWriter, *http.Request) {})(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got, ok := rec.Header()["Access-Control-Allow-Origin"]; ok {
		t.Errorf("Access-Control-Allow-Origin = %q, want none", got)
	}
}

// Phat: connect and disconnect keep GET (Dennis, 2026-12-12), but a
// request of any method the browser marks as coming from another origin is
// refused, by the rule a POST meets. Dennis: "I like your middle path recommendation. Do it".
func TestConnectAndDisconnectRefuseCrossOriginRequests(t *testing.T) {
	h, _ := newTestHandler(t)
	tests := []struct {
		name, method, secFetchSite, origin string
		refused                            bool
	}{
		{"no browser headers (curl, script, relaying Phat)", http.MethodGet, "", "", false},
		{"typed or bookmarked (Sec-Fetch-Site: none)", http.MethodGet, "none", "", false},
		{"Phat's page", http.MethodGet, "same-origin", "", false},
		{"another site", http.MethodGet, "cross-site", "", true},
		{"a sibling site", http.MethodGet, "same-site", "", true},
		{"older browser, foreign Origin", http.MethodGet, "", "http://evil.example", true},
		{"older browser, matching Origin", http.MethodGet, "", "http://example.com", false},
		{"sandboxed form (Origin: null)", http.MethodGet, "", "null", true},
		{"HEAD from another site", http.MethodHead, "cross-site", "", true},
		// A browser sends OPTIONS, with the query, as a CORS preflight.
		{"preflight from another site", http.MethodOptions, "cross-site", "https://evil.example", true},
		{"preflight from an older browser, foreign Origin", http.MethodOptions, "", "https://evil.example", true},
		{"OPTIONS with no browser headers", http.MethodOptions, "", "", false},
		{"PUT from another site", http.MethodPut, "cross-site", "", true},
		{"DELETE from another site", http.MethodDelete, "cross-site", "", true},
		{"POST from another site", http.MethodPost, "cross-site", "", true},
		{"POST with no browser headers", http.MethodPost, "", "", false},
		{"POST from Phat's page", http.MethodPost, "same-origin", "", false},
	}
	for _, path := range []string{"/api/connect?url=", "/api/disconnect?dirty=false"} {
		for _, tt := range tests {
			t.Run(path+" "+tt.name, func(t *testing.T) {
				req := httptest.NewRequest(tt.method, path, nil)
				if tt.secFetchSite != "" {
					req.Header.Set("Sec-Fetch-Site", tt.secFetchSite)
				}
				if tt.origin != "" {
					req.Header.Set("Origin", tt.origin)
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				// The handlers answer 500 (connect, no url) and 400
				// (disconnect, no session) when they run.
				if got := rec.Code == http.StatusForbidden; got != tt.refused {
					t.Errorf("status %d, refused = %v, want %v", rec.Code, got, tt.refused)
				}
				if !tt.refused && rec.Code != http.StatusInternalServerError && rec.Code != http.StatusBadRequest {
					t.Errorf("status %d, want the handler's answer", rec.Code)
				}
			})
		}
	}
}
