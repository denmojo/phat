package forms

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// longNames returns n distinct names of about size bytes each, the shape
// of a post or received form that tries to make the replacer costly.
func longNames(n, size int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("v%05d%s", i, strings.Repeat("n", size-6))
	}
	return names
}

// allocated reports the bytes f allocates.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// The replacer's pattern does not grow with the names it is given: 990
// names of 950 bytes (0.94 MB) cost little more than the names themselves.
// A pattern built from the names allocated about 257 MB.
func TestReplacerCostDoesNotGrowWithNames(t *testing.T) {
	fields := map[string]string{}
	for _, n := range longNames(990, 950) {
		fields[n] = "x"
	}
	line := "Msg: <var " + longNames(1, 950)[0] + "> and <var unknown>"
	var out string
	if got := allocated(func() { out = variableReplacer("<", ">", fields)(line) }); got > 16<<20 {
		t.Errorf("replacer allocated %d MB, want under 16 MB", got>>20)
	}
	if out != "Msg: x and <var unknown>" {
		t.Errorf("got %q", out)
	}
}

// A form post with many long field names stays cheap to build.
func TestPostedFormWithManyLongNamesStaysCheap(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "Msg: From <var MsgSender>\n")
	m := newTestManager(t, dir)
	defer m.Close()
	oldNow := now
	now = time.Now
	defer func() { now = oldNow }()

	// 880 names of 950 bytes: as many as fit under the 1 MB body limit
	// with their multipart framing.
	fields := map[string]string{}
	for _, n := range longNames(880, 950) {
		fields[n] = "x"
	}
	var rec *httptest.ResponseRecorder
	got := allocated(func() { rec = postFields(t, m, dir, "names", fields) })
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %.200s", rec.Code, rec.Body.String())
	}
	if got > 48<<20 {
		t.Errorf("a post of 880 long names allocated %d MB, want under 48 MB", got>>20)
	}
}

// RenderForm fills a received form's display form from the variables in
// its XML, which the sender chose. It goes through the same fixed pattern.
func TestRenderFormWithManyLongVariableNamesStaysCheap(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")
	if err := os.WriteFile(filepath.Join(dir, "view.html"), []byte(`<html><body>{var v00000`+strings.Repeat("n", 944)+`}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newTestManager(t, dir)
	defer m.Close()

	var xml bytes.Buffer
	xml.WriteString(`<RMS_Express_Form><form_parameters><display_form>view.html</display_form></form_parameters><variables>`)
	for _, n := range longNames(990, 950) {
		fmt.Fprintf(&xml, "<%s>x</%s>", n, n)
	}
	xml.WriteString(`</variables></RMS_Express_Form>`)

	var out string
	var err error
	got := allocated(func() { out, err = m.RenderForm(xml.Bytes(), nil, "", "") })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<body>x</body>") {
		t.Errorf("variable not filled in: %.300s", out)
	}
	if got > 48<<20 {
		t.Errorf("rendering allocated %d MB, want under 48 MB", got>>20)
	}
}
