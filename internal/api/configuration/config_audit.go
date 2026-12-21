package configuration

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	audithttp "regia/internal/api/audit"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Ultime modifiche di configurazione (docs/development/config-log.md).
//
//	GET /api/v1/config-audit?area=&kind=&key=&limit=5
//
// Le ultime modifiche di un'area o di un oggetto, per il riquadro «Ultime modifiche qui» delle
// pagine di configurazione. Le legge chi può configurare quell'area o quell'oggetto (stessa
// decisione di engine.CanConfigure), senza serve audit.read: il registro intero resta riservato.
func (s *Server) configAuditRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/config-audit", shared.InTenant(s.configAudit))
}

// Permesso che dà la configurazione dell'area, per le aree senza incarichi di gestore. Vuoto: solo
// tenant.admin.
var areaPermissions = map[string]string{
	audit.AreaRisks:          "risk.admin",
	audit.AreaGRC:            "grc.admin",
	audit.AreaFinance:        "finance.write",
	audit.AreaArchitectures:  "architecture.write",
	audit.AreaProjects:       "portfolio.admin",
	audit.AreaTest:           "testing.admin",
	audit.AreaConoscenza:     "",
	audit.AreaPeople:         "",
	audit.AreaSecurity:       "",
	audit.AreaIA:             "",
	audit.AreaOrganizzazione: "",
	audit.AreaContents:       "",
}

type configAuditItem struct {
	audithttp.AuditEntry
	Area      string  `json:"area"`
	ActorName *string `json:"actor_name"`
	// Restorable: l'evento ha il «prima» completo e chi legge può rimettere quei valori («Ripristina questi valori»).
	Restorable bool `json:"restorable"`
}

// configAuditAllowed decide se l'attore legge le modifiche di quell'area o oggetto.
func configAuditAllowed(ctx context.Context, tx pgx.Tx, actor engine.Actor, area, kind, key string) (bool, error) {
	if actor.Has("tenant.admin") {
		return true, nil
	}
	if _, ownerArea := engine.AreaKinds[area]; ownerArea {
		ok, err := engine.CanConfigure(ctx, tx, actor, area, kind, key)
		if err != nil || ok {
			return ok, err
		}
		// Le approvazioni non hanno un permesso unico: chi amministra un iter di una qualunque
		// area (processi, finanza, rischi, DevSecOps, requisiti) vede le modifiche alle politiche.
		if area == engine.AreaApprovals {
			for _, perm := range []string{"process.admin", "finance.write", "risk.admin", "devsecops.admin", "requirements.admin"} {
				if actor.Has(perm) {
					return true, nil
				}
			}
		}
		return false, nil
	}
	// I calendari aziendali li configura chi ha l'area «Organizzazione»
	// (finance.write o un incarico di gestore): stessa decisione della pagina Calendari.
	if area == audit.AreaCalendars {
		return engine.CanConfigure(ctx, tx, actor, engine.AreaOrganization, "", "")
	}
	perm := areaPermissions[area]
	return perm != "" && actor.Has(perm), nil
}

func (s *Server) configAudit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	area, kind, key := strings.TrimSpace(q.Get("area")), strings.TrimSpace(q.Get("kind")), strings.TrimSpace(q.Get("key"))
	limit := 5
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "limit tra 1 e 50")
			return
		}
		limit = n
	}
	if !audit.AreaValid(area) {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "area non riconosciuta")
		return
	}
	if len(key) > 200 || len(kind) > 80 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "kind o key troppo lunghi")
		return
	}
	if key == "" {
		kind = ""
	}
	if kind != "" {
		if kinds, ok := engine.AreaKinds[area]; !ok || !containsString(kinds, kind) {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "kind non ammesso per l'area")
			return
		}
	}
	// azioni: restringe l'area a certe azioni (elenco separato da virgole), che devono stare nell'area.
	prefissi := audit.PrefissiArea(area)
	if v := strings.TrimSpace(q.Get("actions")); v != "" {
		var chosenOnes []string
		for _, a := range strings.Split(v, ",") {
			a = strings.TrimSpace(a)
			inside := false
			for _, pf := range prefissi {
				if a == pf || strings.HasPrefix(a, pf+".") {
					inside = true
				}
			}
			if !inside || len(a) > 80 {
				shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "azioni non ammesse per l'area")
				return
			}
			chosenOnes = append(chosenOnes, a)
		}
		prefissi = chosenOnes
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		ok, err := configAuditAllowed(ctx, tx, shared.ActorOf(r, p), area, kind, key)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.ErrForbidden
		}
		var ids, keyArg any
		if kind != "" {
			list, err := engine.ConfigObjectEntityIDs(ctx, tx, kind, key)
			if err != nil {
				return nil, err
			}
			if len(list) > 0 {
				ids = list
			}
			keyArg = key
		}
		entries, err := audit.AreaEntries(ctx, tx, limit, prefissi, ids, keyArg)
		if err != nil {
			return nil, err
		}
		names, err := audithttp.AuditActors(ctx, tx, entries)
		if err != nil {
			return nil, err
		}
		items := make([]configAuditItem, 0, len(entries))
		restorable := map[int64]bool{}
		for _, seq := range s.restorableSeqs(ctx, tx, shared.ActorOf(r, p), entries) {
			restorable[seq] = true
		}
		for _, e := range entries {
			it := configAuditItem{AuditEntry: e, Area: audit.AreaOf(e.Action, e.EntityType), Restorable: restorable[e.Seq]}
			if e.ActorMemberID != nil {
				if n, ok := names[*e.ActorMemberID]; ok {
					it.ActorName = &n
				}
			}
			items = append(items, it)
		}
		// can_audit: il link «Vedi tutto nel registro» serve solo a chi può leggerlo.
		return map[string]any{"items": items, "can_audit": p.Can(rbac.AuditRead)}, nil
	})
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
