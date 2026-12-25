// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"crypto/ecdh"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/seal"
	"github.com/ostendorf-cloud/mail-manager/internal/secret"
)

// The defaults of the settings of the service.
const (
	DefaultSessionTTL   = 7 * 24 * time.Hour
	DefaultDBWait       = time.Minute
	DefaultSyncInterval = 15 * time.Minute
	// DefaultAIDailyMessages is the most mails of one person the model sees in a day.
	DefaultAIDailyMessages = 300
)

// Database holds what the migration and the server need to reach PostgreSQL.
type Database struct {
	URL secret.String
	// Wait is how long the start waits for the database.
	Wait time.Duration
}

// Push holds what web push needs. An empty PrivateKey means that notifications are off.
type Push struct {
	// PrivateKey is the VAPID key, 32 bytes in the Base64 URL form without padding.
	PrivateKey secret.String
	// Subject is the mailto: or https: address that the push services may contact.
	Subject string
}

// AI says which model is asked. An empty BaseURL means that no mail goes to a model.
type AI struct {
	BaseURL string
	Model   string
	Key     secret.String
	// DailyMessages is the most mails of one person and day.
	DailyMessages int
}

// Service holds the settings that only the server needs.
type Service struct {
	Database Database
	// PublicURL is the address of the API, without a path or a final slash.
	PublicURL string
	// AppURL is the address of the web app, which is also the allowed origin.
	AppURL string
	// AllowedHosts are the values of the Host header that are answered.
	AllowedHosts []string
	// InsecureCookies is set for plain HTTP on a loopback address.
	InsecureCookies  bool
	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret secret.String
	AllowedEmails    []string
	EncryptionKey    []byte
	SessionTTL       time.Duration
	// TrustedProxyHeader names the header with the address of the client, set by a proxy.
	TrustedProxyHeader string
	// SyncInterval is the time between two looks for new mail.
	SyncInterval time.Duration
	// PrivateMailHosts are mail servers that may have an internal address.
	PrivateMailHosts []string
	// MailRoots are the system certificate authorities and those of MAIL_CA_FILE, nil for the
	// system ones alone.
	MailRoots *x509.CertPool
	AI        AI
	Push      Push
}

type reader struct {
	getenv Getenv
	errs   []error
}

func (r *reader) value(name string) string {
	v, _ := r.getenv(Prefix + name)
	return v
}

func (r *reader) fail(name, format string, args ...any) {
	r.errs = append(r.errs, fmt.Errorf("%s%s: "+format, append([]any{Prefix, name}, args...)...))
}

func (r *reader) required(name string) string {
	v := r.value(name)
	if v == "" {
		r.fail(name, "is required")
	}
	return v
}

// secret reads a required secret from the variable or from the file that <name>_FILE names.
func (r *reader) secret(name string) secret.String {
	value := r.optionalSecret(name)
	if value == "" {
		r.fail(name, "is required")
	}
	return value
}

// optionalSecret reads a secret that may be missing.
func (r *reader) optionalSecret(name string) secret.String {
	value, file := r.value(name), r.value(name+"_FILE")
	switch {
	case value != "" && file != "":
		r.fail(name, "set it or %s%s_FILE, not both", Prefix, name)
	case file != "":
		content, err := os.ReadFile(file) //nolint:gosec // The operator names the file.
		if err != nil {
			r.fail(name+"_FILE", "%v", err)
			break
		}
		value = strings.TrimRight(string(content), "\r\n")
	}
	return secret.String(value)
}

// model reads the settings of the model. There is no default address.
func (r *reader) model() AI {
	s := AI{BaseURL: r.value("AI_BASE_URL"), Model: r.value("AI_MODEL"), DailyMessages: DefaultAIDailyMessages}
	if s.BaseURL == "" {
		return s
	}
	s.Key = r.optionalSecret("AI_API_KEY")
	if s.Model == "" {
		r.fail("AI_MODEL", "is required with %sAI_BASE_URL", Prefix)
	}
	// The address can hold a password, so no error repeats it.
	if u, err := url.Parse(s.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		r.fail("AI_BASE_URL", "want an address such as https://llm.example.com/v1")
	}
	if v := r.value("AI_DAILY_MESSAGES"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 100000 {
			r.fail("AI_DAILY_MESSAGES", "want a number from 0 to 100000, got %q", v)
		}
		s.DailyMessages = n
	}
	return s
}

// push reads the settings of web push: both or none. No error repeats the key.
func (r *reader) push() Push {
	// optionalSecret reports a key that is set twice or whose file cannot be read.
	before := len(r.errs)
	key := r.optionalSecret("VAPID_PRIVATE_KEY")
	unread := len(r.errs) > before
	subject := r.value("VAPID_SUBJECT")
	switch {
	case unread || (key == "" && subject == ""):
		return Push{}
	case key == "":
		r.fail("VAPID_PRIVATE_KEY", "is required with %sVAPID_SUBJECT", Prefix)
		return Push{}
	case subject == "":
		r.fail("VAPID_SUBJECT", "is required with %sVAPID_PRIVATE_KEY", Prefix)
	case !contact(subject):
		r.fail("VAPID_SUBJECT", "want an address such as mailto:user@example.com or https://example.com")
	}
	// The standard and the URL form of Base64, with or without padding.
	text := strings.NewReplacer("+", "-", "/", "_").Replace(strings.TrimRight(strings.TrimSpace(key.Reveal()), "="))
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err == nil {
		_, err = ecdh.P256().NewPrivateKey(raw)
	}
	if err != nil {
		r.fail("VAPID_PRIVATE_KEY", "want a key of 32 bytes in Base64, for example from `openssl rand -base64 32`")
		return Push{}
	}
	return Push{PrivateKey: secret.String(base64.RawURLEncoding.EncodeToString(raw)), Subject: subject}
}

