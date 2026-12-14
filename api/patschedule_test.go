package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A scheduled connect reaches Pat's /api/connect as the relay's POST, with
// the url it was given, on every Pat release.
func TestConnectThroughPatReachesPat(t *testing.T) {
	for _, rule := range patRules {
		t.Run(rule.name, func(t *testing.T) {
			p := newFakePatWith(t, rule)
			url := "telnet://N0CALL:CMSTelnet@cms.example:8772/wl2k"
			if err := ConnectThroughPat(context.Background(), p.srv.URL, url); err != nil {
				t.Fatal(err)
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.method != http.MethodPost {
				t.Errorf("Pat got %s, want POST", p.method)
			}
			if p.header.Get(relayHeader) == "" {
				t.Errorf("request lacks %s", relayHeader)
			}
			if p.connectURL != url {
				t.Fatalf("Pat got url %q, want %q", p.connectURL, url)
			}
		})
	}
}

func TestConnectThroughPatWithPatDown(t *testing.T) {
	p := newFakePat(t)
	addr := p.srv.URL
	p.srv.Close()
	err := ConnectThroughPat(context.Background(), addr, "x")
	if err == nil || !strings.Contains(err.Error(), addr) {
		t.Fatalf("error %v should name Pat's address %s", err, addr)
	}
}

// When Pat refuses the session, its answer comes back as an error.
func TestConnectThroughPatSessionFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Session failure", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	err := ConnectThroughPat(context.Background(), srv.URL, "x")
	if err == nil || !strings.Contains(err.Error(), "Session failure") {
		t.Fatalf("error %v should carry Pat's answer", err)
	}
}

func TestConnectThroughPatRejectsBadAddress(t *testing.T) {
	if err := ConnectThroughPat(context.Background(), "localhost:8080", "x"); err == nil {
		t.Fatal("an address with no scheme was accepted")
	}
}

// connect_via pointing back at a Phat: the Phat refuses the scheduled
// connect with the loop guard, and neither it nor the Pat behind it dials.
func TestConnectThroughPatRefusesALoop(t *testing.T) {
	p := newFakePat(t)
	h, _ := newTestHandler(t)
	r, _ := newPatRelay(p.srv.URL, h.wsHub)
	h.wsHub.relay = r
	phat := httptest.NewServer(h)
	t.Cleanup(phat.Close)

	err := ConnectThroughPat(context.Background(), phat.URL, "telnet://N0CALL@cms.example:8772/wl2k")
	if err == nil || !strings.Contains(err.Error(), "points back") {
		t.Fatalf("error %v, want the loop guard's refusal", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.connectURL != "" {
		t.Fatal("a looped scheduled connect reached Pat")
	}
}

// A Phat with connect_via empty still refuses, rather than dialing under
// the name Phat.
func TestConnectThroughPatAtAPhatWithoutRelay(t *testing.T) {
	h, _ := newTestHandler(t)
	phat := httptest.NewServer(h)
	t.Cleanup(phat.Close)

	if err := ConnectThroughPat(context.Background(), phat.URL, "telnet://N0CALL@cms.example:8772/wl2k"); err == nil {
		t.Fatal("a Phat ran a relayed connect")
	}
}
