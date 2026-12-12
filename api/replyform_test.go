package api

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/la5nta/wl2k-go/fbb"
	"github.com/la5nta/wl2k-go/mailbox"
)

// Replying to a form message opens the reply form from the attachment
// route. The forminstance key in that URL must reach the reply form's
// submit URL, or its post to /api/form is refused for want of a key.
func TestReplyFormSubmitURLCarriesFormInstanceKey(t *testing.T) {
	h, dir := newTestHandler(t)
	forms := h.Options().FormsPath
	for name, content := range map[string]string{
		"reply.html": `<html><body><form method="post" action="http://{FormServer}:{FormPort}"></form></body></html>`,
		"reply.0":    "Form: reply.html\nMsg:\nReply\n",
	} {
		if err := os.WriteFile(filepath.Join(forms, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	msg := fbb.NewMessage(fbb.Private, "N5CALL")
	msg.AddTo("N0CALL")
	msg.SetSubject("ICS-213")
	_ = msg.SetBody("body")
	const formFile = "RMS_Express_Form_Reply-1.xml"
	msg.AddFile(fbb.NewFile(formFile, []byte(`<RMS_Express_Form><form_parameters><display_form>reply.html</display_form><reply_template>reply</reply_template></form_parameters><variables/></RMS_Express_Form>`)))
	data, err := msg.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "in", msg.MID()+mailbox.Ext), data, 0o644); err != nil {
		t.Fatal(err)
	}

	q := url.Values{"rendertohtml": {"true"}, "in-reply-to": {"in/" + msg.MID()}, "forminstance": {"k1"}}
	rec, body := do(t, h, "GET", "/api/mailbox/in/"+msg.MID()+"/"+formFile+"?"+q.Encode(), nil)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, body)
	}
	i := strings.Index(string(body), `action="`)
	if i < 0 {
		t.Fatalf("no form action in:\n%s", body)
	}
	action := string(body)[i+len(`action="`):]
	action = action[:strings.IndexByte(action, '"')]
	u, err := url.Parse(action)
	if err != nil {
		t.Fatal(err)
	}
	if u.Path != "/api/form" || u.Query().Get("forminstance") != "k1" || u.Query().Get("in-reply-to") != "in/"+msg.MID() {
		t.Errorf("reply form posts to %q, want /api/form with forminstance=k1 and the in-reply-to", action)
	}
}
