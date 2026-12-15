package patapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// ReleasesBaseURL is the GitHub API root that Phat's releases are read from.
var ReleasesBaseURL = "https://api.github.com"

const releasesRepo = "denmojo/phat"

const releasesPage = "https://github.com/" + releasesRepo + "/releases"

func releaseURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || !strings.HasPrefix(raw, releasesPage+"/") || strings.Contains(u.Path, "\\") {
		return releasesPage
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return releasesPage
		}
	}
	return raw
}

type LatestRelease struct {
	Version    string `json:"version"`
	ReleaseURL string `json:"release_url"`
	// Notice is the plain text of the release notes' "Before you upgrade"
	// section, empty when the notes have none.
	Notice string `json:"notice,omitempty"`
}

// NoticeHeading is the release-notes heading whose section the new-version
// dialog shows. It matches a markdown heading of any level, ignoring case.
const NoticeHeading = "Before you upgrade"

// NoticeLimit is the most characters of a notice kept; a longer notice is
// cut there and ends with an ellipsis.
const NoticeLimit = 1200

var headingLine = regexp.MustCompile(`^ {0,3}#{1,6}(?:[ \t]+(.*?))?[ \t]*$`)

// releaseNotice returns the text under the "Before you upgrade" heading of
// a release body, up to the next heading or the end. It strips Unicode bidi
// controls and C0, DEL and C1 controls except newline and tab before trimming
// and cutting at NoticeLimit characters. Markdown list markers and any HTML
// stay plain characters for the client to show as text.
func releaseNotice(body string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	var out []string
	in, inFence := false, false
	for _, line := range lines {
		// A "#" line inside a fenced code block is a comment in a
		// snippet, never a heading.
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
		}
		if m := headingLine.FindStringSubmatch(line); m != nil && !inFence {
			if in {
				break
			}
			title := strings.TrimSpace(strings.TrimRight(m[1], "#"))
			in = strings.EqualFold(title, NoticeHeading)
			continue
		}
		if in {
			out = append(out, line)
		}
	}
	notice := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Bidi_Control, r) || (unicode.IsControl(r) && r != '\n' && r != '\t') {
			return -1
		}
		return r
	}, strings.Join(out, "\n"))
	notice = strings.TrimSpace(notice)
	if r := []rune(notice); len(r) > NoticeLimit {
		notice = strings.TrimRight(string(r[:NoticeLimit]), " \t\n") + "…"
	}
	return notice
}

// GetLatestVersion retrieves Phat's latest GitHub release. It returns nil
// and no error when the repository has no release yet.
func GetLatestVersion(ctx context.Context) (*LatestRelease, error) {
	url := ReleasesBaseURL + "/repos/" + releasesRepo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("getting latest version: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var gh struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&gh); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}
	return &LatestRelease{Version: strings.TrimPrefix(gh.TagName, "v"), ReleaseURL: releaseURL(gh.HTMLURL), Notice: releaseNotice(gh.Body)}, nil
}
