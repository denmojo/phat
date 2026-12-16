package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/la5nta/wl2k-go/fbb"
	"github.com/la5nta/wl2k-go/mailbox"
)

func TestReceivedForm(t *testing.T) {
	h, dir := newTestHandler(t)
	const viewer = `<html><body>Station: {var station}</body></html>`
	if err := os.WriteFile(filepath.Join(h.Options().FormsPath, "view.html"), []byte(viewer), 0o644); err != nil {
		t.Fatal(err)
	}

	const name = "RMS_Express_Form_view.xml"
	const xml = `<RMS_Express_Form><form_parameters><display_form>view.html</display_form></form_parameters>` +
		`<variables><station>North Gate</station></variables></RMS_Express_Form>`
	msg := fbb.NewMessage(fbb.Private, "N5CALL")
	msg.AddTo("N0CALL")
	msg.SetSubject("Station report")
	if err := msg.SetBody("See attached report"); err != nil {
		t.Fatal(err)
	}
	msg.AddFile(fbb.NewFile(name, []byte(xml)))
	data, err := msg.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "in", msg.MID()+mailbox.Ext), data, 0o644); err != nil {
		t.Fatal(err)
	}

	path := "/api/mailbox/in/" + msg.MID()
	rec, body := do(t, h, "GET", path, nil)
	if rec.Code != 200 {
		t.Fatalf("message: %d %s", rec.Code, body)
	}
	var view struct {
		MID, Body string
		Files     []struct{ Name string }
	}
	if err := json.Unmarshal(body, &view); err != nil {
		t.Fatal(err)
	}
	if view.MID != msg.MID() || strings.TrimSpace(view.Body) != "See attached report" ||
		len(view.Files) != 1 || view.Files[0].Name != name {
		t.Fatalf("unexpected message: %s", body)
	}

	// Follow the attachment advertised by the message, both as XML and
	// as the filled-in display form opened by the message pane.
	attachment := path + "/" + view.Files[0].Name
	for _, tc := range []struct{ query, want string }{
		{"?rendertohtml=false", xml},
		{"?rendertohtml=true", "Station: North Gate"},
	} {
		rec, body := do(t, h, "GET", attachment+tc.query, nil)
		if rec.Code != 200 || !strings.Contains(string(body), tc.want) {
			t.Errorf("%s: got %d %s, want 200 containing %q", tc.query, rec.Code, body, tc.want)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.HasPrefix(csp, "sandbox ") || strings.Contains(csp, "allow-same-origin") {
			t.Errorf("%s: expected a sandbox with an opaque origin, got %q", tc.query, csp)
		}
	}
}
