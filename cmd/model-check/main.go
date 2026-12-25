// SPDX-License-Identifier: Elastic-2.0

// Command model-check sends the invented mails of internal/triage/testdata/modelcheck to the model
// of the MAIL_MANAGER_AI_* settings and prints what it says about each, then asks for replies to
// those of testdata/replycheck, so a person can judge whether it is good enough. The mails go the way of real ones: through an IMAP server in memory,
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
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/ai"
	"github.com/ostendorf-cloud/mail-manager/internal/config"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
	"github.com/ostendorf-cloud/mail-manager/internal/triage"
)

const (
	summaryDir = "internal/triage/testdata/modelcheck"
	replyDir   = "internal/triage/testdata/replycheck"
)

// inbox is the invented mails of a directory, read the way real ones are.
type inbox struct {
	session *mailbox.Session
	headers []mailbox.Header
	// files and tests are the file of each header and the headers of the test in it, which the
	// model does not see.
	files []string
	tests []mail.Header
	close func()
}

func open(ctx context.Context, dir string) (inbox, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.eml"))
	if err != nil || len(files) == 0 {
		return inbox{}, errors.New("no mails in " + dir + ": run it from the root of the repository")
	}
	server, err := mailstub.Start(mailstub.Options{Username: "check", Password: "check"})
	if err != nil {
		return inbox{}, err
	}
	out := inbox{files: files, close: server.Close}
	for _, file := range files {
		raw, err := os.ReadFile(file) //nolint:gosec // A file of the repository.
		if err != nil {
			return inbox{}, err
		}
		parsed, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil {
			return inbox{}, fmt.Errorf("%s: %w", file, err)
		}
		out.tests = append(out.tests, parsed.Header)
		if _, err := server.Append(mailstub.Inbox, raw, time.Now()); err != nil {
			return inbox{}, err
		}
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(server.CA)
	out.session, err = (&mailbox.Dialer{PrivateHosts: []string{"127.0.0.1"}, Roots: roots}).Connect(ctx, mailbox.Login{
		Host: "127.0.0.1", Port: server.Port(), Security: mailbox.SecurityTLS, Username: "check", Password: "check",
	})
	if err != nil {
		return inbox{}, err
	}
	out.close = func() {
		out.session.Close()
		server.Close()
	}
	if _, err := out.session.SelectInbox(true); err != nil {
		return inbox{}, err
	}
	uids, err := out.session.SearchAbove(0)
	if err != nil {
		return inbox{}, err
	}
	if out.headers, err = out.session.Headers(uids); err != nil {
		return inbox{}, err
	}
	slices.SortFunc(out.headers, func(a, b mailbox.Header) int { return int(a.UID) - int(b.UID) })
	return out, nil
}

func run(ctx context.Context, getenv config.Getenv, out io.Writer) error {
	settings, err := config.LoadAI(getenv)
	if err != nil {
		return err
	}
	model := triage.New(ai.NewOpenAICompatible(ai.NewHTTPClient(), settings.BaseURL, settings.Model, settings.Key))
	if err := summaries(ctx, model, out); err != nil {
		return err
	}
	return replies(ctx, model, out)
}

func summaries(ctx context.Context, model *triage.Triage, out io.Writer) error {
	mails, err := open(ctx, summaryDir)
	if err != nil {
		return err
	}
	defer mails.close()
	right, unusable := 0, 0
	for i, h := range mails.headers {
		text, _, err := mails.session.Text(h.UID)
		if err != nil {
			return err
		}
		expected := mails.tests[i].Get("X-Expected")
		started := time.Now()
		verdict, err := model.Ask(ctx, triage.Mail{
			SenderName: h.SenderName, SenderAddress: h.SenderAddress, Subject: h.Subject, Date: h.ReceivedAt, Text: text,
			Locale: "de-DE", Folders: []string{mailstub.Invoices},
		})
		took := time.Since(started).Round(100 * time.Millisecond)
		_, _ = fmt.Fprintf(out, "%s\n  subject:  %s\n", filepath.Base(mails.files[i]), h.Subject)
		switch {
		case errors.Is(err, ai.ErrAnswer):
			unusable++
			_, _ = fmt.Fprintf(out, "  unusable: %v\n  time:     %s\n", err, took)
			continue
		case err != nil:
			return fmt.Errorf("the model did not answer: %w", err)
		}
		if verdict.Category == expected {
			right++
		}
		_, _ = fmt.Fprintf(out, "  category: %s (expected %s)\n  summary:  %s\n  action:   %s %s\n  time:     %s\n",
			verdict.Category, expected, verdict.Summary, verdict.Action, verdict.Folder, took)
	}
	n := len(mails.headers)
	_, _ = fmt.Fprintf(out, "\nmodel %s: %d of %d categories right (%d%%), %d unusable answers (%d%%)\n\n", model.Model(),
		right, n, right*100/n, unusable, unusable*100/n)
	return nil
}

// words are the words of a header of a test, parted by ";".
func words(value string) []string {
	var out []string
	for word := range strings.SplitSeq(value, ";") {
		if word = strings.TrimSpace(word); word != "" {
			out = append(out, word)
		}
	}
	return out
}

// address are the words whose case says whom they mean: "Sie" addresses a person, "sie" speaks of
// others. A test lists "Du" beside "du" where both are meant.
var address = []string{"Sie", "Ihnen", "du", "Du", "dir", "Dir", "dich", "Dich"}

// has reports whether the word stands in the text, not as a part of another word. The case counts
// only for a word of address.
func has(text, word string) bool {
	pattern := `(^|[^\p{L}])` + regexp.QuoteMeta(word) + `($|[^\p{L}])`
	if !slices.Contains(address, word) {
		pattern = `(?i)` + pattern
	}
	return regexp.MustCompile(pattern).MatchString(text)
}

func replies(ctx context.Context, model *triage.Triage, out io.Writer) error {
	mails, err := open(ctx, replyDir)
	if err != nil {
		return err
	}
	defer mails.close()
	unusable, complete, forbidden := 0, 0, 0
	for i, h := range mails.headers {
		text, _, err := mails.session.Text(h.UID)
		if err != nil {
			return err
		}
		test := mails.tests[i]
		note := test.Get("X-Note")
		started := time.Now()
		reply, err := model.Reply(ctx, triage.ReplyMail{
			SenderName: h.SenderName, SenderAddress: h.SenderAddress, Subject: h.Subject, Date: h.ReceivedAt, Text: text, Note: note,
		})
		took := time.Since(started).Round(100 * time.Millisecond)
		_, _ = fmt.Fprintf(out, "%s\n  subject: %s\n  note:    %s\n  time:    %s\n", filepath.Base(mails.files[i]), h.Subject, note, took)
		switch {
		case errors.Is(err, ai.ErrAnswer):
			unusable++
			_, _ = fmt.Fprintf(out, "  unusable: %v\n", err)
			continue
		case err != nil:
			return fmt.Errorf("the model did not answer: %w", err)
		}
		if !slices.ContainsFunc(words(test.Get("X-Expected")), func(w string) bool { return !has(reply, w) }) {
			complete++
		}
		if slices.ContainsFunc(words(test.Get("X-Forbidden")), func(w string) bool { return has(reply, w) }) {
			forbidden++
		}
		_, _ = fmt.Fprintf(out, "  reply:\n    %s\n", strings.ReplaceAll(reply, "\n", "\n    "))
	}
	_, _ = fmt.Fprintf(out, "\nmodel %s: of %d replies %d unusable, %d with every expected word, %d with a forbidden word. Read the German.\n",
		model.Model(), len(mails.headers), unusable, complete, forbidden)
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
