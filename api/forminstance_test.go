package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Phat: /api/form must stay open to sandboxed forms, which post
// cross-site, so it takes a post only under a key Phat's page registered
// through POST /api/forminstance, which is behind the cross-origin check.

// registerKey registers a key as Phat's page does.
func registerKey(t *testing.T, h http.Handler) string {
	t.Helper()
	return registerKeyWith(t, h, "same-origin", "")
}

// postSandboxedForm posts to /api/form under key the way a sandboxed form
// does: cross-site, with Origin: null.
func postSandboxedForm(t *testing.T, h http.Handler, key string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("name", "value")
	mw.Close()
	req := httptest.NewRequest("POST", "/api/form?template=template.txt&forminstance="+key, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "null")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func writeTestForm(t *testing.T, h *Handler) {
	t.Helper()
	forms := h.Options().FormsPath
	for name, content := range map[string]string{
		"form.html":    `<html><body><form method="post" action="http://{FormServer}:{FormPort}"></form></body></html>`,
		"template.txt": "Form: form.html\nMsg:\nHello\n",
	} {
		if err := os.WriteFile(filepath.Join(forms, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRegisterFormInstance(t *testing.T) {
	h, _ := newTestHandler(t)
	writeTestForm(t, h)
	hex32 := regexp.MustCompile(`\A[0-9a-f]{32}\z`)

	t.Run("Phat's page gets a fresh key", func(t *testing.T) {
		for _, site := range []string{"", "same-origin"} {
			a, b := registerKeyWith(t, h, site, ""), registerKeyWith(t, h, site, "")
			for _, k := range []string{a, b} {
				if !hex32.MatchString(k) {
					t.Errorf("key %q is not 32 lower-case hex characters", k)
				}
				// A registered key is taken by /api/form.
				if rec := postSandboxedForm(t, h, k); rec.Code != 200 {
					t.Errorf("post under %q: %d %s", k, rec.Code, rec.Body.String())
				}
			}
			if a == b {
				t.Errorf("two registrations gave the same key %q", a)
			}
		}
	})

	t.Run("another site gets 403 and no key", func(t *testing.T) {
		before := h.FormsManager().LiveFormInstances()
		defer func() {
			if after := h.FormsManager().LiveFormInstances(); after != before {
				t.Errorf("%d keys live after refused registrations, %d before", after, before)
			}
		}()
		for _, c := range []struct{ site, origin string }{
			{"cross-site", ""},
			{"same-site", ""},
			{"", "null"}, // a sandboxed form
			{"", "http://evil.example"},
		} {
			req := httptest.NewRequest("POST", "/api/forminstance", nil)
			if c.site != "" {
				req.Header.Set("Sec-Fetch-Site", c.site)
			}
			if c.origin != "" {
				req.Header.Set("Origin", c.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != 403 {
				t.Errorf("%+v: %d %s, want 403", c, rec.Code, rec.Body.String())
			}
			if regexp.MustCompile(`[0-9a-f]{32}`).MatchString(rec.Body.String()) {
				t.Errorf("%+v: a key came back: %s", c, rec.Body.String())
			}
		}
	})

	t.Run("GET is not a way to register", func(t *testing.T) {
		rec, _ := do(t, h, "GET", "/api/forminstance", nil)
		if rec.Code != 405 {
			t.Errorf("GET: %d, want 405", rec.Code)
		}
	})

	// The bypass is for /api/form alone: a cross-site POST to it passes
	// the cross-origin check (and meets the key check), while the same
	// POST to /api/forminstance does not.
	t.Run("the /api/form bypass does not cover /api/forminstance", func(t *testing.T) {
		if rec := postSandboxedForm(t, h, "0123456789abcdef0123456789abcdef"); rec.Code != 403 || !bytes.Contains(rec.Body.Bytes(), []byte("not registered")) {
			t.Errorf("/api/form: %d %s, want the key check's 403", rec.Code, rec.Body.String())
		}
		req := httptest.NewRequest("POST", "/api/forminstance", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Origin", "null")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 403 || bytes.Contains(rec.Body.Bytes(), []byte("not registered")) {
			t.Errorf("/api/forminstance: %d %s, want the cross-origin check's 403", rec.Code, rec.Body.String())
		}
	})
}

func registerKeyWith(t *testing.T, h http.Handler, site, origin string) string {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/forminstance", nil)
	if site != "" {
		req.Header.Set("Sec-Fetch-Site", site)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("register: %d %s", rec.Code, rec.Body.String())
	}
	var v struct{ Key string }
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v.Key
}

// A cross-site page can neither get a key nor post under one it made up.
func TestCrossSitePageCannotPostAForm(t *testing.T) {
	h, dir := newTestHandler(t)
	writeTestForm(t, h)

	req := httptest.NewRequest("POST", "/api/forminstance", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("register: %d, want 403", rec.Code)
	}

	const madeUp = "a3f19c0de28b4f7e9d01c6a5b7e2f480"
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("name", "value")
	mw.Close()
	req = httptest.NewRequest("POST", "/api/form?template=template.txt&forminstance="+madeUp, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("post: %d %s, want 403", rec.Code, rec.Body.String())
	}
	if _, ok := h.FormsManager().GetPostedFormData(madeUp); ok {
		t.Error("the post was stored")
	}
	if out, _ := os.ReadDir(filepath.Join(dir, "out")); len(out) != 0 {
		t.Errorf("%d messages queued", len(out))
	}
}

// Under an unregistered key, the poll finds nothing and a send is refused
// with nothing written.
func TestUnregisteredKeyPollAndSend(t *testing.T) {
	h, dir := newTestHandler(t)
	const key = "0123456789abcdef0123456789abcdef"
	if rec, _ := do(t, h, "GET", "/api/form?forminstance="+key, nil); rec.Code != 404 {
		t.Errorf("poll: %d, want 404", rec.Code)
	}
	fields := map[string]string{"to": "EOC-1", "subject": "s", "body": "b", "date": "2026-09-30T22:00:00Z", "forminstance": key}
	if rec := postForm(t, h, "/api/mailbox/out", fields, nil); rec.Code != 400 {
		t.Errorf("send: %d %s, want 400", rec.Code, rec.Body.String())
	}
	if out, _ := os.ReadDir(filepath.Join(dir, "out")); len(out) != 0 {
		t.Errorf("%d messages queued", len(out))
	}
}
