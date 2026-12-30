package together

import (
	"testing"
	"time"
)

func TestTogetherText(t *testing.T) {
	if got := text("2026", 3, nil); got != "Approvata insieme al budget 2026 · v3" {
		t.Errorf("senza data: %q", got)
	}
	at := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	if got := text("2026", 3, &at); got != "Approvata insieme al budget 2026 · v3 il 07/11/2026" {
		t.Errorf("con data: %q", got)
	}
}
