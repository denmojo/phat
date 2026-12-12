package forms

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Phat: POST /api/form is exempt from the cross-origin check and takes its
// key from the URL, so a web page can post under keys it picks. These hold
// what one such page can make Phat keep.

func postTestForm(t *testing.T, m *Manager, dir, key, value string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("name", value); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/form?template=template.txt&forminstance="+key, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	m.PostFormDataHandler(dir)(rec, req)
	return rec
}

func TestPostedFormDataKeepsAtMostMaxEntries(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")
	m := newTestManager(t, dir)
	defer m.Close()
	oldNow := now
	defer func() { now = oldNow }()
	start := time.Now()

	n := maxPostedForms + 3
	for i := 0; i < n; i++ {
		// Distinct submission times, oldest first.
		now = func() time.Time { return start.Add(time.Duration(i) * time.Second) }
		if rec := postTestForm(t, m, dir, fmt.Sprintf("k%d", i), "v"); rec.Code != http.StatusOK {
			t.Fatalf("post %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}

	m.postedFormData.mu.RLock()
	held := len(m.postedFormData.m)
	m.postedFormData.mu.RUnlock()
	if held != maxPostedForms {
		t.Errorf("holding %d posted forms, want %d", held, maxPostedForms)
	}
	for i := 0; i < n; i++ {
		_, ok := m.GetPostedFormData(fmt.Sprintf("k%d", i))
		if want := i >= n-maxPostedForms; ok != want {
			t.Errorf("k%d held = %v, want %v", i, ok, want)
		}
	}
}

// Posting again under a held key replaces it and drops nothing else.
func TestPostedFormDataRepostKeepsTheOthers(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")
	m := newTestManager(t, dir)
	defer m.Close()
	oldNow := now
	now = time.Now
	defer func() { now = oldNow }()

	for i := 0; i < maxPostedForms; i++ {
		postTestForm(t, m, dir, fmt.Sprintf("k%d", i), "v")
	}
	if rec := postTestForm(t, m, dir, "k0", "again"); rec.Code != http.StatusOK {
		t.Fatalf("repost: %d %s", rec.Code, rec.Body.String())
	}
	for i := 0; i < maxPostedForms; i++ {
		if _, ok := m.GetPostedFormData(fmt.Sprintf("k%d", i)); !ok {
			t.Errorf("k%d dropped by a repost of k0", i)
		}
	}
}

func TestPostFormDataHandlerRefusesOversizedBody(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")
	m := newTestManager(t, dir)
	defer m.Close()

	rec := postTestForm(t, m, dir, "big", strings.Repeat("A", maxPostedFormBytes+1))
	if rec.Code == http.StatusOK {
		t.Fatalf("a body over %d bytes was accepted", maxPostedFormBytes)
	}
	if _, ok := m.GetPostedFormData("big"); ok {
		t.Error("an oversized post was stored")
	}
}

// The form just posted is the one its composer is about to collect, so it
// is never the one dropped, even when the clock has gone back.
func TestPostedFormDataKeepsTheNewestPost(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")
	m := newTestManager(t, dir)
	defer m.Close()
	oldNow := now
	defer func() { now = oldNow }()
	start := time.Now()

	now = func() time.Time { return start }
	for i := 0; i < maxPostedForms; i++ {
		postTestForm(t, m, dir, fmt.Sprintf("k%d", i), "v")
	}
	now = func() time.Time { return start.Add(-time.Hour) }
	if rec := postTestForm(t, m, dir, "newest", "v"); rec.Code != http.StatusOK {
		t.Fatalf("post: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := m.GetPostedFormData("newest"); !ok {
		t.Error("the form just posted was dropped")
	}
}

// writeViewerForm writes a template that, like the standard Winlink forms,
// has a display form, so a post builds an XML attachment as well as the
// body, and uses the posted value in the body.
func writeViewerForm(t *testing.T, dir string) {
	t.Helper()
	for name, content := range map[string]string{
		"form.html":    `<html><body><form method="post" action="http://{FormServer}:{FormPort}"></form></body></html>`,
		"view.html":    `<html><body>{var name}</body></html>`,
		"template.txt": "Form: form.html,view.html\nMsg: <var name>\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func heldBytes(m *Manager) (n, total int) {
	m.postedFormData.mu.RLock()
	defer m.postedFormData.mu.RUnlock()
	for k, v := range m.postedFormData.m {
		total += postedFormSize(k, v)
	}
	return len(m.postedFormData.m), total
}

// A body under the limit can still build a far larger message: the value
// is copied into the body and, XML-escaped, into the attachment, where
// each '"' takes five bytes. Such a post is refused and nothing is kept.
func TestPostFormDataHandlerRefusesAMessageThatGrowsPastTheLimit(t *testing.T) {
	dir := t.TempDir()
	writeViewerForm(t, dir)
	m := newTestManager(t, dir)
	defer m.Close()
	oldNow := now
	now = time.Now
	defer func() { now = oldNow }()

	value := strings.Repeat(`"`, 900_000) // body well under maxPostedFormBytes
	rec := postTestForm(t, m, dir, "quotes", value)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d, want 413; body: %.200s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "shorten the form's text") {
		t.Errorf("error %q does not say what to do", rec.Body.String())
	}
	if n, _ := heldBytes(m); n != 0 {
		t.Errorf("holding %d posted forms, want none", n)
	}
}

// However the posts are shaped, what /api/form holds stays under the
// stated bound: maxPostedForms entries of at most maxPostedFormStoredBytes.
func TestPostedFormDataHoldsAtMostTheStatedBytes(t *testing.T) {
	dir := t.TempDir()
	writeViewerForm(t, dir)
	m := newTestManager(t, dir)
	defer m.Close()
	oldNow := now
	now = time.Now
	defer func() { now = oldNow }()

	// Each of these builds to about 3.6 MB: just under the per-entry limit.
	value := strings.Repeat(`"`, 600_000)
	for i := 0; i < maxPostedForms+4; i++ {
		if rec := postTestForm(t, m, dir, fmt.Sprintf("k%d", i), value); rec.Code != http.StatusOK {
			t.Fatalf("post %d: %d %.200s", i, rec.Code, rec.Body.String())
		}
	}
	n, total := heldBytes(m)
	if n != maxPostedForms {
		t.Errorf("holding %d posted forms, want %d", n, maxPostedForms)
	}
	if limit := maxPostedForms * maxPostedFormStoredBytes; total > limit {
		t.Errorf("holding %d bytes, over the bound of %d", total, limit)
	}
	if total < maxPostedForms*3_000_000 {
		t.Errorf("holding only %d bytes; the test no longer exercises the expansion", total)
	}
}

// The security review's reproduction: posts of 10 MB of '"' through a
// form with a display form held about 57 MB each. Now none is kept, and a
// post that size is refused before it is built.
func TestPostedFormDataRefusesTenMegabytesOfQuotes(t *testing.T) {
	dir := t.TempDir()
	writeViewerForm(t, dir)
	m := newTestManager(t, dir)
	defer m.Close()

	value := strings.Repeat(`"`, 10_000_000)
	for i := 0; i < 2; i++ {
		rec := postTestForm(t, m, dir, fmt.Sprintf("e%d", i), value)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("post %d: status %d, want 400 from the body limit", i, rec.Code)
		}
	}
	if n, total := heldBytes(m); n != 0 {
		t.Errorf("holding %d posted forms (%d bytes), want none", n, total)
	}
}
