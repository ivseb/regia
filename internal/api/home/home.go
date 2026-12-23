package home

import (
	"context"
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	devsecopshttp "regia/internal/api/devsecops"
	profilehttp "regia/internal/api/profile"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/report"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// profileViews: la vista che ogni profilo («Chi sei per Regia») trova pronta. Gli altri profili partono da
// «Da fare» finché non aggiungono una vista.
var profileViews = map[string]string{
	"demand_manager":  report.HomeRequests,
	"project_manager": report.HomeProjects,
	"release":         report.HomeReleases,
	"security":        report.HomeSecurity,
}

// allowedViews sono le viste che la persona può avere: servono i permessi con cui si leggono i dati dei
// riquadri e il modulo acceso.
func allowedViews(p *auth.Principal, actor engine.Actor, off map[string]bool) []string {
	reads := actor.HasSomewhere(rbac.ElementRead)
	all := p.Can(rbac.ElementRead) && !off["devsecops"]
	ok := map[string]bool{
		report.HomeRequests: reads && !off["demand"],
		report.HomeProjects: reads && !off["projects"],
		report.HomeReleases: all,
		report.HomeSecurity: all && devsecopshttp.SeesVulns(p),
	}
	out := []string{}
	for _, k := range report.HomeViews {
		if ok[k] {
			out = append(out, k)
		}
	}
	return out
}

// suggestedViews sono le viste date dai ruoli della persona, nell'ordine dei suoi profili.
func suggestedViews(ctx context.Context, tx pgx.Tx, p *auth.Principal) ([]string, error) {
	roles, objectRoles, teams, err := admin.MemberRoleKeys(ctx, tx, p.MemberID)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, prof := range profilehttp.ProfilesOf(p.MemberType, roles, objectRoles, teams, false) {
		if v, ok := profileViews[prof]; ok && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out, nil
}

// home restituisce la pagina iniziale della persona: le viste date dai suoi ruoli e quelle che ha aggiunto, senza
// quelle che ha tolto, i riquadri scelti (null: di serie) e le viste che può ancora aggiungere.
func (s *Server) home(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	off, err := s.ModulesOff(r.Context(), p.TenantID)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.Home, error) {
		suggested, err := suggestedViews(r.Context(), tx, p)
		if err != nil {
			return nil, err
		}
		actor := shared.ActorOf(r, p)
		return s.Report.HomePage(r.Context(), tx, actor, suggested, allowedViews(p, actor, off))
	})
}

// saveHome salva viste, ordine e riquadri scelti dalla persona per la propria pagina iniziale. Una vista data
// dai ruoli e assente dall'elenco resta tolta; una vista che i permessi non consentono è rifiutata.
func (s *Server) saveHome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.HomeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	off, err := s.ModulesOff(r.Context(), p.TenantID)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Home, error) {
		suggested, err := suggestedViews(r.Context(), tx, p)
		if err != nil {
			return nil, err
		}
		actor := shared.ActorOf(r, p)
		return s.Report.SaveHomePage(r.Context(), tx, actor, in, suggested, allowedViews(p, actor, off))
	})
}
