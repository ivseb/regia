package clip

import "testing"

func TestClip(t *testing.T) {
	cases := []struct{ got, want string }{
		{Runes("perché", 5), "perch"},
		{Runes("abc", 5), "abc"},
		{TrimmedRunes("  città  ", 4), "citt"},
		{TrimmedRunes("  sì  ", 4), "sì"},
		{Ellipsis("perché no", 6), "perché…"},
		{Ellipsis("breve", 6), "breve"},
		{Bytes("abcdef", 3), "abc"},
	}
	for i, c := range cases {
		if c.got != c.want {
			t.Errorf("caso %d: %q, atteso %q", i, c.got, c.want)
		}
	}
}
