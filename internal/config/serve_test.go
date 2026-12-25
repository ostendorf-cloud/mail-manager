// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"encoding/base64"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/mail-manager/internal/config"
)

func complete() map[string]string {
	return map[string]string{ //nolint:gosec // Made up values.
		"MAIL_MANAGER_DATABASE_URL": "postgres://u:hunter2@db/x", "MAIL_MANAGER_PUBLIC_URL": "https://api.example.com/",
		"MAIL_MANAGER_APP_URL": "https://app.example.com", "MAIL_MANAGER_OIDC_ISSUER": "https://id.example.com/realms/x",
		"MAIL_MANAGER_OIDC_CLIENT_ID": "mail-manager", "MAIL_MANAGER_OIDC_CLIENT_SECRET": "s3cret",
		"MAIL_MANAGER_ALLOWED_EMAILS": " a@example.com, b@example.com ", "MAIL_MANAGER_SECRETS_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString(make([]byte, 32)),
	}
}

func load(env map[string]string) (config.Service, error) {
	return config.LoadService(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
}

func TestLoadService(t *testing.T) {
	t.Parallel()
	got, err := load(complete())
	if err != nil {
		t.Fatal(err)
	}
	if got.PublicURL != "https://api.example.com" || got.InsecureCookies {
		t.Errorf("public URL = %q, insecure %v", got.PublicURL, got.InsecureCookies)
	}
	if diff := cmp.Diff([]string{"a@example.com", "b@example.com"}, got.AllowedEmails); diff != "" {
		t.Errorf("emails:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"api.example.com"}, got.AllowedHosts); diff != "" {
		t.Errorf("hosts:\n%s", diff)
	}
	if printed := fmt.Sprintf("%v %+v", got, got.Database); strings.Contains(printed, "hunter2") || strings.Contains(printed, "s3cret") {
		t.Errorf("a secret is printed: %s", printed)
	}
}

func TestLoadServiceReadsSecretFiles(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(file, []byte("from-a-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := complete()
	delete(env, "MAIL_MANAGER_OIDC_CLIENT_SECRET")
	env["MAIL_MANAGER_OIDC_CLIENT_SECRET_FILE"] = file
	got, err := load(env)
	if err != nil || got.OIDCClientSecret.Reveal() != "from-a-file" {
		t.Errorf("secret from the file: %v", err)
	}
}

func TestLoadServiceRefuses(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]map[string]string{
		"MAIL_MANAGER_DATABASE_URL":           {"MAIL_MANAGER_DATABASE_URL": ""},
		"MAIL_MANAGER_PUBLIC_URL":             {"MAIL_MANAGER_PUBLIC_URL": "http://api.example.com"},
		"MAIL_MANAGER_APP_URL":                {"MAIL_MANAGER_APP_URL": "https://app.example.com/mail"},
		"MAIL_MANAGER_OIDC_ISSUER":            {"MAIL_MANAGER_OIDC_ISSUER": "http://id.example.com"},
		"MAIL_MANAGER_ALLOWED_EMAILS":         {"MAIL_MANAGER_ALLOWED_EMAILS": " , "},
		"MAIL_MANAGER_SECRETS_ENCRYPTION_KEY": {"MAIL_MANAGER_SECRETS_ENCRYPTION_KEY": "c2hvcnQ="}, //nolint:gosec // Made up.
		"MAIL_MANAGER_SESSION_TTL":            {"MAIL_MANAGER_SESSION_TTL": "1s"},
		"MAIL_MANAGER_OIDC_CLIENT_SECRET":     {"MAIL_MANAGER_OIDC_CLIENT_SECRET_FILE": "/does/not/matter"},
	} {
		env := complete()
		maps.Copy(env, change)
		_, err := load(env)
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%v: error = %v, want one that names %s", change, err, name)
		}
	}
	local := complete()
	local["MAIL_MANAGER_PUBLIC_URL"], local["MAIL_MANAGER_APP_URL"] = "http://localhost:8080", "http://127.0.0.1:3000"
	local["MAIL_MANAGER_OIDC_ISSUER"] = "http://oidc-stub:8090"
	if got, err := load(local); err != nil || !got.InsecureCookies {
		t.Errorf("loopback: %v", err)
	}
}

func TestLoadServiceModel(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, []byte("from-a-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Without an address no mail goes to a model, and the other settings are not read.
	env := complete()
	env["MAIL_MANAGER_AI_DAILY_MESSAGES"] = "x"
	if got, err := load(env); err != nil || got.AI.BaseURL != "" || got.SyncInterval != 15*time.Minute {
		t.Errorf("off: %+v %v", got.AI, err)
	}
	env = complete()
	maps.Copy(env, map[string]string{
		"MAIL_MANAGER_AI_BASE_URL": "http://10.0.0.5:11434/v1", "MAIL_MANAGER_AI_MODEL": "local",
		"MAIL_MANAGER_AI_API_KEY_FILE": file, "MAIL_MANAGER_AI_DAILY_MESSAGES": "0",
		"MAIL_MANAGER_PRIVATE_MAIL_HOSTS": "mail.internal, mail-stub", "MAIL_MANAGER_SYNC_INTERVAL": "1h",
	})
	got, err := load(env)
	if err != nil {
		t.Fatal(err)
	}
	if got.AI.Model != "local" || got.AI.Key.Reveal() != "from-a-file" || got.AI.DailyMessages != 0 || got.SyncInterval != time.Hour {
		t.Errorf("%+v", got.AI)
	}
	if diff := cmp.Diff([]string{"mail.internal", "mail-stub"}, got.PrivateMailHosts); diff != "" {
		t.Errorf("hosts:\n%s", diff)
	}
	if strings.Contains(fmt.Sprintf("%v %+v", got, got.AI), "from-a-file") {
		t.Error("the key is printed")
	}
}

func TestLoadServiceRefusesModelSettings(t *testing.T) {
	t.Parallel()
	base := map[string]string{"MAIL_MANAGER_AI_BASE_URL": "https://llm.example.com/v1", "MAIL_MANAGER_AI_MODEL": "m"}
	for _, tc := range []struct{ name, value string }{
		{"MAIL_MANAGER_AI_MODEL", ""},
		{"MAIL_MANAGER_AI_BASE_URL", "ftp://llm.example.com"},
		{"MAIL_MANAGER_AI_BASE_URL", "https://user:hunter2@llm.example.com"}, //nolint:gosec // Made up.
		{"MAIL_MANAGER_AI_DAILY_MESSAGES", "-1"},
		{"MAIL_MANAGER_AI_DAILY_MESSAGES", "many"},
		{"MAIL_MANAGER_SYNC_INTERVAL", "1s"},
		{"MAIL_MANAGER_MAIL_CA_FILE", "/does/not/exist"},
	} {
		env := complete()
		maps.Copy(env, base)
		env[tc.name] = tc.value
		_, err := load(env)
		if err == nil || !strings.Contains(err.Error(), tc.name) || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s=%q: error = %v, want one that names it", tc.name, tc.value, err)
		}
	}
}

// vapidKey is the number 1, a valid key for tests only.
const vapidKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAE" //nolint:gosec // Made up.

func TestLoadServicePush(t *testing.T) {
	t.Parallel()
	off, err := load(complete())
	if err != nil || off.Push != (config.Push{}) {
		t.Fatalf("without settings: %v %v", off.Push, err)
	}
	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, []byte(vapidKey+"=\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, settings := range map[string]map[string]string{
		"URL form":         {"MAIL_MANAGER_VAPID_PRIVATE_KEY": vapidKey, "MAIL_MANAGER_VAPID_SUBJECT": "mailto:user@example.com"},
		"standard, padded": {"MAIL_MANAGER_VAPID_PRIVATE_KEY": vapidKey + "=", "MAIL_MANAGER_VAPID_SUBJECT": "https://example.com/contact"},
		"read from a file": {"MAIL_MANAGER_VAPID_PRIVATE_KEY_FILE": file, "MAIL_MANAGER_VAPID_SUBJECT": "mailto:user@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := complete()
			maps.Copy(env, settings)
			got, err := load(env)
			if err != nil {
				t.Fatal(err)
			}
			if got.Push.PrivateKey.Reveal() != vapidKey || got.Push.Subject != settings["MAIL_MANAGER_VAPID_SUBJECT"] {
				t.Errorf("push settings: subject %q", got.Push.Subject)
			}
			if printed := fmt.Sprintf("%v %+v %#v", got.Push, got.Push, got.Push); strings.Contains(printed, vapidKey) {
				t.Errorf("the key is printed: %s", printed)
			}
		})
	}
}

func TestLoadServiceRefusesPushSettings(t *testing.T) {
	t.Parallel()
	const subject = "mailto:user@example.com"
	zero := base64.StdEncoding.EncodeToString(make([]byte, 32))
	short := base64.StdEncoding.EncodeToString([]byte("too short"))
	for name, tc := range map[string]struct{ key, subject, want string }{
		"only the key":     {vapidKey, "", "MAIL_MANAGER_VAPID_SUBJECT"},
		"only the subject": {"", subject, "MAIL_MANAGER_VAPID_PRIVATE_KEY"},
		"not Base64":       {"not a key!", subject, "MAIL_MANAGER_VAPID_PRIVATE_KEY"},
		"too short":        {short, subject, "MAIL_MANAGER_VAPID_PRIVATE_KEY"},
		"zero":             {zero, subject, "MAIL_MANAGER_VAPID_PRIVATE_KEY"},
		"no scheme":        {vapidKey, "user@example.com", "MAIL_MANAGER_VAPID_SUBJECT"},
		"plain HTTP":       {vapidKey, "http://example.com", "MAIL_MANAGER_VAPID_SUBJECT"},
		"empty mailto":     {vapidKey, "mailto:", "MAIL_MANAGER_VAPID_SUBJECT"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := complete()
			env["MAIL_MANAGER_VAPID_PRIVATE_KEY"], env["MAIL_MANAGER_VAPID_SUBJECT"] = tc.key, tc.subject
			_, err := load(env)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want one about %s", err, tc.want)
			}
			if tc.key != "" && strings.Contains(err.Error(), tc.key) {
				t.Errorf("the error repeats the key: %v", err)
			}
		})
	}
}
