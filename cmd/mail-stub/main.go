// SPDX-License-Identifier: Elastic-2.0

// Command mail-stub is the mail server and the model of Compose: an IMAP server with sample mails
// and an OpenAI compatible endpoint with fixed answers. It never runs where a real person signs in.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

//go:embed mails
var mails embed.FS

// newsletter is delivered many times, so a mailbox has something to clean up.
//
//go:embed newsletter.eml
var newsletter string

const newsletters = 40

// The senders of the newsletter, taken in turn.
var publishers = []struct{ name, address, host string }{
	{"Trail Weekly", "news@trail.example.com", "trail.example.com"},
	{"Kitchen Letter", "hello@kitchen.example.org", "kitchen.example.org"},
}

// seedNewsletters spreads old mails over the last year. None is newer than a week, so the day page
// does not show them.
func seedNewsletters(s *mailstub.Server) error {
	for i := range newsletters {
		p := publishers[i%len(publishers)]
		received := time.Now().AddDate(0, 0, -7-(newsletters-1-i)*9)
		raw := strings.NewReplacer(
			"{{name}}", p.name, "{{address}}", p.address, "{{host}}", p.host,
			"{{number}}", strconv.Itoa(i+1), "{{date}}", received.Format(time.RFC1123Z),
		).Replace(newsletter)
		if _, err := s.Append(mailstub.Inbox, []byte(raw), received); err != nil {
			return err
		}
	}
	return nil
}

// release is the mail that `deliver` adds: GitHub announces a release.
const release = "From: octocat <notifications@github.com>\nTo: example/project <project@noreply.github.com>\n" +
	"Cc: Subscribed <subscribed@noreply.github.com>\nSubject: [example/project] Release {{number}}\nDate: {{date}}\n" +
	"Message-ID: <example/project/releases/{{number}}@github.com>\n" +
	"List-Id: example/project <project.example.github.com>\nPrecedence: list\nX-GitHub-Reason: subscribed\n" +
	"MIME-Version: 1.0\nContent-Type: text/plain; charset=utf-8\n\nA new release of the repository.\n"

// deliver adds one new mail to the inbox, so a look for new mail finds something.
func deliver(s *mailstub.Server) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		now := time.Now()
		// The time makes each Message-ID new, also after a restart of the stub.
		raw := strings.NewReplacer("{{number}}", strconv.FormatInt(now.UnixNano(), 36), "{{date}}", now.Format(time.RFC1123Z)).Replace(release)
		if _, err := s.Append(mailstub.Inbox, []byte(raw), now); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// ask calls the running stub through its HTTP port.
func ask(httpAddr, method, path string) error {
	_, port, err := net.SplitHostPort(httpAddr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, "http://127.0.0.1:"+port+path, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req) //nolint:gosec // The stub on this machine.
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusNoContent {
		_ = resp.Body.Close()
		return fmt.Errorf("the stub answered %d", resp.StatusCode)
	}
	return resp.Body.Close()
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// The fixed answers: the first whose word is in the subject.
var answers = []struct {
	subject *regexp.Regexp
	answer  map[string]any
}{
	{regexp.MustCompile(`(?i)rechnung|invoice`), map[string]any{"category": "needs_you", "summary": "An invoice of 42.00 EUR is due on January 8.", "action": "none", "folder": 0}},
	{regexp.MustCompile(`(?i)angebot|offer|newsletter`), map[string]any{"category": "newsletter", "summary": "A shop advertises its winter offers.", "action": "archive", "folder": 0}},
	{regexp.MustCompile(`(?i)backup|report`), map[string]any{"category": "automated", "summary": "The nightly backup finished without errors.", "action": "mark_read", "folder": 0}},
}

var subjectLine = regexp.MustCompile(`(?m)^Subject: (.*)$`)

func complete(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
		ResponseFormat struct {
			JSONSchema struct {
				Schema struct {
					Properties map[string]any `json:"properties"`
				} `json:"schema"`
			} `json:"json_schema"`
		} `json:"response_format"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil || len(request.Messages) == 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	subject := ""
	if m := subjectLine.FindStringSubmatch(request.Messages[len(request.Messages)-1].Content); m != nil {
		subject = m[1]
	}
	answer := map[string]any{"category": "info", "summary": "A short message about: " + subject, "action": "archive", "folder": 0}
	for _, a := range answers {
		if a.subject.MatchString(subject) {
			answer = a.answer
			break
		}
	}
	// A request for a reply asks for another object.
	if _, ok := request.ResponseFormat.JSONSchema.Schema.Properties["reply"]; ok {
		answer = map[string]any{"reply": "Hello,\n\nthank you for your mail. Thursday at [...] suits me.\n\nKind regards"}
	}
	content, err := json.Marshal(answer)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(content)}}}})
}

func seed(s *mailstub.Server) error {
	if err := seedNewsletters(s); err != nil {
		return err
	}
	files, err := fs.Glob(mails, "mails/*.eml")
	if err != nil {
		return err
	}
	for i, name := range files {
		raw, err := mails.ReadFile(name)
		if err != nil {
			return err
		}
		// Spread over the last hours, so they belong to today or yesterday.
		received := time.Now().Add(-time.Duration(len(files)-i) * time.Minute)
		if _, err := s.Append(mailstub.Inbox, []byte(strings.ReplaceAll(string(raw), "{{date}}", received.Format(time.RFC1123Z))), received); err != nil {
			return err
		}
	}
	return nil
}

func run() error {
	httpAddr := env("STUB_HTTP_ADDR", ":8091")
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		return ask(httpAddr, http.MethodGet, "/healthz")
	}
	if len(os.Args) > 1 && os.Args[1] == "deliver" {
		return ask(httpAddr, http.MethodPost, "/deliver")
	}
	// The task dev reads the certificate of a running stub with this, the image has no shell.
	if len(os.Args) > 1 && os.Args[1] == "ca" {
		pem, err := os.ReadFile(os.Getenv("STUB_CA_FILE")) //nolint:gosec // The operator of the stub names the file.
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(pem)
		return err
	}
	server, err := mailstub.Start(mailstub.Options{
		Username: env("STUB_USERNAME", "user@example.com"), Password: env("STUB_PASSWORD", "mail-stub-password"),
		Addr: env("STUB_IMAP_ADDR", ":993"), Hosts: strings.Split(env("STUB_HOSTS", "mail-stub,localhost,127.0.0.1"), ","),
	})
	if err != nil {
		return err
	}
	defer server.Close()
	if err := seed(server); err != nil {
		return fmt.Errorf("add the sample mails: %w", err)
	}
	if file := os.Getenv("STUB_CA_FILE"); file != "" {
		if err := os.WriteFile(file, server.CA, 0o644); err != nil { //nolint:gosec // A certificate is public.
			return fmt.Errorf("write the certificate: %w", err)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /v1/chat/completions", complete)
	mux.HandleFunc("POST /deliver", deliver(server))
	httpServer := &http.Server{Addr: httpAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		done, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(done)
	}()
	if err := httpServer.ListenAndServe(); err != http.ErrServerClosed { //nolint:errorlint // The exact value.
		return err
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
