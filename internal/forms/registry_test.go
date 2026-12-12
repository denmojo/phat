package forms

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Phat: /api/form takes a post only under a key registered through
// RegisterFormInstance, so another web site's posts are refused before the
// body is read or the message built.

// countingReader counts the bytes read from it.
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestPostFormDataHandlerRefusesUnregisteredKeysUnread(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")
	m := newTestManager(t, dir)
	defer m.Close()
	clock := time.Now()
	m.now = func() time.Time { return clock }
	m.registerFormInstanceKey("expired")
	clock = clock.Add(formInstanceTTL)

	for _, tt := range []struct {
		name, key string
		want      int
	}{
		{"never registered", "0123456789abcdef0123456789abcdef", http.StatusForbidden},
		{"expired", "expired", http.StatusForbidden},
		{"no key", "", http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := multipart.NewWriter(&buf)
			_ = w.WriteField("name", "value")
			w.Close()
			body := &countingReader{r: &buf}
			req := httptest.NewRequest(http.MethodPost, "/api/form?template=template.txt&forminstance="+tt.key, body)
			req.Header.Set("Content-Type", w.FormDataContentType())
			req.Header.Set("Sec-Fetch-Site", "cross-site")
			rec := httptest.NewRecorder()
			m.PostFormDataHandler(dir)(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status %d, want %d", rec.Code, tt.want)
			}
			if body.n != 0 {
				t.Errorf("%d bytes of the body were read", body.n)
			}
			if _, ok := m.GetPostedFormData(tt.key); ok {
				t.Error("something was stored")
			}
			if n, _ := heldBytes(m); n != 0 {
				t.Errorf("holding %d posted forms", n)
			}
		})
	}
}

// A sandboxed form posts cross-site with Origin: null; under a key Phat's
// page registered, that post is taken.
func TestPostFormDataHandlerTakesARegisteredKey(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")
	m := newTestManager(t, dir)
	defer m.Close()
	oldNow := now
	now = time.Now
	defer func() { now = oldNow }()

	key, err := m.RegisterFormInstance()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`\A[0-9a-f]{32}\z`).MatchString(key) {
		t.Fatalf("key %q is not 32 lower-case hex characters", key)
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("name", "value")
	w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/form?template=template.txt&forminstance="+key, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "null")
	rec := httptest.NewRecorder()
	m.PostFormDataHandler(dir)(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := m.GetPostedFormData(key); !ok {
		t.Error("the post was not stored")
	}
}

func TestFormInstanceKeysExpireAndAreBounded(t *testing.T) {
	m := NewManager(Config{FormsPath: t.TempDir()})
	defer m.Close()
	clock := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return clock }

	t.Run("refused 24 hours after registration", func(t *testing.T) {
		m.registerFormInstanceKey("day")
		clock = clock.Add(formInstanceTTL - time.Second)
		if !m.formInstanceRegistered("day") {
			t.Fatal("refused before 24 hours")
		}
		clock = clock.Add(time.Second)
		if m.formInstanceRegistered("day") {
			t.Fatal("still taken after 24 hours")
		}
	})

	t.Run("expired keys go on the next registration", func(t *testing.T) {
		if _, ok := m.postedFormData.keys["day"]; !ok {
			t.Fatal("expired key gone before a registration")
		}
		m.registerFormInstanceKey("next")
		if _, ok := m.postedFormData.keys["day"]; ok {
			t.Error("expired key kept after a registration")
		}
	})

	t.Run("at most 16 live keys, the oldest dropped with its data", func(t *testing.T) {
		m.ReleaseFormInstance("next")
		keys := make([]string, maxFormInstances+1)
		for i := range keys {
			clock = clock.Add(time.Second)
			keys[i] = strings.Repeat(string(rune('a'+i)), 4)
			m.registerFormInstanceKey(keys[i])
			if i == 0 {
				m.storePostedFormData(keys[0], Message{Body: "first", submitted: clock})
			}
		}
		m.postedFormData.mu.RLock()
		live, held := len(m.postedFormData.keys), len(m.postedFormData.m)
		m.postedFormData.mu.RUnlock()
		if live != maxFormInstances {
			t.Errorf("%d live keys, want %d", live, maxFormInstances)
		}
		if m.formInstanceRegistered(keys[0]) || held != 0 {
			t.Errorf("oldest key live = %v, posted entries %d; want it and its data dropped", m.formInstanceRegistered(keys[0]), held)
		}
		for _, k := range keys[1:] {
			if !m.formInstanceRegistered(k) {
				t.Errorf("key %q dropped", k)
			}
		}
	})

	t.Run("released keys are refused", func(t *testing.T) {
		m.registerFormInstanceKey("sent")
		m.storePostedFormData("sent", Message{Body: "x", submitted: clock})
		m.ReleaseFormInstance("sent")
		if m.formInstanceRegistered("sent") {
			t.Error("released key still taken")
		}
		if _, ok := m.GetPostedFormData("sent"); ok {
			t.Error("released key's data still there")
		}
	})
}

