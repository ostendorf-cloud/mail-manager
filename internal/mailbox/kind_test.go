// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"strings"
	"testing"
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
