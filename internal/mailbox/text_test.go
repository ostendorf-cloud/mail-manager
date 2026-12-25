// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

func TestText(t *testing.T) {
	t.Parallel()
	latin1 := "Gr\xfc\xdfe aus M\xfcnchen"
	const plain = "Grüße aus München"
	mail := func(header, body string) string { return "Subject: x\nMIME-Version: 1.0\n" + header + "\n\n" + body }
	for _, tc := range []struct {
		name, raw, want string
		truncated       bool
	}{
		{name: "latin1", raw: mail("Content-Type: text/plain; charset=iso-8859-1\nContent-Transfer-Encoding: 8bit", latin1), want: plain},
		{name: "quoted-printable", raw: mail("Content-Type: text/plain; charset=iso-8859-1\nContent-Transfer-Encoding: quoted-printable", "Gr=FC=DFe aus M=FCnchen"), want: plain},
		{name: "base64", raw: mail("Content-Type: text/plain; charset=utf-8\nContent-Transfer-Encoding: base64", base64.StdEncoding.EncodeToString([]byte(plain))), want: plain},
		{
			name: "html only", raw: mail("Content-Type: text/html; charset=utf-8",
				`<html><head><title>T</title><style>p{}</style></head><body><p>Grüße aus <b>München</b></p><script>alert(1)</script>`+
					`<div style="display: none">hidden</div><div hidden>hidden too</div><img src="x" alt="pixel"><p style="opacity:0.9">Bye <a href="https://evil.example">here</a></p></body></html>`),
			want: "Grüße aus München\n\nBye here",
		},
		{
			name: "nested multipart", raw: mail("Content-Type: multipart/mixed; boundary=a",
				"--a\nContent-Type: multipart/alternative; boundary=b\n\n--b\nContent-Type: text/html\n\n<p>html</p>\n--b\nContent-Type: text/plain; charset=utf-8\n\nplain\n--b--\n"+
					"--a\nContent-Type: text/plain\nContent-Disposition: attachment; filename=x.txt\n\nattached\n--a--\n"),
			want: "plain",
		},
		{name: "only an attachment", raw: mail("Content-Type: application/pdf\nContent-Disposition: attachment", "%PDF"), want: ""},
		{name: "broken", raw: mail("Content-Type: text/plain; charset=unknown-9\nContent-Transfer-Encoding: base64", "!!not base64!!"), want: ""},
		{name: "large", raw: mail("Content-Type: text/plain", strings.Repeat("abcdefg\n", 20000)), truncated: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server, dialer, login := start(t, mailstub.Options{})
			if _, err := server.Append(mailstub.Inbox, []byte(tc.raw), time.Now()); err != nil {
				t.Fatal(err)
			}
			s := connect(t, dialer, login)
			if _, err := s.SelectInbox(true); err != nil {
				t.Fatal(err)
			}
			got, truncated, err := s.Text(1)
			if err != nil {
				t.Fatal(err)
			}
			if tc.truncated {
				if !truncated || len(got) > maxTextBytes || len(got) < maxTextBytes/2 {
					t.Errorf("truncated %v, %d bytes", truncated, len(got))
				}
				return
			}
			if got != tc.want || truncated {
				t.Errorf("%q, truncated %v, want %q", got, truncated, tc.want)
			}
		})
	}
}
