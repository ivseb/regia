package access

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/access/internal/accesssql"
	"regia/internal/platform/admin"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

func jsonUnmarshal(b []byte, v any) error {
	if len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, v)
}

func auditAppend(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}, payload)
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
	q := accesssql.New(tx)
	var row accesssql.AppByIDRow
	var err error
	switch k, n, ok := strings.Cut(strings.ToUpper(ref), "-"); {
	case validID(ref):
		row, err = q.AppByID(ctx, ref)
	case ok && isDigits(n) && k != "":
		var r accesssql.AppByKeyRow
		r, err = q.AppByKey(ctx, k+"-"+n)
		row = accesssql.AppByIDRow(r)
	default:
		var r accesssql.AppByCodeRow
		r, err = q.AppByCode(ctx, ref)
		row = accesssql.AppByIDRow(r)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalid("validation.access.application", "application", "applicazione inesistente")
		}
		return nil, err
	}
	return &App{ID: row.ID, Key: sqlval.Deref(row.Ref), Title: row.Title, Code: row.Code}, nil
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
