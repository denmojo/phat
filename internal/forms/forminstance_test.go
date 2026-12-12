package forms

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFormInstanceKey(t *testing.T) {
	t.Run("query parameter", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/api/form?forminstance=query-key", nil)
		if key := FormInstanceKey(r); key != "query-key" {
			t.Errorf("key = %q, want %q", key, "query-key")
		}
	})

	t.Run("missing", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/api/form", nil)
		if key := FormInstanceKey(r); key != "" {
			t.Errorf("key = %q, want empty string", key)
		}
	})
}

func TestPostFormDataHandlerAcceptsFormInstanceQuery(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("name", "value"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	m := newTestManager(t, dir)
	defer m.Close()
	oldNow := now
	now = time.Now
	defer func() { now = oldNow }()

	// Phat: /api/form takes a post only under a key Phat's page registered
	// through POST /api/forminstance, so the test registers this one.
	m.registerFormInstanceKey("query-key")
	req := httptest.NewRequest(http.MethodPost, "/api/form?template=template.txt&forminstance=query-key", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	m.PostFormDataHandler(dir)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if _, ok := m.GetPostedFormData("query-key"); !ok {
		t.Error("posted form data not stored under the forminstance query parameter")
	}
}

// Phat: GetFormTemplateHandler keeps its (w, r) signature (Pat's takes
// mboxRoot and returns the handler), so the test calls it directly.
func TestGetFormTemplateHandlerEmbedsFormInstanceKey(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")

	m := newTestManager(t, dir)
	defer m.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/forms?template=template.txt&forminstance=query-key", nil)
	rec := httptest.NewRecorder()
	m.GetFormTemplateHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "forminstance=query-key") {
		t.Errorf("served form action does not carry the form instance key:\n%s", rec.Body.String())
	}
}

// Phat: Pat serves its text-only template editor from /api/forms. Phat
// redirects to its own editor at /ui/template instead, which loads the
// template from /api/template and posts to /api/form with the same query.
// This replaces Pat's TestGetFormTemplateHandlerServesTextEditor: the key
// must survive the redirect, or the editor's post has no forminstance.
func TestGetFormTemplateHandlerRedirectsTextTemplateWithFormInstanceKey(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "template.txt"), []byte("Msg:\nHello\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := newTestManager(t, dir)
	defer m.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/forms?template=template.txt&in-reply-to=in%2FMID1&forminstance=query-key", nil)
	rec := httptest.NewRecorder()
	m.GetFormTemplateHandler(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusFound, rec.Body.String())
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if location.Path != "/ui/template" {
		t.Errorf("redirect path = %q, want /ui/template", location.Path)
	}
	q := location.Query()
	for key, want := range map[string]string{"template": "template.txt", "in-reply-to": "in/MID1", "forminstance": "query-key"} {
		if got := q.Get(key); got != want {
			t.Errorf("redirect query %s = %q, want %q", key, got, want)
		}
	}
}

func writeTestFormFiles(t *testing.T, dir, formFile string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, formFile), []byte(`<html><body><form method="post" action="http://{FormServer}:{FormPort}"></form></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "template.txt"), []byte("Form: "+formFile+"\nMsg:\nHello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newTestManager(t *testing.T, dir string) *Manager {
	t.Helper()
	return NewManager(Config{
		FormsPath:       dir,
		SequencePath:    filepath.Join(dir, "sequence.json"),
		MyCall:          "LA5NTA",
		AppVersion:      "test",
		LocatorProvider: mockLocatorProvider("JO29PJ"),
	})
}
