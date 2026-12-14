package cli

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakePat records the url of each connect it is asked to run.
type fakePat struct {
	srv  *httptest.Server
	mu   sync.Mutex
	urls []string
}

func newFakePat(t *testing.T) *fakePat {
	t.Helper()
	p := &fakePat{}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/connect" || r.Method != http.MethodPost {
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
			return
		}
		p.mu.Lock()
		p.urls = append(p.urls, r.FormValue("url"))
		p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"NumReceived":0}`))
	}))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *fakePat) got() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.urls...)
}

// direct stands in for execCmd and records what reached it.
type direct struct{ lines []string }

func (d *direct) exec(line string) { d.lines = append(d.lines, line) }

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev); log.SetFlags(flags) })
	return &buf
}

func TestScheduledConnectGoesThroughPat(t *testing.T) {
	p := newFakePat(t)
	var d direct
	runScheduled(context.Background(), p.srv.URL, nil, "connect telnet://N0CALL@cms.example:8772/wl2k", d.exec)
	if len(d.lines) != 0 {
		t.Fatalf("Phat ran %q itself", d.lines)
	}
	if got := p.got(); len(got) != 1 || got[0] != "telnet://N0CALL@cms.example:8772/wl2k" {
		t.Fatalf("Pat got %q", got)
	}
}

// A Phat alias reaches Pat as the URL it stands for, {mycall} left for Pat
// to fill, the same as when the page relays a connect.
func TestScheduledConnectResolvesAPhatAlias(t *testing.T) {
	p := newFakePat(t)
	var d direct
	aliases := map[string]string{"hourly": "eoc", "eoc": "ardop:///{mycall}@EOC-1?freq=7102.2"}
	runScheduled(context.Background(), p.srv.URL, aliases, "connect hourly", d.exec)
	if got := p.got(); len(got) != 1 || got[0] != "ardop:///{mycall}@EOC-1?freq=7102.2" || len(d.lines) != 0 {
		t.Fatalf("Pat got %q, Phat ran %q", got, d.lines)
	}
}

// An alias that names itself stops rather than spinning the scheduler.
func TestScheduledConnectSurvivesAnAliasLoop(t *testing.T) {
	p := newFakePat(t)
	var d direct
	runScheduled(context.Background(), p.srv.URL, map[string]string{"a": "b", "b": "a"}, "connect a", d.exec)
	if got := p.got(); len(got) != 1 {
		t.Fatalf("Pat got %q", got)
	}
}

func TestScheduledConnectWithoutConnectViaDialsDirectly(t *testing.T) {
	var d direct
	runScheduled(context.Background(), "", map[string]string{"telnet": "telnet://x"}, "connect telnet", d.exec)
	if len(d.lines) != 1 || d.lines[0] != "connect telnet" {
		t.Fatalf("direct got %q", d.lines)
	}
}

func TestScheduledConnectWithPatDownDoesNotFallBack(t *testing.T) {
	buf := captureLog(t)
	p := newFakePat(t)
	addr := p.srv.URL
	p.srv.Close()
	var d direct
	runScheduled(context.Background(), addr, nil, "connect telnet", d.exec)
	if len(d.lines) != 0 {
		t.Fatalf("fell back to a direct dial: %q", d.lines)
	}
	out := buf.String()
	if !strings.Contains(out, "Pat isn't reachable at "+addr) || !strings.Contains(out, "did not run") {
		t.Fatalf("log %q should say the job did not run and name Pat's address", out)
	}
}

func TestScheduledCommandsOtherThanConnectRunAsBefore(t *testing.T) {
	p := newFakePat(t)
	for _, line := range []string{"listen telnet", "unlisten telnet", "qtc", "heard", "freq ardop:7102.2", "connect"} {
		var d direct
		runScheduled(context.Background(), p.srv.URL, nil, line, d.exec)
		if len(d.lines) != 1 || d.lines[0] != line {
			t.Errorf("%q: direct got %q", line, d.lines)
		}
	}
	if got := p.got(); len(got) != 0 {
		t.Fatalf("Pat got %q", got)
	}
}
