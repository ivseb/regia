package discovery

import (
	"strings"
	"testing"
)

func TestSourceContentValidation(t *testing.T) {
	for _, tc := range []struct {
		kind, title, text string
		want              bool
	}{
		{"interview", "A", "", true},
		{"interview", "A", "   ", false},
		{"note", "A", "", false},
		{"document", "A", "B", true},
		{"minutes", "A", "B", true},
		{"note", "A", strings.Repeat("x", maxSourceText+1), false},
		{"note", strings.Repeat("x", 241), "B", false},
		{"other", "A", "B", false},
	} {
		in := &discoveryRequest{Kind: tc.kind, Title: tc.title, Text: tc.text}
		if validSource(in) != tc.want {
			t.Errorf("%s (title %d, text %d): want %t", tc.kind, len(tc.title), len(tc.text), tc.want)
		}
	}
}
