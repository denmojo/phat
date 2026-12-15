package patapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func serve(t *testing.T, status int, body string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/denmojo/phat/releases/latest" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	old := ReleasesBaseURL
	ReleasesBaseURL = srv.URL
	t.Cleanup(func() { ReleasesBaseURL = old })
}

func TestReleaseURL(t *testing.T) {
	const page = "https://github.com/denmojo/phat/releases"
	for _, tc := range []struct{ raw, want string }{
		{page + "/tag/v0.2.0", page + "/tag/v0.2.0"},
		{"javascript:alert(1)", page},
		{"https://example.invalid/denmojo/phat/releases/tag/v0.2.0", page},
		{"http://github.com/denmojo/phat/releases/tag/v0.2.0", page},
		{"https://github.com/denmojo/phat/releases-other/tag/v0.2.0", page},
		{"https://github.com/denmojo/phat/releases/%2e%2e/issues", page},
	} {
		if got := releaseURL(tc.raw); got != tc.want {
			t.Errorf("releaseURL(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestGetLatestVersionReadsGitHubRelease(t *testing.T) {
	serve(t, http.StatusOK, `{"tag_name":"v0.2.0","html_url":"https://github.com/denmojo/phat/releases/tag/v0.2.0"}`)
	r, err := GetLatestVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r == nil || r.Version != "0.2.0" || r.ReleaseURL != "https://github.com/denmojo/phat/releases/tag/v0.2.0" {
		t.Fatalf("got %+v", r)
	}
}

func TestGetLatestVersionWithNoReleases(t *testing.T) {
	serve(t, http.StatusNotFound, `{"message":"Not Found"}`)
	r, err := GetLatestVersion(context.Background())
	if err != nil || r != nil {
		t.Fatalf("got %+v, %v; want nil, nil", r, err)
	}
}

func notice(t *testing.T, body string) string {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"tag_name": "v0.2.0", "html_url": "https://github.com/denmojo/phat/releases/tag/v0.2.0", "body": body})
	serve(t, http.StatusOK, string(b))
	r, err := GetLatestVersion(context.Background())
	if err != nil || r == nil {
		t.Fatalf("got %+v, %v", r, err)
	}
	return r.Notice
}

func TestNoticeIsTheBeforeYouUpgradeSection(t *testing.T) {
	body := "Intro.\r\n\r\n## before YOU upgrade ##\r\n\r\n- Forms opened before the upgrade must be reopened.\r\n* Port 8081 now refuses cross-site posts.\r\n\r\n### Changes\r\n- Other things.\r\n"
	want := "- Forms opened before the upgrade must be reopened.\n* Port 8081 now refuses cross-site posts."
	if got := notice(t, body); got != want {
		t.Fatalf("notice = %q, want %q", got, want)
	}
}

func TestNoticeRunsToTheEndOfTheBody(t *testing.T) {
	if got := notice(t, "# Before you upgrade\nBack up your mailbox.  \n"); got != "Back up your mailbox." {
		t.Fatalf("notice = %q", got)
	}
}

func TestNoNoticeWithoutTheSection(t *testing.T) {
	for _, body := range []string{"", "## Changes\n- Faster search.", "Before you upgrade\nnot a heading", "## Before you upgrade soon\ntext"} {
		if got := notice(t, body); got != "" {
			t.Errorf("body %q: notice = %q, want empty", body, got)
		}
	}
}

func TestNoticeKeepsHTMLAsCharacters(t *testing.T) {
	body := "## Before you upgrade\n<script>alert(1)</script>\n<b>bold</b> & <img src=x onerror=alert(2)>\n## Next"
	want := "<script>alert(1)</script>\n<b>bold</b> & <img src=x onerror=alert(2)>"
	if got := notice(t, body); got != want {
		t.Fatalf("notice = %q, want %q", got, want)
	}
}

func TestLongNoticeIsCutWithAnEllipsis(t *testing.T) {
	got := notice(t, "## Before you upgrade\n"+strings.Repeat("é", NoticeLimit+50))
	if want := strings.Repeat("é", NoticeLimit) + "…"; got != want {
		t.Fatalf("len %d runes, want %d", utf8.RuneCountInString(got), NoticeLimit+1)
	}
	exact := strings.Repeat("a", NoticeLimit)
	if got := notice(t, "## Before you upgrade\n"+exact); got != exact {
		t.Fatalf("a notice at the limit was cut: %d", len(got))
	}
}

func TestReleaseNoticeKeepsCommentsInsideCodeFences(t *testing.T) {
	got := releaseNotice("## Before you upgrade\nBack up:\n\n```sh\n# copy your config\ncp a b\n```\nThen restart.\n## Changes\nx")
	if want := "Back up:\n\n```sh\n# copy your config\ncp a b\n```\nThen restart."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReleaseNoticeControls(t *testing.T) {
	const text = "العربية עברית Кириллица 中文 👩‍💻"
	exact := strings.Repeat("é", NoticeLimit)
	for _, tc := range []struct {
		in, want string
	}{
		{"a\u202ab", "ab"},
		{"a\u202bb", "ab"},
		{"a\u202cb", "ab"},
		{"a\u202db", "ab"},
		{"a\u202eb", "ab"},
		{"a\u2066b", "ab"},
		{"a\u2067b", "ab"},
		{"a\u2068b", "ab"},
		{"a\u2069b", "ab"},
		{"a\u200eb", "ab"},
		{"a\u200fb", "ab"},
		{"a\u061cb", "ab"},
		{"a\x00\x01\x08\x0b\x0c\r\x1b\x1fb", "ab"},
		{"a\x7fb", "ab"},
		{"a\u0080\u0085\u009b\u009fb", "ab"},
		{"a\n\tb", "a\n\tb"},
		{text, text},
		{"\u202e  abc  \x00", "abc"},
		{"\u2066" + exact, exact},
	} {
		if got := releaseNotice("## Before you upgrade\n" + tc.in); got != tc.want {
			t.Errorf("input %q: notice = %q, want %q", tc.in, got, tc.want)
		}
	}
}
