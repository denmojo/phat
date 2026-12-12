package forms

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/la5nta/wl2k-go/fbb"
	"github.com/la5nta/wl2k-go/mailbox"
)

// Pat v1.1.0 (f601b83) fixed its text-template editor, which resolved
// in-reply-to against an empty mailbox root. Phat serves text templates
// through /ui/template and GetTemplateDataHandler(mboxRoot), which has
// always been given the mailbox root. This holds it to that: a reply's
// in-reply-to names an inbox message, and the template sees that message.
func TestGetTemplateDataHandlerResolvesInReplyTo(t *testing.T) {
	formsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(formsDir, "reply.txt"), []byte("Subject: Re: <MsgOriginalSubject>\nMsg:\nFrom <MsgOriginalSender>\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mboxRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(mboxRoot, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	msg := fbb.NewMessage(fbb.Private, "N5CALL")
	msg.AddTo("LA5NTA")
	msg.SetSubject("Net check-in")
	_ = msg.SetBody("body")
	data, err := msg.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mboxRoot, "in", msg.MID()+mailbox.Ext), data, 0o644); err != nil {
		t.Fatal(err)
	}

	m := NewManager(Config{FormsPath: formsDir, MyCall: "LA5NTA", LocatorProvider: mockLocatorProvider("JO29PJ")})
	defer m.Close()

	q := url.Values{"template": {"reply.txt"}, "in-reply-to": {"in/" + msg.MID()}}
	req := httptest.NewRequest(http.MethodGet, "/api/template?"+q.Encode(), nil)
	rec := httptest.NewRecorder()
	m.GetTemplateDataHandler(mboxRoot)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Subject: Re: Net check-in") || !strings.Contains(body, "From N5CALL") {
		t.Errorf("template did not resolve the in-reply-to message:\n%s", body)
	}
}
