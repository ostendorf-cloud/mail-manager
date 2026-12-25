// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

func TestListUnsubscribe(t *testing.T) {
	t.Parallel()
	long := "https://example.com/" + strings.Repeat("a", maxAddress)
	for name, tc := range map[string]struct{ header, web, mail string }{
		"both": {
			header: "<https://example.com/u?t=1>, <mailto:leave@example.com?subject=unsubscribe>",
			web:    "https://example.com/u?t=1", mail: "mailto:leave@example.com?subject=unsubscribe",
		},
		"folded lines": {
			header: "<mailto:leave@example.com>,\r\n <https://example.com/un\r\n subscribe>",
			web:    "https://example.com/unsubscribe", mail: "mailto:leave@example.com",
		},
		"the first of each": {
			header: "<HTTPS://one.example.com/>, <https://two.example.com/>, <mailto:a@example.com>, <mailto:b@example.com>",
			web:    "https://one.example.com/", mail: "mailto:a@example.com",
		},
		"only http":             {header: "<http://example.com/u>"},
		"javascript":            {header: "<javascript:alert(1)>, <JavaScript://example.com/%0Aalert(1)>"},
		"data":                  {header: "<data:text/html,x>"},
		"user info":             {header: "<https://bank.example@evil.example/u>"},
		"no host":               {header: "<https:///u>, <https:u>, <mailto:>"},
		"no brackets":           {header: "https://example.com/u, mailto:leave@example.com"},
		"not closed":            {header: "<https://example.com/u"},
		"too long":              {header: "<" + long + ">"},
		"after a too long one":  {header: "<" + long + ">, <https://example.com/u>", web: "https://example.com/u"},
		"a control character":   {header: "<https://example.com/\x07>"},
		"a direction character": {header: "<https://example.com/\u202e>"},
		"empty":                 {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var h Header
			readKind(&h, []byte("List-Unsubscribe: "+tc.header+"\r\n\r\n"))
			if h.UnsubscribeWeb != tc.web || h.UnsubscribeMail != tc.mail {
				t.Errorf("web %q, mail %q", h.UnsubscribeWeb, h.UnsubscribeMail)
			}
		})
	}
}