// contact reports whether a push service can use the address to reach the operator.
func contact(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	if u.Scheme == "mailto" {
		return strings.HasPrefix(address, "mailto:") && strings.Contains(u.Opaque, "@")
	}
	return strings.HasPrefix(address, "https://") && u.Host != "" && u.User == nil
}

// LoadAI reads the settings of the model, which is all that the check of a model needs.
func LoadAI(getenv Getenv) (AI, error) {
	r := &reader{getenv: getenv}
	if r.value("AI_BASE_URL") == "" {
		r.fail("AI_BASE_URL", "is required")
	}
	s := r.model()
	return s, errors.Join(r.errs...)
}

// mailRoots adds the authorities of a file to those of the system.
func (r *reader) mailRoots() *x509.CertPool {
	file := r.value("MAIL_CA_FILE")
	if file == "" {
		return nil
	}
	pem, err := os.ReadFile(file) //nolint:gosec // The operator names the file.
	if err != nil {
		r.fail("MAIL_CA_FILE", "%v", err)
		return nil
	}
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pem) {
		r.fail("MAIL_CA_FILE", "holds no certificate in PEM form")
	}
	return pool
}

func (r *reader) list(name string) []string {
	var out []string
	for v := range strings.SplitSeq(r.value(name), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (r *reader) duration(name string, fallback, minimum, maximum time.Duration) time.Duration {
	v := r.value(name)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < minimum || d > maximum {
		r.fail(name, "want a duration from %s to %s, got %q", minimum, maximum, v)
		return fallback
	}
	return d
}

func (r *reader) database() Database {
	return Database{URL: r.secret("DATABASE_URL"), Wait: r.duration("DB_WAIT", DefaultDBWait, 0, time.Hour)}
}

// LoadMigration reads the settings of `migrate`: the URL of the owner of the schema.
func LoadMigration(getenv Getenv) (Database, error) {
	r := &reader{getenv: getenv}
	d := Database{URL: r.secret("MIGRATE_DATABASE_URL"), Wait: r.duration("DB_WAIT", DefaultDBWait, 0, time.Hour)}
	return d, errors.Join(r.errs...)
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

// web reads an address of a web server: scheme and host, nothing else.
func (r *reader) web(name string) *url.URL {
	v := r.required(name)
	if v == "" {
		return &url.URL{}
	}
	u, err := url.Parse(strings.TrimSuffix(v, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil || u.Fragment != "" {
		r.fail(name, "want an address such as https://api.example.com")
		return &url.URL{}
	}
	return u
}

// LoadService reads the settings of the server. The error lists every problem and holds no secret.
func LoadService(getenv Getenv) (Service, error) {
	r := &reader{getenv: getenv}
	s := Service{
		Database:           r.database(),
		OIDCClientID:       r.required("OIDC_CLIENT_ID"),
		OIDCClientSecret:   r.secret("OIDC_CLIENT_SECRET"),
		OIDCIssuer:         r.required("OIDC_ISSUER"),
		SessionTTL:         r.duration("SESSION_TTL", DefaultSessionTTL, time.Minute, 90*24*time.Hour),
		TrustedProxyHeader: r.value("TRUSTED_PROXY_HEADER"),
		SyncInterval:       r.duration("SYNC_INTERVAL", DefaultSyncInterval, time.Minute, 24*time.Hour),
		PrivateMailHosts:   r.list("PRIVATE_MAIL_HOSTS"),
		MailRoots:          r.mailRoots(),
		AI:                 r.model(),
		Push:               r.push(),
	}
	public, app := r.web("PUBLIC_URL"), r.web("APP_URL")
	s.PublicURL, s.AppURL = public.String(), app.String()
	// Plain HTTP sends the session in the clear, so it is for this machine only.
	local := public.Scheme == "http" && loopback(public.Hostname())
	s.InsecureCookies = local
	for name, u := range map[string]*url.URL{"PUBLIC_URL": public, "APP_URL": app} {
		if u.Scheme == "http" && !loopback(u.Hostname()) {
			r.fail(name, "needs https, except on a loopback address")
		}
	}
	if issuer, err := url.Parse(s.OIDCIssuer); s.OIDCIssuer != "" && (err != nil || issuer.Host == "" || (issuer.Scheme != "https" && (issuer.Scheme != "http" || !local))) {
		r.fail("OIDC_ISSUER", "needs https, except while %sPUBLIC_URL is a loopback address", Prefix)
	}
	for e := range strings.SplitSeq(r.value("ALLOWED_EMAILS"), ",") {
		if e = strings.TrimSpace(e); e != "" {
			s.AllowedEmails = append(s.AllowedEmails, e)
		}
	}
	if len(s.AllowedEmails) == 0 {
		r.fail("ALLOWED_EMAILS", "is required: nobody could sign in")
	}
	if public.Host != "" {
		s.AllowedHosts = []string{public.Host}
	}
	for h := range strings.SplitSeq(r.value("ALLOWED_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			if strings.ContainsAny(h, "/ ") {
				r.fail("ALLOWED_HOSTS", "want host names with an optional port, got %q", h)
				continue
			}
			if _, _, err := net.SplitHostPort(h); err != nil {
				h = strings.Trim(h, "[]")
			}
			s.AllowedHosts = append(s.AllowedHosts, h)
		}
	}
	if key := r.secret("SECRETS_ENCRYPTION_KEY"); key != "" {
		parsed, err := seal.ParseKey(key.Reveal())
		if err != nil {
			r.fail("SECRETS_ENCRYPTION_KEY", "%v", err)
		}
		s.EncryptionKey = parsed
	}
	if err := errors.Join(r.errs...); err != nil {
		return Service{}, err
	}
	return s, nil
}
