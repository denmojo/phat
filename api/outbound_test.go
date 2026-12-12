package api

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/la5nta/wl2k-go/mailbox"
)

// Posting a message reports its size in kB; a message under 1 kB must not
// read as 0.00 kB.
func TestPostOutboundReportsSize(t *testing.T) {
	h, _ := newTestHandler(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range map[string]string{"to": "EOC-1", "subject": "Size check", "body": "Short body.", "date": "2026-09-30T22:00:00Z"} {
		_ = mw.WriteField(k, v)
	}
	mw.Close()
	req := httptest.NewRequest("POST", "/api/mailbox/out", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	m := regexp.MustCompile(`^Message posted \((\d+\.\d\d) kB\)$`).FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("response %q", rec.Body.String())
	}
	if kb, _ := strconv.ParseFloat(m[1], 64); kb <= 0 {
		t.Fatalf("size reads %s kB", m[1])
	}
}

// The composer sends the forminstance key in its form data, and the server
// attaches the files of the form posted under that key. The key is not a
// cookie: a form runs in a sandbox, so its post is cross-site and the
// browser stops sending a SameSite=Lax cookie after a couple of minutes.
func TestPostOutboundAttachesTheFormNamedByForminstance(t *testing.T) {
	h, dir := newTestHandler(t)
	forms := h.Options().FormsPath
	for name, content := range map[string]string{
		"form.html":    `<html><body><form method="post" action="http://{FormServer}:{FormPort}"></form></body></html>`,
		"template.txt": "Form: form.html\nMsg:\nHello\n",
	} {
		if err := os.WriteFile(filepath.Join(forms, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Phat's page registers a key, then the sandboxed form posts its data,
	// cross-site, with the key in the URL.
	k1 := registerKey(t, h)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	// A form may attach text of its own; it reaches the message only
	// through the key.
	_ = mw.WriteField("attached_text", "Shelter has two cots left.")
	_ = mw.WriteField("attached_file", "shelter.txt")
	mw.Close()
	req := httptest.NewRequest("POST", "/api/form?template=template.txt&forminstance="+k1, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "null")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("form post: %d %s", rec.Code, rec.Body.String())
	}

	fields := map[string]string{"to": "EOC-1", "subject": "Form", "body": "Hello", "date": "2026-09-30T22:00:00Z"}

	// A key nothing was posted under is refused, and nothing is queued.
	fields["forminstance"] = "not-posted"
	if rec := postForm(t, h, "/api/mailbox/out", fields, nil); rec.Code != 400 {
		t.Fatalf("unknown key: %d %s, want 400", rec.Code, rec.Body.String())
	}
	if out, _ := os.ReadDir(filepath.Join(dir, "out")); len(out) != 0 {
		t.Fatalf("an unknown key still queued %d message(s)", len(out))
	}

	fields["forminstance"] = k1
	if rec := postForm(t, h, "/api/mailbox/out", fields, nil); rec.Code != 201 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body.String())
	}
	out, _ := os.ReadDir(filepath.Join(dir, "out"))
	if len(out) != 1 {
		t.Fatalf("outbox holds %d messages, want 1", len(out))
	}
	msg, err := mailbox.OpenMessage(filepath.Join(dir, "out", out[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range msg.Files() {
		names = append(names, f.Name())
	}
	if len(names) != 1 || names[0] != "shelter.txt" {
		t.Errorf("queued message carries %v, want the form's shelter.txt", names)
	}

	// The send released the key: the form can no longer post under it.
	if rec := postSandboxedForm(t, h, k1); rec.Code != 403 {
		t.Errorf("post under a sent key: %d %s, want 403", rec.Code, rec.Body.String())
	}
}

// A failed attachment stops the send: the message is refused and nothing
// is queued (Pat v1.1.0, 9f8012f; Phat already worked this way). A browser
// cannot send a file part with no name, so the request is built with its
// multipart form already parsed.
func TestPostOutboundRefusesAMessageWhoseAttachmentFails(t *testing.T) {
	h, dir := newTestHandler(t)
	req := httptest.NewRequest("POST", "/api/mailbox/out", nil)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	fields := url.Values{"to": {"EOC-1"}, "subject": {"s"}, "body": {"b"}, "date": {"2026-09-30T22:00:00Z"}}
	req.Form, req.PostForm = fields, fields
	req.MultipartForm = &multipart.Form{
		Value: fields,
		File:  map[string][]*multipart.FileHeader{"files": {{Filename: "", Size: 5}}},
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "missing attachment name") {
		t.Fatalf("%d %q, want 400 missing attachment name", rec.Code, rec.Body.String())
	}
	if out, _ := os.ReadDir(filepath.Join(dir, "out")); len(out) != 0 {
		t.Fatalf("a message with a failed attachment was queued (%d)", len(out))
	}
}
