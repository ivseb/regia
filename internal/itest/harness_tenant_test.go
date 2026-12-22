//go:build devtools

// Creazione di un'organizzazione di prova con il suo amministratore.

package itest

import (
	"context"
	"strings"
	"testing"
	"time"

	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// newTenant crea un tenant con un amministratore dedicato (email unica per test).
func newTenant(t *testing.T, d *db.DB) tenant.Created {
	t.Helper()
	seq++
	slug := strings.ToLower(strings.ReplaceAll(t.Name(), "/", "-"))
	slug = strings.ReplaceAll(slug, "_", "-")
	if len(slug) > 50 {
		slug = slug[:50]
	}
	slug = slug + "-" + string(rune('a'+seq%26)) + time.Now().Format("150405")
	out, err := tenant.Create(context.Background(), d, tenant.CreateInput{
		Slug: slug, Name: "Tenant " + slug, AdminEmail: slug + "@example.test", AdminPassword: testPassword,
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var seq int
