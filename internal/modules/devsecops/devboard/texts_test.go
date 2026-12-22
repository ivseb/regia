package devboard

import (
	"context"
	"testing"

	"regia/internal/platform/i18n"
)

func TestUnassignedNameFollowsLanguage(t *testing.T) {
	if got := unassignedName(i18n.WithLang(context.Background(), "it")); got != "Senza asset" {
		t.Fatalf("italiano: %q", got)
	}
	if got := unassignedName(i18n.WithLang(context.Background(), "en")); got != "No asset" {
		t.Fatalf("inglese: %q", got)
	}
}
