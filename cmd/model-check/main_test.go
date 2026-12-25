// SPDX-License-Identifier: Elastic-2.0

package main

import "testing"

func TestHas(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text, word string
		want       bool
	}{
		{text: "Ich schaue sie mir heute an.", word: "Sie"},
		{text: "Ich schreibe ihnen morgen.", word: "Ihnen"},
		{text: "Kommen Sie gern.", word: "Sie", want: true},
		{text: "Du fehlst.", word: "du"},
		{text: "Du fehlst.", word: "Du", want: true},
		{text: "Leider nicht.", word: "leider", want: true},
		{text: "Am Dienstagabend.", word: "Dienstag"},
		{text: "Die Nummer ist [...].", word: "[...]", want: true},
	} {
		if got := has(tc.text, tc.word); got != tc.want {
			t.Errorf("has(%q, %q) = %t", tc.text, tc.word, got)
		}
	}
}
