// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
	"github.com/ostendorf-cloud/mail-manager/internal/secret"
)

// vapidKey is the number 1, a valid key for tests only.
const vapidKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAE" //nolint:gosec // Made up.

// receiver is the browser of one subscription.
type receiver struct {
	key  *ecdh.PrivateKey
	auth []byte
}

// pushed is one notification that arrived.
type pushed struct {
	To    string `json:"-"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Path  string `json:"path"`
	Tag   string `json:"tag"`
	Lang  string `json:"lang"`
}

// pushService stands in for the push service of a browser vendor. It decrypts what it gets.
type pushService struct {
	t         *testing.T
	server    *httptest.Server
	mu        sync.Mutex
	receivers map[string]receiver
	status    map[string]int
	got       []pushed
}

func newPushService(t *testing.T) *pushService {
	t.Helper()
	p := &pushService{t: t, receivers: map[string]receiver{}, status: map[string]int{}}
	p.server = httptest.NewTLSServer(http.HandlerFunc(p.receive))
	t.Cleanup(p.server.Close)
	return p
}

// client dials the stub whatever the address says. Its certificate is that of example.com.
func (p *pushService) client() *http.Client {
	roots := x509.NewCertPool()
	roots.AddCert(p.server.Certificate())
	transport := p.server.Client().Transport.(*http.Transport).Clone()
	transport.TLSClientConfig.RootCAs = roots
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, p.server.Listener.Addr().String())
	}
	return &http.Client{Transport: transport}
}

func endpoint(name string) string { return "https://example.com/send/" + name }

// browser makes the subscription a browser would send.
func (p *pushService) subscription(name string) map[string]any {
	p.t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		p.t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.receivers["/send/"+name] = receiver{key, auth}
	return map[string]any{
		"endpoint": endpoint(name), "label": "Firefox, Linux",
		"p256dh": base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		"auth":   base64.RawURLEncoding.EncodeToString(auth),
	}
}

func (p *pushService) answer(name string, status int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status["/send/"+name] = status
}

// decrypt reads a body of the content encoding aes128gcm as RFC 8291 describes it.
func decrypt(to receiver, body []byte) ([]byte, error) {
	salt, idLength := body[:16], int(body[20])
	if size := binary.BigEndian.Uint32(body[16:20]); size != 4096 {
		return nil, fmt.Errorf("record size %d", size)
	}
	sender, sealed := body[21:21+idLength], body[21+idLength:]
	public, err := ecdh.P256().NewPublicKey(sender)
	if err != nil {
		return nil, err
	}
	shared, err := to.key.ECDH(public)
	if err != nil {
		return nil, err
	}
	info := "WebPush: info\x00" + string(to.key.PublicKey().Bytes()) + string(sender)
	secretKey, err := hkdf.Key(sha256.New, shared, to.auth, info, 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, secretKey, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, secretKey, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return nil, err
	}
	// The text ends before the delimiter, the rest is padding.
	return plain[:strings.LastIndexByte(string(plain), 2)], nil
}

func (p *pushService) receive(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	p.mu.Lock()
	defer p.mu.Unlock()
	to, known := p.receivers[r.URL.Path]
	if err != nil || !known || len(body) < 86 {
		p.t.Errorf("a push that cannot be read: %v", err)
		return
	}
	plain, err := decrypt(to, body)
	if err != nil {
		p.t.Errorf("decrypt a push: %v", err)
		return
	}
	got := pushed{To: strings.TrimPrefix(r.URL.Path, "/send/")}
	if err := json.Unmarshal(plain, &got); err != nil {
		p.t.Errorf("read a push: %v", err)
		return
	}
	p.got = append(p.got, got)
	status := p.status[r.URL.Path]
	if status == 0 {
		status = http.StatusCreated
	}
	w.WriteHeader(status)
}

// take returns what arrived since the last call.
func (p *pushService) take() []pushed {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.got
	p.got = nil
	return out
}

func titles(all []pushed) []string {
	out := []string{}
	for _, p := range all {
		out = append(out, p.Title+" / "+p.Body)
	}
	return out
}

func (c *browser) subscribe(name string) {
	c.e.t.Helper()
	c.call(http.MethodPost, "/v1/push-subscriptions", c.e.push.subscription(name), http.StatusCreated, nil)
}

func (c *browser) subscriptions() []gen.PushSubscription {
	c.e.t.Helper()
	var out gen.PushSubscriptionList
	c.call(http.MethodGet, "/v1/push-subscriptions", nil, http.StatusOK, &out)
	return out.Items
}

// notifying signs in, adds a browser and a rule that notifies about releases, and connects the
// mailbox after its first look.
func notifying(t *testing.T) (*env, *browser) {
	t.Helper()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	c.call(http.MethodPatch, "/v1/me", map[string]any{"locale": "en-US"}, http.StatusOK, nil)
	c.subscribe("laptop")
	c.rule(map[string]any{"subject": "Release", "notify": true})
	c.connectMailbox()
	e.drain()
	return e, c
}

// expect checks what arrived since the last check.
func (e *env) expect(want ...string) {
	e.t.Helper()
	if diff := cmp.Diff(append([]string{}, want...), titles(e.push.take())); diff != "" {
		e.t.Errorf("notifications:\n%s", diff)
	}
}

func TestNotificationOfANewMail(t *testing.T) {
	t.Parallel()
	e, c := notifying(t)
	e.deliver("1", "Release v2", "x")
	e.deliver("2", "Something else", "x")
	e.sync()
	got := e.push.take()
	id := c.messages()["Release v2"].Id.String()
	want := []pushed{{To: "laptop", Title: "Sender Person", Body: "Release v2", Path: "/en-US/messages/" + id, Tag: id, Lang: "en-US"}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("notifications:\n%s", diff)
	}
	e.sync()
	e.expect()
}

func TestNotificationsOfOneLook(t *testing.T) {
	t.Parallel()
	e, c := notifying(t)
	c.call(http.MethodPatch, "/v1/me", map[string]any{"locale": "de-DE"}, http.StatusOK, nil)
	c.subscribe("phone")
	for i := range 5 {
		e.deliver(fmt.Sprint(i), fmt.Sprintf("Release %d", i), "x")
		e.clock.Advance(1e9)
	}
	e.sync()
	got := e.push.take()
	if len(got) != 2 {
		t.Fatalf("%d notifications, want one per browser", len(got))
	}
	for _, p := range got {
		if p.Title != "5 neue Mails" || p.Path != "/de-DE" || p.Lang != "de-DE" ||
			p.Body != "Sender Person: Release 4\nSender Person: Release 3\nSender Person: Release 2" {
			t.Errorf("%+v", p)
		}
	}
}

func TestNoNotification(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	c.subscribe("laptop")
	// The first rule that matches decides, so this one hides the next.
	c.rule(map[string]any{"subject": "Release quiet"})
	c.rule(map[string]any{"subject": "Release", "notify": true})
	e.deliver("first", "Release at the first look", "x")
	c.connectMailbox()
	e.drain()
	e.expect()

	e.deliver("quiet", "Release quiet", "x")
	if _, err := e.mail.Append(mailstub.Inbox, []byte("From: a@example.net\nSubject: Release already read\nMessage-ID: <read@example.net>\n\nx\n"),
		e.clock.Now(), "\\Seen"); err != nil {
		t.Fatal(err)
	}
	e.sync()
	e.expect()

	// A folder that is read again, with a mail that the server never stored.
	if err := e.mail.ResetInbox(); err != nil {
		t.Fatal(err)
	}
	e.deliver("after", "Release after a new UIDVALIDITY", "x")
	e.sync()
	e.expect()
	if _, ok := c.messages()["Release after a new UIDVALIDITY"]; !ok {
		t.Fatal("the mail was not stored")
	}

	// A new or changed rule looks at stored mail and tells nobody.
	e.deliver("stored", "Stored before its rule", "x")
	e.sync()
	added := c.rule(map[string]any{"subject": "Stored"})
	c.call(http.MethodPut, "/v1/rules/"+added.Id.String(), map[string]any{"subject": "Stored", "category": "info", "action": "keep", "notify": true}, http.StatusOK, nil)
	e.sync()
	e.expect()
}

// session opens the mailbox as another program would.
func (e *env) session() *mailbox.Session {
	e.t.Helper()
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(e.mail.CA)
	other := mailbox.Dialer{PrivateHosts: []string{"127.0.0.1"}, Roots: roots}
	session, err := other.Connect(e.t.Context(), mailbox.Login{
		Host: "127.0.0.1", Port: e.mail.Port(), Security: mailbox.SecurityTLS, Username: mailUser, Password: secret.String(mailPass),
	})
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { session.Close() })
	return session
}

func TestNoNotificationForARevivedMail(t *testing.T) {
	t.Parallel()
	e, c := notifying(t)
	uid := e.deliver("1", "Release v2", "x")
	e.sync()
	e.expect("Sender Person / Release v2")

	other := e.session()
	if _, err := other.SelectInbox(false); err != nil {
		t.Fatal(err)
	}
	if err := other.Move([]uint32{uid}, mailstub.Archive); err != nil {
		t.Fatal(err)
	}
	e.sync()
	if c.messages()["Release v2"].InInbox {
		t.Fatal("the mail did not leave")
	}
	e.deliver("1", "Release v2", "x")
	e.sync()
	if !c.messages()["Release v2"].InInbox {
		t.Fatal("the mail did not come back")
	}
	e.expect()
}

// The mails of a stored batch are skipped at the next look, so they notify at this one.
func TestNotificationWhenALaterBatchFails(t *testing.T) {
	t.Parallel()
	e, _ := notifying(t)
	if _, err := e.admin.Exec(t.Context(), `CREATE FUNCTION refuse_mail() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN IF NEW.subject = 'poison' THEN RAISE 'refused'; END IF; RETURN NEW; END $$;
		CREATE TRIGGER refuse_mail BEFORE INSERT ON messages FOR EACH ROW EXECUTE FUNCTION refuse_mail()`); err != nil {
		t.Fatal(err)
	}
	// A batch has 200 mails.
	for i := range 200 {
		e.deliver(fmt.Sprint(i), "Release", "x")
	}
	e.deliver("poison", "poison", "x")
	e.clock.Advance(16 * 60e9)
	if _, err := e.worker.SyncNext(t.Context()); err == nil {
		t.Fatal("the look did not fail")
	}
	got := e.push.take()
	if len(got) != 1 || got[0].Title != "200 new mails" {
		t.Errorf("notifications: %v", titles(got))
	}
}

// The switch changes nothing about stored mail, so an open proposal stays.
func TestNotifySwitchKeepsProposals(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	added := c.rule(map[string]any{"subject": "Hello"})
	e.deliver("1", "Hello", "x")
	c.connectMailbox()
	e.drain()
	// No way through the API leaves a proposal of the model on a mail of a rule that keeps it, so
	// the row is written here.
	if _, err := e.admin.Exec(t.Context(), `INSERT INTO actions (id, user_id, message_id, kind, proposed_by, state)
		SELECT gen_random_uuid(), user_id, id, 'archive', 'model', 'proposed' FROM messages`); err != nil {
		t.Fatal(err)
	}
	before := c.messages()["Hello"]
	if proposal(before) != "model archive" {
		t.Fatalf("proposal: %q", proposal(before))
	}
	for _, notify := range []bool{true, false} {
		var out gen.Rule
		c.call(http.MethodPut, "/v1/rules/"+added.Id.String(),
			map[string]any{"subject": "Hello", "category": "info", "action": "keep", "notify": notify}, http.StatusOK, &out)
		if got := c.rules()[0].Notify != nil; got != notify || (out.Notify != nil) != notify {
			t.Errorf("notify = %v, want %v", got, notify)
		}
		after := c.messages()["Hello"]
		if proposal(after) != "model archive" || after.Action.Id != before.Action.Id {
			t.Errorf("notify %v: the proposal is %q", notify, proposal(after))
		}
	}
	c.call(http.MethodPost, "/v1/rules",
		map[string]any{"subject": "x", "category": "info", "action": "mark_read", "notify": true, "place": "last"}, http.StatusBadRequest, nil)
}

func TestFailedNotifications(t *testing.T) {
	t.Parallel()
	for status, left := range map[int]int{http.StatusNotFound: 0, http.StatusGone: 0, http.StatusInternalServerError: 1} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			t.Parallel()
			e, c := notifying(t)
			e.push.answer("laptop", status)
			e.deliver("1", "Release Secret-Subject", "x")
			e.sync()
			e.expect("Sender Person / Release Secret-Subject")
			if n := len(c.subscriptions()); n != left {
				t.Errorf("%d browsers left, want %d", n, left)
			}
			// The look ended normally, and nothing is sent again.
			var boxes gen.MailboxList
			c.call(http.MethodGet, "/v1/mailboxes", nil, http.StatusOK, &boxes)
			if boxes.Items[0].ErrorCode != nil || boxes.Items[0].LastSyncedAt == nil {
				t.Errorf("the look: %+v", boxes.Items[0])
			}
			e.sync()
			e.expect()

			var data metricdata.ResourceMetrics
			if err := e.metrics.Collect(t.Context(), &data); err != nil {
				t.Fatal(err)
			}
			collected, err := json.Marshal(data)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(collected), "mail_manager.notifications") {
				t.Error("no counter of notifications")
			}
			keys := e.push.receivers["/send/laptop"]
			for _, private := range []string{
				"Secret-Subject", "Sender Person", "sender@example.net", "example.com/send", vapidKey,
				base64.RawURLEncoding.EncodeToString(keys.auth), base64.RawURLEncoding.EncodeToString(keys.key.PublicKey().Bytes()),
			} {
				if strings.Contains(e.logs.String(), private) || strings.Contains(string(collected), private) {
					t.Errorf("logs or metrics hold %q", private)
				}
			}
		})
	}
}

func TestNotificationsAfterTheSignInAndTheAllowList(t *testing.T) {
	t.Parallel()
	e, c := notifying(t)
	e.clock.Advance(20000 * 3600e9)
	c.call(http.MethodGet, "/v1/me", nil, http.StatusUnauthorized, nil)
	e.deliver("1", "Release v2", "x")
	e.sync()
	e.expect("Sender Person / Release v2")

	if _, err := e.admin.Exec(t.Context(), "UPDATE users SET email = 'gone@example.com'"); err != nil {
		t.Fatal(err)
	}
	e.deliver("2", "Release v3", "x")
	e.sync()
	e.expect()
}

func TestPushSubscriptions(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c, other := e.signIn(ada), e.signIn(grace)
	var me gen.Me
	c.call(http.MethodGet, "/v1/me", nil, http.StatusOK, &me)
	if me.PushPublicKey == nil || len(*me.PushPublicKey) != 87 {
		t.Fatalf("public key: %v", me.PushPublicKey)
	}

	input := e.push.subscription("laptop")
	var first, again gen.PushSubscription
	c.call(http.MethodPost, "/v1/push-subscriptions", input, http.StatusCreated, &first)
	sum := sha256.Sum256([]byte(endpoint("laptop")))
	if first.Label != "Firefox, Linux" || first.Fingerprint != hex.EncodeToString(sum[:]) {
		t.Errorf("%+v", first)
	}
	input["label"] = "Chrome, Windows"
	c.call(http.MethodPost, "/v1/push-subscriptions", input, http.StatusCreated, &again)
	if again.Id != first.Id || again.Label != "Chrome, Windows" {
		t.Errorf("replaced: %+v", again)
	}
	list := c.request(http.MethodGet, "/v1/push-subscriptions", nil)
	for _, private := range []string{"example.com/send", input["auth"].(string), input["p256dh"].(string)} {
		if strings.Contains(list.Body.String(), private) {
			t.Errorf("the list holds %q", private)
		}
	}

	// The same browser of another person has an entry of its own.
	other.call(http.MethodPost, "/v1/push-subscriptions", input, http.StatusCreated, nil)
	if n := len(c.subscriptions()); n != 1 {
		t.Errorf("%d browsers", n)
	}
	other.call(http.MethodDelete, "/v1/push-subscriptions/"+first.Id.String(), nil, http.StatusNotFound, nil)
	c.call(http.MethodDelete, "/v1/push-subscriptions/"+uuid.NewString(), nil, http.StatusNotFound, nil)

	for i := range 9 {
		c.subscribe(fmt.Sprint(i))
	}
	var problem gen.Problem
	c.call(http.MethodPost, "/v1/push-subscriptions", e.push.subscription("eleventh"), http.StatusConflict, &problem)
	if problem.Code != gen.ProblemCodePushSubscriptionLimit {
		t.Errorf("code %s", problem.Code)
	}
	// An entry that exists can still be replaced.
	c.call(http.MethodPost, "/v1/push-subscriptions", input, http.StatusCreated, nil)
	c.call(http.MethodDelete, "/v1/push-subscriptions/"+first.Id.String(), nil, http.StatusNoContent, nil)
	if n := len(c.subscriptions()); n != 9 {
		t.Errorf("%d browsers", n)
	}

	for name, change := range map[string]map[string]any{
		"plain HTTP":       {"endpoint": "http://example.com/a"},
		"another port":     {"endpoint": "https://example.com:8443/a"},
		"no host":          {"endpoint": "https:///a"},
		"a user":           {"endpoint": "https://u:p@example.com/a"}, //nolint:gosec // Made up.
		"a fragment":       {"endpoint": "https://example.com/a#b"},
		"not ASCII":        {"endpoint": "https://example.com/ä"},
		"a space":          {"endpoint": "https://example.com/a b"},
		"too long":         {"endpoint": "https://example.com/" + strings.Repeat("a", 2048)},
		"no key":           {"p256dh": "AAAA"},
		"no point":         {"p256dh": base64.RawURLEncoding.EncodeToString(append([]byte{4}, make([]byte, 64)...))},
		"a short secret":   {"auth": "AAAA"},
		"no label":         {"label": " "},
		"a long label":     {"label": strings.Repeat("a", 101)},
		"a control in one": {"label": "a\nb"},
	} {
		bad := e.push.subscription("bad")
		for k, v := range change {
			bad[k] = v
		}
		w := c.request(http.MethodPost, "/v1/push-subscriptions", bad)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, w.Code)
		}
		for k, v := range change {
			if text := v.(string); len(text) > 3 && strings.Contains(w.Body.String(), text) {
				t.Errorf("%s: the answer repeats the %s", name, k)
			}
		}
	}

	anonymous := &browser{e: e, origin: appURL}
	foreign := &browser{e: e, cookies: c.cookies, origin: "https://evil.example.org"}
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/v1/push-subscriptions"},
		{http.MethodPost, "/v1/push-subscriptions"},
		{http.MethodDelete, "/v1/push-subscriptions/" + uuid.NewString()},
	} {
		if w := anonymous.request(r.method, r.path, nil); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a session: %d", r.method, r.path, w.Code)
		}
		if w := foreign.request(r.method, r.path, nil); r.method != http.MethodGet && w.Code != http.StatusForbidden {
			t.Errorf("%s %s from a foreign origin: %d", r.method, r.path, w.Code)
		}
	}

	c.call(http.MethodDelete, "/v1/me", nil, http.StatusNoContent, nil)
	// Only the one of the other person is left.
	if n := e.count("SELECT count(*) FROM push_subscriptions"); n != 1 {
		t.Errorf("%d rows after the account was deleted", n)
	}
}

func TestPushIsOff(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{noPush: true})
	c := e.signIn(ada)
	var me gen.Me
	c.call(http.MethodGet, "/v1/me", nil, http.StatusOK, &me)
	if me.PushPublicKey != nil {
		t.Error("a public key without a key")
	}
	var problem gen.Problem
	c.call(http.MethodPost, "/v1/push-subscriptions", e.push.subscription("laptop"), http.StatusConflict, &problem)
	if problem.Code != gen.ProblemCodePushOff {
		t.Errorf("code %s", problem.Code)
	}
	c.rule(map[string]any{"subject": "Release", "notify": true})
	c.connectMailbox()
	e.drain()
	e.deliver("1", "Release", "x")
	e.sync()
	e.expect()
}
