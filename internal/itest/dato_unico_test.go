package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/migrations"
)

// Verifica di usabilità, G16: il «Referente IT» campo personalizzato diventa il ruolo it_contact e la
// «Data go-live richiesta» confluisce nella data desiderata (migrazione 0186). La migrazione si
// riapplica dentro il tenant del test (RLS): una seconda volta non cambia nulla.
func TestDatoUnicoReferenteEGoLive(t *testing.T) {
	e := newOndataEnv(t, "datounico")
	ctx := context.Background()

	// Il ruolo nasce con il modulo.
	roles := 0
	if err := e.d.InTenant(ctx, e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select count(*) from stakeholder_roles where key = 'it_contact' and name = 'Referente IT'`).Scan(&roles)
	}); err != nil || roles != 1 {
		t.Fatalf("ruolo Referente IT: %d %v", roles, err)
	}

	// I due campi del vecchio pacchetto di esempio, con i valori su due richieste.
	e.admin.do("POST", "/api/v1/fields", map[string]any{"key": "referente_it", "name": "Referente IT", "data_type": "member"}, http.StatusCreated)
	e.admin.do("POST", "/api/v1/fields", map[string]any{"key": "data_golive", "name": "Data go-live richiesta", "data_type": "date"}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/fields/referente_it/types/business_request", map[string]any{"section": "Persone"}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/fields/data_golive/types/business_request", map[string]any{"section": "Pianificazione"}, http.StatusOK)
	newReq := func(title string, fields map[string]any, desired string) (key, id string) {
		r := e.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": e.sponsor.member}, http.StatusCreated)
		key, id = r["key"].(string), r["id"].(string)
		if desired != "" {
			e.dm.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"desired_date": desired}, http.StatusNoContent)
		}
		el := e.dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
		e.dm.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": el["element"].(map[string]any)["version"], "fields": fields}, http.StatusOK)
		return key, id
	}
	k1, _ := newReq("Senza data desiderata", map[string]any{"referente_it": e.pmo.member, "data_golive": "2027-05-31"}, "")
	k2, _ := newReq("Con data desiderata", map[string]any{"data_golive": "2027-09-30"}, "2027-01-15")

	b, err := migrations.FS.ReadFile("0186_dato_unico_richiesta.sql")
	if err != nil {
		t.Fatal(err)
	}
	for pass := 0; pass < 2; pass++ {
		if err := e.d.InTenant(ctx, e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, string(b))
			return err
		}); err != nil {
			t.Fatalf("migrazione (passo %d): %v", pass+1, err)
		}
	}

	el := func(key string) map[string]any { return e.dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK) }
	r1, r2 := el(k1), el(k2)
	if d := r1["demand"].(map[string]any)["desired_date"]; d == nil || !strings.HasPrefix(d.(string), "2027-05-31") {
		t.Fatalf("la data di go-live non è passata nella data desiderata: %v", d)
	}
	if d := r2["demand"].(map[string]any)["desired_date"]; d == nil || !strings.HasPrefix(d.(string), "2027-01-15") {
		t.Fatalf("la data desiderata già scritta è cambiata: %v", d)
	}
	holders := 0
	for _, s := range r1["stakeholders"].([]any) {
		if s := s.(map[string]any); s["role"] == "it_contact" && s["member_id"] == e.pmo.member {
			holders++
		}
	}
	if holders != 1 {
		t.Fatalf("referente IT come ruolo: %v", r1["stakeholders"])
	}
	for _, r := range []map[string]any{r1, r2} {
		for _, f := range listOf(r["custom_fields"]) {
			if k := f.(map[string]any)["key"]; k == "referente_it" || k == "data_golive" {
				t.Fatalf("campo ancora sulla richiesta: %v", f)
			}
		}
	}
	archived := 0
	if err := e.d.InTenant(ctx, e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select count(*) from field_defs where key in ('referente_it', 'data_golive') and archived`).Scan(&archived)
	}); err != nil || archived != 2 {
		t.Fatalf("campi archiviati: %d %v", archived, err)
	}
}

func listOf(v any) []any { l, _ := v.([]any); return l }
