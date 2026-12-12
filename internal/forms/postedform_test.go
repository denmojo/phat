package forms

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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
