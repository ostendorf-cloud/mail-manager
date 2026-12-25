// SPDX-License-Identifier: Elastic-2.0

// Command oidc-stub is the OpenID provider of Compose and of the chart test. It signs in one
// configured person without asking, so it never runs where a real person signs in.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/oidcstub"
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := env("STUB_LISTEN_ADDR", ":8090")
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := healthcheck(addr); err != nil {
			log.Fatal(err)
		}
		return
	}
	stub, err := oidcstub.New(oidcstub.Options{
		Issuer:       env("STUB_ISSUER", "http://127.0.0.1:8090"),
		BrowserURL:   env("STUB_BROWSER_URL", ""),
		ClientID:     env("STUB_CLIENT_ID", "mail-manager-local"),
		ClientSecret: env("STUB_CLIENT_SECRET", "mail-manager-local-secret"),
		RedirectURLs: strings.Split(env("STUB_REDIRECT_URLS", "http://localhost:8080/v1/auth/callback"), ","),
		Claims: map[string]any{
			"sub": "local-user", "email": env("STUB_EMAIL", "user@example.com"),
			"email_verified": true, "name": env("STUB_NAME", "Local User"),
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Addr: addr, Handler: stub.Handler(), ReadHeaderTimeout: 5 * time.Second}
	context.AfterFunc(ctx, func() { _ = server.Close() })
	if err := server.ListenAndServe(); err != nil && ctx.Err() == nil {
		stop()
		log.Fatal(err) //nolint:gocritic // stop has run.
	}
}

func healthcheck(addr string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/.well-known/openid-configuration", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}
