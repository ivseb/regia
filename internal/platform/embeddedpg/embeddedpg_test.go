package embeddedpg

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// forwarded passa a forwardLogs il testo indicato e restituisce le righe di log prodotte, nella forma «LIVELLO messaggio».
func forwarded(t *testing.T, stderr string) []string {
	t.Helper()
	var out bytes.Buffer
	h := slog.NewTextHandler(&out, &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	})
	in := strings.NewReader(stderr)
	(&Server{log: slog.New(h)}).forwardLogs(in)
	if in.Len() != 0 {
		t.Errorf("stderr non letto fino in fondo: restano %d byte", in.Len())
	}
	return strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
}

func TestForwardLogsKeepsReadingAfterLongLine(t *testing.T) {
	long := "ERROR:  " + strings.Repeat("è", 3*maxLogLine)
	got := forwarded(t, long+"\nWARNING:  after\nlast without newline")
	if len(got) != 3 {
		t.Fatalf("righe inoltrate: %d, attese 3", len(got))
	}
	if !strings.HasPrefix(got[0], `level=ERROR msg="ERROR:  èè`) || !strings.HasSuffix(got[0], `è…"`) {
		t.Errorf("riga lunga: inizio %.40q, fine %q", got[0], got[0][max(0, len(got[0])-20):])
	}
	if len(got[0]) > maxLogLine+100 {
		t.Errorf("riga lunga non tagliata: %d byte", len(got[0]))
	}
	if want := `level=WARN msg="WARNING:  after"`; got[1] != want {
		t.Errorf("riga dopo quella lunga: %q, attesa %q", got[1], want)
	}
	if want := `level=DEBUG msg="last without newline"`; got[2] != want {
		t.Errorf("ultima riga: %q, attesa %q", got[2], want)
	}
}

func TestForwardLogsLevels(t *testing.T) {
	cases := []struct{ line, level string }{
		{"PANIC:  x", "ERROR"},
		{"FATAL:  x", "ERROR"},
		{"ERROR:  x", "ERROR"},
		{"WARNING:  x", "WARN"},
		{"LOG:  x", "DEBUG"},
	}
	for _, c := range cases {
		got := forwarded(t, c.line+"\n")
		if want := "level=" + c.level + ` msg="` + c.line + `"`; len(got) != 1 || got[0] != want {
			t.Errorf("%q: %q, atteso %q", c.line, got, want)
		}
	}
}
