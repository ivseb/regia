package audit

import (
	"context"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/platform/admin"
	"regia/internal/platform/audit"
)

// Filter è la forma che il registro vuole per i filtri.
func (f auditFilter) Filter() audit.SearchFilter {
	return audit.SearchFilter{Action: f.action, EntityType: f.entityType, Entity: f.entity, Actor: f.actor, From: f.from, To: f.to, Prefixes: f.prefixes}
}

type auditFilter struct {
	action, entityType, entity, actor any
	from, to                          any
	// prefixes: i prefissi di azione dell'area chiesta (audit.PrefissiArea), nil senza ?area=.
	prefixes []string
}

// AuditFilters legge i filtri del Registro di audit: action, entity_type, entity_id,
// actor (id del membro), from e to (date AAAA-MM-GG o istanti RFC 3339; to escluso).
func AuditFilters(w http.ResponseWriter, r *http.Request) (auditFilter, bool) {
	q := r.URL.Query()
	f := auditFilter{}
	str := func(k string, max int) any {
		v := strings.TrimSpace(q.Get(k))
		if v == "" || len(v) > max {
			return nil
		}
		return v
	}
	f.action, f.entityType = str("action", 80), str("entity_type", 80)
	if a := strings.TrimSpace(q.Get("area")); a != "" {
		if !audit.AreaValid(a) {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "area non riconosciuta")
			return f, false
		}
		f.prefixes = audit.PrefissiArea(a)
	}
	for _, k := range []string{"entity_id", "actor"} {
		v := strings.TrimSpace(q.Get(k))
		if v == "" {
			continue
		}
		if !admin.ValidID(v) {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", k+" deve essere un identificativo")
			return f, false
		}
		if k == "entity_id" {
			f.entity = v
		} else {
			f.actor = v
		}
	}
	for _, k := range []string{"from", "to"} {
		v := strings.TrimSpace(q.Get(k))
		if v == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			d, derr := time.ParseInLocation("2006-01-02", v, time.Local)
			if derr != nil {
				shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", k+": data non valida (AAAA-MM-GG)")
				return f, false
			}
			t = d
			if k == "to" {
				t = t.AddDate(0, 0, 1) // "fino al" comprende tutto il giorno
			}
		}
		if k == "from" {
			f.from = t
		} else {
			f.to = t
		}
	}
	return f, true
}

// AuditActors risolve i nomi dei membri che compaiono in una pagina di audit.
func AuditActors(ctx context.Context, tx pgx.Tx, items []AuditEntry) (map[string]string, error) {
	ids := []string{}
	seen := map[string]bool{}
	for _, it := range items {
		for _, id := range []*string{it.ActorMemberID} {
			if id != nil && !seen[*id] {
				seen[*id] = true
				ids = append(ids, *id)
			}
		}
	}
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	return audit.MemberNames(ctx, tx, ids)
}
