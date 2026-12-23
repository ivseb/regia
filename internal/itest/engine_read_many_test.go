//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk"
	"regia/internal/platform/db"
)

// Chi legge che cosa non dipende da quante voci si chiedono insieme: l'elenco dà a ogni persona le stesse risposte
// della scheda, con voci aperte, riservate, di un tipo con permesso proprio, di uno spazio riservato e inesistenti.
func TestReadManyMatchesOneByOne(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	eng := engine.New()
	created := func(u *user, path string, body map[string]any) string {
		return u.do("POST", path, body, http.StatusCreated)["id"].(string)
	}
	if err := testDB.InTenant(ctx, e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error { return risk.Provision(ctx, tx, e.admin.member) }); err != nil {
		t.Fatal(err)
	}
	open := created(e.admin, "/api/v1/demand/requests", map[string]any{"title": "Aperta", "sponsor_id": e.admin.member})
	own := created(e.ref, "/api/v1/demand/requests", map[string]any{"title": "Del richiedente"})
	secret := created(e.admin, "/api/v1/demand/requests", map[string]any{"title": "Riservata", "sponsor_id": e.admin.member})
	e.admin.do("PUT", "/api/v1/elements/"+secret+"/confidential", map[string]any{"on": true, "members": []string{e.pm.member}}, http.StatusOK)
	e.admin.do("POST", "/api/v1/risks", map[string]any{"title": "Fornitore unico"}, http.StatusCreated)
	space, key := teamStory(t, e, "Chiuso", "", "Storia nello spazio riservato")
	idOf := func(refOrTitle string) (id string) {
		if err := testDB.Owner.QueryRow(ctx, `select id::text from elements where $1 in (ref, title) and tenant_id = $2`, refOrTitle, e.tenantID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	story, aRisk := idOf(key), idOf("Fornitore unico")
	if _, err := testDB.Owner.Exec(ctx, `update spaces set settings = settings || '{"access":"restricted"}' where key = $1 and tenant_id = $2`, space, e.tenantID); err != nil {
		t.Fatal(err)
	}
	names := map[string]string{open: "aperta", own: "del richiedente", secret: "riservata", aRisk: "rischio", story: "spazio riservato",
		"00000000-0000-0000-0000-000000000001": "inesistente"}
	ids := make([]string, 0, len(names))
	for id := range names {
		ids = append(ids, id)
	}
	actors := map[string]struct {
		actor engine.Actor
		reads []string // ciò che la persona deve leggere
	}{
		"chi legge":          {engine.Actor{Person: true, MemberID: e.ref2.member, Permissions: []string{"element.read"}}, []string{open, own}},
		"chi legge i rischi": {engine.Actor{Person: true, MemberID: e.ref2.member, Permissions: []string{"element.read", "risk.read"}}, []string{open, own, aRisk}},
		"chi è nell'elenco":  {engine.Actor{Person: true, MemberID: e.pm.member, Permissions: []string{"element.read"}}, []string{open, own, secret}},
		"richiedente":        {engine.Actor{Person: true, MemberID: e.ref.member, Permissions: []string{"request.create"}}, []string{own}},
		"nessun permesso":    {engine.Actor{Person: true, MemberID: e.ref2.member}, nil},
		"chi amministra":     {engine.Actor{Person: true, MemberID: e.admin.member, Permissions: []string{"element.read"}}, []string{open, own, secret, aRisk, story}},
	}
	for who, c := range actors {
		want := map[string]bool{}
		for _, id := range c.reads {
			want[id] = true
		}
		err := testDB.InTenant(ctx, e.tenantID, db.TenantOpts{Member: c.actor.MemberID}, func(tx pgx.Tx) error {
			many, err := eng.CanReadMany(ctx, tx, c.actor, ids)
			if err != nil {
				return err
			}
			for _, id := range ids {
				one, err := eng.CanRead(ctx, tx, c.actor, id)
				if err != nil {
					return err
				}
				if one != many[id] || one != want[id] {
					t.Errorf("%s, voce %s: da sola %v, in elenco %v, attesa %v", who, names[id], one, many[id], want[id])
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
