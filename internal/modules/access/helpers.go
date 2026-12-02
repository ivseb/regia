package access

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/admin"
	"regia/internal/platform/audit"
)

func jsonUnmarshal(b []byte, v any) error {
	if len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, v)
}

func auditAppend(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entityType, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id, Payload: payload,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP})
}

func adminActor(a engine.Actor) admin.Actor {
	return admin.Actor{AccountID: a.AccountID, MemberID: a.MemberID, IP: a.IP}
}

// App è un'applicazione del catalogo.
type App struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	Code  string `json:"code"`
}

// resolveApp trova un'applicazione per identificativo, chiave (APP-3) o codice.
func resolveApp(ctx context.Context, tx pgx.Tx, ref string) (*App, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, invalid("validation.access.application", "application", "applicazione inesistente")
	}
	q := `select e.id, s.key || '-' || e.number, e.title, coalesce(a.code, '')
		from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'application'
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and `
	var row pgx.Row
	switch k, n, ok := strings.Cut(strings.ToUpper(ref), "-"); {
	case validID(ref):
		row = tx.QueryRow(ctx, q+`e.id = $1::uuid`, ref)
	case ok && isDigits(n) && k != "":
		row = tx.QueryRow(ctx, q+`s.key = $1 and e.number = $2::bigint`, k, n)
	default:
		row = tx.QueryRow(ctx, q+`lower(a.code) = lower($1) limit 1`, ref)
	}
	var app App
	if err := row.Scan(&app.ID, &app.Key, &app.Title, &app.Code); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalid("validation.access.application", "application", "applicazione inesistente")
		}
		return nil, err
	}
	return &app, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
