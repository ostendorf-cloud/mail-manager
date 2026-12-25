// SPDX-License-Identifier: Elastic-2.0

// Command model-check sends the invented mails of internal/triage/testdata/modelcheck to the model
// of the MAIL_MANAGER_AI_* settings and prints what it says about each, so a person can judge
// whether it is good enough. The mails go the way of real ones: through an IMAP server in memory,
// the reader of the mailbox and the request of the server.
package main

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/ai"
	"github.com/ostendorf-cloud/mail-manager/internal/config"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
	"github.com/ostendorf-cloud/mail-manager/internal/triage"
)

const dir = "internal/triage/testdata/modelcheck"

func run(ctx context.Context, getenv config.Getenv, out io.Writer) error {
	settings, err := config.LoadAI(getenv)
	if err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.eml"))
	if err != nil || len(files) == 0 {
		return errors.New("no mails in " + dir + ": run it from the root of the repository")
	}
	server, err := mailstub.Start(mailstub.Options{Username: "check", Password: "check"})
	if err != nil {
		return err
	}
	defer server.Close()
	expected := make([]string, len(files))
	for i, file := range files {
		raw, err := os.ReadFile(file) //nolint:gosec // A file of the repository.
		if err != nil {
			return err
		}
		parsed, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		expected[i] = parsed.Header.Get("X-Expected")
		if _, err := server.Append(mailstub.Inbox, raw, time.Now()); err != nil {
			return err
		}
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(server.CA)
	session, err := (&mailbox.Dialer{PrivateHosts: []string{"127.0.0.1"}, Roots: roots}).Connect(ctx, mailbox.Login{
		Host: "127.0.0.1", Port: server.Port(), Security: mailbox.SecurityTLS, Username: "check", Password: "check",
	})
	if err != nil {
		return err
	}
	defer session.Close()
	if _, err := session.SelectInbox(true); err != nil {
		return err
	}
	uids, err := session.SearchAbove(0)
	if err != nil {
		return err
	}
	headers, err := session.Headers(uids)
	if err != nil {
		return err
	}
	slices.SortFunc(headers, func(a, b mailbox.Header) int { return int(a.UID) - int(b.UID) })

	model := triage.New(ai.NewOpenAICompatible(ai.NewHTTPClient(), settings.BaseURL, settings.Model, settings.Key))
	right, unusable := 0, 0
	for i, h := range headers {
		text, _, err := session.Text(h.UID)
		if err != nil {
			return err
		}
		started := time.Now()
		verdict, err := model.Ask(ctx, triage.Mail{
			SenderName: h.SenderName, SenderAddress: h.SenderAddress, Subject: h.Subject, Date: h.ReceivedAt, Text: text,
			Locale: "de-DE", Folders: []string{mailstub.Invoices},
		})
		took := time.Since(started).Round(100 * time.Millisecond)
		_, _ = fmt.Fprintf(out, "%s\n  subject:  %s\n", filepath.Base(files[i]), h.Subject)
		switch {
		case errors.Is(err, ai.ErrAnswer):
			unusable++
			_, _ = fmt.Fprintf(out, "  unusable: %v\n  time:     %s\n", err, took)
			continue
		case err != nil:
			return fmt.Errorf("the model did not answer: %w", err)
		}
		if verdict.Category == expected[i] {
			right++
		}
		_, _ = fmt.Fprintf(out, "  category: %s (expected %s)\n  summary:  %s\n  action:   %s %s\n  time:     %s\n",
			verdict.Category, expected[i], verdict.Summary, verdict.Action, verdict.Folder, took)
	}
	_, _ = fmt.Fprintf(out, "\nmodel %s: %d of %d categories right (%d%%), %d unusable answers (%d%%)\n", settings.Model,
		right, len(headers), right*100/len(headers), unusable, unusable*100/len(headers))
	return nil
}

func execute() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return run(ctx, os.LookupEnv, os.Stdout)
}

func main() {
	if err := execute(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "model-check:", err)
		os.Exit(1)
	}
}