// What GitHub mail is about and why it came, read over IMAP.
func TestGitHubHeaders(t *testing.T) {
	t.Parallel()
	type found struct {
		Kind, Reason string
		Recipients   []string
	}
	for name, tc := range map[string]struct {
		id, reason, to, cc string
		want               found
	}{
		"issue":          {id: "o/r/issues/1@github.com", want: found{Kind: KindIssue}},
		"one issue":      {id: "o/r/issue/1/issue_event/2@github.com", want: found{Kind: KindIssue}},
		"pull request":   {id: "o/r/pull/1/c2@github.com", want: found{Kind: KindPullRequest}},
		"release":        {id: "o/r/releases/1@github.com", want: found{Kind: KindRelease}},
		"check suite":    {id: "o/r/check-suites/CS_1/2@github.com", want: found{Kind: KindCI}},
		"another host":   {id: "o/r/pull/1@example.com", want: found{}},
		"look-alike":     {id: "o/r/pull/1@notgithub.com", want: found{}},
		"too few parts":  {id: "o/pull@github.com", want: found{}},
		"one reason":     {id: "x@github.com", reason: "mention", want: found{Reason: "mention"}},
		"ci reason":      {id: "x@github.com", reason: "ci_activity", want: found{Kind: KindCI, Reason: "ci_activity"}},
		"the id decides": {id: "o/r/pull/1@github.com", reason: "ci_activity", want: found{Kind: KindPullRequest, Reason: "ci_activity"}},
		"several reasons": {id: "x@github.com", reason: "subscribed, new_one;Author mention", want: found{
			Reason: "mention author subscribed new_one",
		}},
		"reasons only in Cc": {id: "x@github.com", to: "O/R <R@noreply.github.com>", cc: "Mention@noreply.github.com, person@example.com", want: found{
			Reason: "mention", Recipients: []string{"r@noreply.github.com", "mention@noreply.github.com", "person@example.com"},
		}},
		"an unknown Cc address is no reason": {id: "x@github.com", to: "mention@noreply.github.com", cc: "secret@noreply.github.com", want: found{
			Recipients: []string{"mention@noreply.github.com", "secret@noreply.github.com"},
		}},
		"too long": {id: "x@github.com", reason: "review_requested team_mention state_change security_alert your_activity push", want: found{
			Reason: "team_mention review_requested state_change security_alert push",
		}},
		"twice and in both": {id: "x@github.com", to: "a@example.com, A@example.com", cc: "a@example.com", want: found{Recipients: []string{"a@example.com"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, dialer, login := start(t, mailstub.Options{})
			raw := []string{"From: a@example.com", "Subject: s", "Message-ID: <" + tc.id + ">"}
			for header, value := range map[string]string{"To": tc.to, "Cc": tc.cc, "X-GitHub-Reason": tc.reason} {
				if value != "" {
					raw = append(raw, header+": "+value)
				}
			}
			if _, err := server.Append(mailstub.Inbox, []byte(strings.Join(raw, "\n")+"\n\nx\n"), time.Now()); err != nil {
				t.Fatal(err)
			}
			s := connect(t, dialer, login)
			if _, err := s.SelectInbox(true); err != nil {
				t.Fatal(err)
			}
			h, err := s.Headers([]uint32{1})
			if err != nil || len(h) != 1 {
				t.Fatal(h, err)
			}
			want := tc.want
			if want.Recipients == nil {
				want.Recipients = []string{}
			}
			if diff := cmp.Diff(want, found{h[0].GitHubKind, h[0].GitHubReason, h[0].Recipients}); diff != "" {
				t.Error(diff)
			}
		})
	}
}

// A stranger writes X-GitHub-Reason, and it is read within the time limit of the IMAP command.
func TestLongGitHubReason(t *testing.T) {
	t.Parallel()
	var header strings.Builder
	header.WriteString("X-GitHub-Reason: mention")
	for i := 0; header.Len() < 1<<20; i++ {
		header.WriteByte(' ')
		for n := i; ; n /= 26 {
			header.WriteByte(byte('a' + n%26))
			if n < 26 {
				break
			}
		}
	}
	header.WriteString("\r\n\r\n")
	start := time.Now()
	var h Header
	readKind(&h, []byte(header.String()))
	readAddresses(&h, &imap.Envelope{})
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %s", took)
	}
	if !strings.HasPrefix(h.GitHubReason, "mention a b ") || len(h.GitHubReason) > maxReason {
		t.Errorf("reason %q", h.GitHubReason)
	}
}

func TestCreateFolder(t *testing.T) {
	t.Parallel()
	server, dialer, login := start(t, mailstub.Options{})
	s := connect(t, dialer, login)
	for _, tc := range []struct{ parent, name, want string }{
		{"", "GitHub", "GitHub"},
		{"GitHub", "Own", "GitHub/Own"},
		{"", "Größe & Co", "Größe & Co"},
		{"", "GitHub", "GitHub"},
	} {
		got, err := s.CreateFolder(tc.parent, tc.name)
		if err != nil || got != tc.want {
			t.Errorf("%q below %q: %q %v", tc.name, tc.parent, got, err)
		}
		if server.Count(tc.want) != 0 {
			t.Errorf("%q is not there", tc.want)
		}
	}
	for _, tc := range []struct{ parent, name string }{
		{"", ""},
		{"", "  "},
		{"", "a/b"},
		{"GitHub", "a/b"},
		{"", "a\nb"},
		{"", "inbox"},
		{"", strings.Repeat("x", 501)},
		{"GitHub", strings.Repeat("x", 494)},
		{"Missing", "a"},
	} {
		if got, err := s.CreateFolder(tc.parent, tc.name); !errors.Is(err, ErrFolderName) {
			t.Errorf("%q below %q: %q %v", tc.name, tc.parent, got, err)
		}
	}
	folders, err := s.Folders()
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, f := range folders {
		listed = append(listed, f.Name)
	}
	want := []string{"Archive", "Drafts", "GitHub", "GitHub/Own", "Größe & Co", "Invoices", "Trash"}
	if diff := cmp.Diff(want, listed); diff != "" {
		t.Error(diff)
	}
}
