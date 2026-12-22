//go:build devtools

// Credenziali, codici a tempo e identità degli account usati dalle prove di ogni area.

package itest

import (
	"context"
	"testing"
	"time"

	"regia/internal/platform/auth"
)

func codeAt(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	c, err := auth.TOTPCode(secret, at)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const testPassword = "password-di-test-lunga"

func adminEmail(t *testing.T, accountID string) string {
	var email string
	if err := needDB(t).Owner.QueryRow(context.Background(), "select email from accounts where id = $1", accountID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	return email
}
