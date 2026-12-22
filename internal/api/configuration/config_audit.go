package configuration

import (
	"context"
	"net/http"
	"net/url"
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

// configAudit elenca le ultime modifiche di configurazione di un'area (`area`, obbligatoria), o di un suo oggetto (`kind` e `key`), con l'autore e se ciascuna si può ripristinare.
// Per limitare si usano `actions` (azioni dell'area, separate da virgole) e `limit` (da 1 a 50, di default 5). Serve poter vedere la configurazione di quell'area o `tenant.admin`.
func (s *Server) configAudit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	aq, msg := parseConfigAuditQuery(r.URL.Query())
	if msg != "" {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", msg)
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.configAuditItems(r, p, tx, aq)
	})
}

// configAuditQuery sono i filtri convalidati del registro di un'area di configurazione.
type configAuditQuery struct {
	area, kind, key string
	limit           int
	prefissi        []string
}

// parseConfigAuditQuery convalida i parametri della richiesta; il messaggio è vuoto se vanno bene.
func parseConfigAuditQuery(q url.Values) (configAuditQuery, string) {
	area, kind, key := strings.TrimSpace(q.Get("area")), strings.TrimSpace(q.Get("kind")), strings.TrimSpace(q.Get("key"))
	limit := 5
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			return configAuditQuery{}, "limit tra 1 e 50"
		}
		limit = n
	}
	if !audit.AreaValid(area) {
		return configAuditQuery{}, "area non riconosciuta"
	}
	if len(key) > 200 || len(kind) > 80 {
		return configAuditQuery{}, "kind o key troppo lunghi"
	}
	if key == "" {
		kind = ""
	}
	if kind != "" {
		if kinds, ok := engine.AreaKinds[area]; !ok || !containsString(kinds, kind) {
			return configAuditQuery{}, "kind non ammesso per l'area"
		}
	}
	prefissi, ok := chosenActionPrefixes(area, q.Get("actions"))
	if !ok {
		return configAuditQuery{}, "azioni non ammesse per l'area"
	}
	return configAuditQuery{area: area, kind: kind, key: key, limit: limit, prefissi: prefissi}, ""
}

// chosenActionPrefixes restringe l'area alle azioni scelte (elenco separato da virgole), che devono stare nell'area.
func chosenActionPrefixes(area, actions string) ([]string, bool) {
	prefissi := audit.PrefissiArea(area)
	v := strings.TrimSpace(actions)
	if v == "" {
		return prefissi, true
	}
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
			return nil, false
		}
		chosenOnes = append(chosenOnes, a)
	}
	return chosenOnes, true
}

// configAuditItems legge le voci del registro dell'area, con i nomi degli autori e se ciascuna si può ripristinare.
func (s *Server) configAuditItems(r *http.Request, p *auth.Principal, tx pgx.Tx, aq configAuditQuery) (any, error) {
	ctx := r.Context()
	ok, err := configAuditAllowed(ctx, tx, shared.ActorOf(r, p), aq.area, aq.kind, aq.key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	var ids, keyArg any
	if aq.kind != "" {
		list, err := engine.ConfigObjectEntityIDs(ctx, tx, aq.kind, aq.key)
		if err != nil {
			return nil, err
		}
		if len(list) > 0 {
			ids = list
		}
		keyArg = aq.key
	}
	entries, err := audit.AreaEntries(ctx, tx, aq.limit, aq.prefissi, ids, keyArg)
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
	return auditItemsOut{Items: items, CanAudit: p.Can(rbac.AuditRead)}, nil
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
