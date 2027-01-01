//go:build devtools

package demo

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"

	"regia/internal/devtools/demo/internal/demosql"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
)

// La chiave nel modello è pubblica e protegge solo credenziali inventate.
// Prima di aprire il server le ricifriamo con una chiave generata sul volume.
func personalize(ctx context.Context, conn *pgx.Conn, dir, password string) error {
	oldBox, newBox, err := newKeys(dir)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		q := demosql.New(tx)
		if err := q.ClearSessions(ctx); err != nil {
			return err
		}
		if err := q.ClearTokens(ctx); err != nil {
			return err
		}
		if err := reencrypt(ctx, q, oldBox, newBox); err != nil {
			return err
		}
		return setPassword(ctx, q, password)
	})
}

// La password personalizzata si applica al primo avvio, con un sale per account.
func setPassword(ctx context.Context, q *demosql.Queries, password string) error {
	if password == "" {
		return nil
	}
	ids, err := q.PasswordAccounts(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		hash, err := auth.HashPassword(password)
		if err != nil {
			return err
		}
		if err := q.SetPassword(ctx, demosql.SetPasswordParams{ID: id, Hash: hash}); err != nil {
			return err
		}
	}
	return nil
}

func newKeys(dir string) (*secretbox.Box, *secretbox.Box, error) {
	keys := filepath.Join(dir, "keys")
	path := filepath.Join(keys, "secrets.key")
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	oldBox, err := secretbox.New(key)
	if err != nil {
		return nil, nil, err
	}
	// La cartella è quella temporanea del ripristino, mai quella di un'istanza attiva.
	if err := os.RemoveAll(keys); err != nil {
		return nil, nil, err
	}
	fresh, err := secretbox.LoadKey(path)
	if err != nil {
		return nil, nil, err
	}
	newBox, err := secretbox.New(fresh)
	return oldBox, newBox, err
}

func reencrypt(ctx context.Context, q *demosql.Queries, oldBox, newBox *secretbox.Box) error {
	// La demo non configura MFA, webhook o fornitori AI reali. Se il modello
	// cambia, fermiamoci prima di rendere illeggibile un segreto aggiuntivo.
	unexpected, err := q.HasUnexpectedSecrets(ctx)
	if err != nil {
		return err
	}
	if unexpected {
		return errors.New("credenziali inattese nel modello della demo")
	}
	items, err := q.Credentials(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		contextID := item.Prefix + item.ID
		plain, err := oldBox.Open(item.Sealed, contextID)
		if err != nil {
			return err
		}
		sealed, err := newBox.Seal(plain, contextID)
		if err != nil {
			return err
		}
		switch item.Prefix {
		case "ops-action:":
			err = q.SetActionSecret(ctx, demosql.SetActionSecretParams{TenantID: item.TenantID, ID: item.ID, Sealed: sealed})
		case "integration:":
			err = q.SetIntegrationSecret(ctx, demosql.SetIntegrationSecretParams{TenantID: item.TenantID, ID: item.ID, Sealed: sealed})
		default:
			return errors.New("tipo di credenziale demo sconosciuto")
		}
		if err != nil {
			return err
		}
	}
	return nil
}
