package forms

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Def: lines define variables as a template runs. Each used to probe the
// internet (and dial gpsd) again; a build probes once.
func TestDefLinesProbeTheInternetOnce(t *testing.T) {
	var probes atomic.Int32
	old := isInternetAvailable
	isInternetAvailable = func() bool { probes.Add(1); return false }
	defer func() { isInternetAvailable = old }()

	dir := t.TempDir()
	writeTemplate(t, dir, "Def: a=1\nDef: b=2\nDef: c=3\nDef: d=4\nDef: e=5\nMsg: <var a><var e> <InternetAvailable>\n")
	m := newTestManager(t, dir)
	defer m.Close()
	oldNow := now
	now = time.Now
	defer func() { now = oldNow }()

	if rec := postFields(t, m, dir, "defs", map[string]string{"x": "y"}); rec.Code != http.StatusOK {
		t.Fatalf("status %d %.200s", rec.Code, rec.Body.String())
	}
	if n := probes.Load(); n != 1 {
		t.Errorf("probed the internet %d times for one build, want 1", n)
	}
	msg, _ := m.GetPostedFormData("defs")
	if !strings.Contains(msg.Body, "15 NO") {
		t.Errorf("body %q, want the Def values and the tag", msg.Body)
	}
}

// Seqinc and Seqset change the sequence number, so the tags are worked
// out again and <SeqNum> follows; each costs one more probe.
func TestSequenceLinesRefreshTheTags(t *testing.T) {
	var probes atomic.Int32
	old := isInternetAvailable
	isInternetAvailable = func() bool { probes.Add(1); return false }
	defer func() { isInternetAvailable = old }()

	dir := t.TempDir()
	writeTemplate(t, dir, "Def: a=<SeqNum>\nSeqinc: 2\nDef: b=<SeqNum>\nSeqset: 40\nDef: c=<SeqNum>\nSeqinc:\nMsg: <var a>,<var b>,<var c>,<SeqNum>\n")
	m := newTestManager(t, dir)
	defer m.Close()
	m.config.SequenceFormat = "%d"
	oldNow := now
	now = time.Now
	defer func() { now = oldNow }()

	if rec := postFields(t, m, dir, "seq", map[string]string{"x": "y"}); rec.Code != http.StatusOK {
		t.Fatalf("status %d %.200s", rec.Code, rec.Body.String())
	}
	msg, _ := m.GetPostedFormData("seq")
	if !strings.Contains(msg.Body, "0,2,40,41") {
		t.Errorf("body %q, want the sequence numbers 0,2,40,41", msg.Body)
	}
	if n := probes.Load(); n != 4 {
		t.Errorf("probed the internet %d times, want 4 (one at the start, one per sequence line)", n)
	}
}
