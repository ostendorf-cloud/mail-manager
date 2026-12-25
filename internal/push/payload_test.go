// SPDX-License-Identifier: Elastic-2.0

package push_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/push"
)

func id(n byte) uuid.UUID { return uuid.UUID{15: n} }

func mail(n byte, name, subject string) push.Mail {
	return push.Mail{
		ID: id(n), SenderName: name, SenderAddress: "sender@example.net", Subject: subject,
		ReceivedAt: time.Date(2026, 12, 25, 8, int(n), 0, 0, time.UTC),
	}
}

func decode(t *testing.T, language string, mails ...push.Mail) map[string]string {
	t.Helper()
	raw, err := push.Payload(language, mails)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPayload(t *testing.T) {
	t.Parallel()
	one := mail(1, "Octo", "Release v2")
	nameless := mail(2, " ", "")
	five := []push.Mail{mail(1, "A", "first"), mail(2, "B", "second"), mail(3, "C", "third"), mail(5, "E", "fifth"), mail(4, "D", "fourth")}
	for name, tc := range map[string]struct {
		language string
		mails    []push.Mail
		want     map[string]string
	}{
		"one": {"en-US", []push.Mail{one}, map[string]string{
			"title": "Octo", "body": "Release v2", "path": "/en-US/messages/" + id(1).String(), "tag": id(1).String(), "lang": "en-US",
		}},
		"one without name and subject": {"en-US", []push.Mail{nameless}, map[string]string{
			"title": "sender@example.net", "body": "(no subject)", "path": "/en-US/messages/" + id(2).String(), "tag": id(2).String(), "lang": "en-US",
		}},
		"one in German": {"de-DE", []push.Mail{nameless}, map[string]string{
			"title": "sender@example.net", "body": "(kein Betreff)", "path": "/de-DE/messages/" + id(2).String(), "tag": id(2).String(), "lang": "de-DE",
		}},
		"several": {"en-US", []push.Mail{one, mail(2, "B", "two\r\nlines")}, map[string]string{
			"title": "2 new mails", "body": "B: two  lines\nOcto: Release v2", "path": "/en-US", "tag": id(2).String(), "lang": "en-US",
		}},
		"more than are listed": {"de-DE", five, map[string]string{
			"title": "5 neue Mails", "body": "E: fifth\nD: fourth\nC: third", "path": "/de-DE", "tag": id(5).String(), "lang": "de-DE",
		}},
		"an unknown language": {"fr-FR", []push.Mail{one}, map[string]string{
			"title": "Octo", "body": "Release v2", "path": "/en-US/messages/" + id(1).String(), "tag": id(1).String(), "lang": "en-US",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tc.want, decode(t, tc.language, tc.mails...)); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestPayloadOfNothing(t *testing.T) {
	t.Parallel()
	if raw, err := push.Payload("en-US", nil); raw != nil || err != nil {
		t.Errorf("payload %q, %v", raw, err)
	}
}

func TestPayloadStaysSmall(t *testing.T) {
	t.Parallel()
	// JSON escapes "<" to 6 bytes, the most a character can take.
	long := strings.Repeat("<", 1000)
	got := decode(t, "de-DE", mail(1, long, long))
	if want := strings.Repeat("<", 59) + "…"; got["title"] != want {
		t.Errorf("title = %q", got["title"])
	}
	if want := strings.Repeat("<", 119) + "…"; got["body"] != want {
		t.Errorf("body = %q", got["body"])
	}
	mails := []push.Mail{mail(1, long, long), mail(2, long, long), mail(3, long, long)}
	for range 100 {
		mails = append(mails, mail(4, long, long))
	}
	raw, err := push.Payload("de-DE", mails)
	if err != nil {
		t.Fatal(err)
	}
	// The library takes at most 3993 bytes.
	if len(raw) > 3993 {
		t.Errorf("the payload has %d bytes", len(raw))
	}
}
