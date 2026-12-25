// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

func TestDeliverAddsANewMailEachTime(t *testing.T) {
	t.Parallel()
	server, err := mailstub.Start(mailstub.Options{Username: "user@example.com", Password: "mail-stub-password"}) //nolint:gosec // Made up.
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /deliver", deliver(server))
	running := httptest.NewServer(mux)
	defer running.Close()
	for i := 1; i <= 2; i++ {
		if err := ask(running.Listener.Addr().String(), http.MethodPost, "/deliver"); err != nil {
			t.Fatal(err)
		}
		if n := server.Count(mailstub.Inbox); n != i {
			t.Fatalf("%d mails after %d calls", n, i)
		}
	}
	if err := ask(running.Listener.Addr().String(), http.MethodPost, "/elsewhere"); err == nil {
		t.Error("a refused call is no error")
	}
}