// A received form's XML carries variables that RenderForm puts into the
// display form. A variable holding another's placeholder stays as text.
func TestRenderFormDoesNotChainReceivedVariables(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")
	if err := os.WriteFile(filepath.Join(dir, "view.html"), []byte(`<html><body>{var a}|{var b}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newTestManager(t, dir)
	defer m.Close()

	xml := `<RMS_Express_Form><form_parameters><display_form>view.html</display_form></form_parameters>` +
		`<variables><a>{var b}{var b}</a><b>` + strings.Repeat("x", 100) + `</b></variables></RMS_Express_Form>`
	out, err := m.RenderForm([]byte(xml), nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := "{var b}{var b}|" + strings.Repeat("x", 100); !strings.Contains(out, want) {
		t.Errorf("rendered %q, want %q", out, want)
	}
}

// The CHANGELOG states these numbers; changing a constant must fail here.
func TestPublishedFormLimits(t *testing.T) {
	for name, c := range map[string]struct{ got, want int64 }{
		"maxFormInstances":         {maxFormInstances, 16},
		"formInstanceTTL":          {int64(formInstanceTTL), int64(24 * time.Hour)},
		"maxPostedForms":           {maxPostedForms, 8},
		"maxPostedFormBytes":       {maxPostedFormBytes, 1 << 20},
		"maxPostedFormStoredBytes": {maxPostedFormStoredBytes, 4 << 20},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d as published", name, c.got, c.want)
		}
	}
}

// Data posted under a key is not read or stored once the key has expired.
func TestExpiredKeyIsRefusedOnReadAndStore(t *testing.T) {
	m := NewManager(Config{FormsPath: t.TempDir()})
	defer m.Close()
	clock := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return clock }
	m.registerFormInstanceKey("held")
	m.registerFormInstanceKey("late")
	m.storePostedFormData("held", Message{Body: "x", submitted: clock})
	if _, ok := m.GetPostedFormData("held"); !ok {
		t.Fatal("live key's data not found")
	}
	clock = clock.Add(formInstanceTTL)

	t.Run("GetPostedFormData", func(t *testing.T) {
		if _, ok := m.GetPostedFormData("held"); ok {
			t.Error("expired key's data was read")
		}
	})
	t.Run("GetFormDataHandler", func(t *testing.T) {
		rec := httptest.NewRecorder()
		m.GetFormDataHandler(rec, httptest.NewRequest(http.MethodGet, "/api/form?forminstance=held", nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("status %d, want 404", rec.Code)
		}
	})
	t.Run("storePostedFormData", func(t *testing.T) {
		m.storePostedFormData("late", Message{Body: "y", submitted: clock})
		m.postedFormData.mu.RLock()
		_, stored := m.postedFormData.m["late"]
		m.postedFormData.mu.RUnlock()
		if stored {
			t.Error("data was stored under an expired key")
		}
	})
}
