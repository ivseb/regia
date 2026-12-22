package release

import (
	"strings"
	"testing"
)

func TestInvalidKeyField(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	for _, c := range []struct {
		name string
		key  ArtifactKey
		want string
	}{
		{"valida", ArtifactKey{Version: "1.0", Digest: "d", Commit: "c"}, ""},
		{"versione vuota", ArtifactKey{}, "version"},
		{"versione con spazi", ArtifactKey{Version: " 1.0"}, "version"},
		{"digest troppo lungo", ArtifactKey{Version: "1.0", Digest: long(257)}, "digest"},
		{"commit troppo lungo", ArtifactKey{Version: "1.0", Commit: long(161)}, "commit"},
	} {
		if got := invalidKeyField(c.key); got != c.want {
			t.Errorf("%s: campo %q, atteso %q", c.name, got, c.want)
		}
	}
}

func TestSourceMismatchField(t *testing.T) {
	for _, c := range []struct {
		mismatch []bool
		want     string
	}{
		{[]bool{false, false, false}, ""},
		{[]bool{true, false, false}, "source_version"},
		{[]bool{false, true, false}, "source_digest"},
		{[]bool{false, false, true}, "source_commit"},
		{[]bool{false, true, true}, "version"},
	} {
		if got := sourceMismatchField(c.mismatch); got != c.want {
			t.Errorf("%v: campo %q, atteso %q", c.mismatch, got, c.want)
		}
	}
}
