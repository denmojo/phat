package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestCheckHost(t *testing.T) {
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	bare, _, _ := strings.Cut(strings.ToUpper(hostname), ".")
	h := checkHost(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), []string{"Radio.Example", ""})

	for _, host := range []string{"192.0.2.1", "[2001:db8::1]", "LOCALHOST", hostname, bare, bare + ".LOCAL", "radio.example"} {
		for _, port := range []string{"", ":8181"} {
			r := httptest.NewRequest("GET", "/", nil)
			r.Host = host + port
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusNoContent {
				t.Errorf("Host %q: got %d, want 204", r.Host, w.Code)
			}
		}
	}

	for _, tc := range []struct{ host, header string }{
		{"evil.example", ""},
		{"", ""},
		{"localhost.evil.example", ""},
		{"evil.example:8081", "Upgrade"},
		{"evil.example", "X-Phat-Relay"},
		{"[localhost]:8081", ""},
		{"::1", ""},
		{"localhost:bad", ""},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = tc.host
		switch tc.header {
		case "Upgrade":
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Upgrade", "websocket")
		case "X-Phat-Relay":
			r.Header.Set("X-Phat-Relay", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "http_allowed_hosts") {
			t.Errorf("Host %q with %q: got %d %q, want 403 naming http_allowed_hosts", tc.host, tc.header, w.Code, w.Body)
		}
	}
}
