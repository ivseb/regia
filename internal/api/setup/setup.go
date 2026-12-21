package setup

import (
	"context"
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	responsibilitieshttp "regia/internal/api/responsibilities"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/setup"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Primo avvio guidato (migrazione 0061).
//
//	GET    /api/v1/setup                                      i passi di «Inizia da qui», con lo stato calcolato
//	POST   /api/v1/setup/close    DELETE ...                 richiude / riapre la pagina
//	POST   /api/v1/setup/steps/{key}/reviewed  DELETE ...      conferma / toglie la conferma di un passo «di partenza»
//	GET    /api/v1/setup/models                              i modelli per tipo di azienda
//	GET    /api/v1/setup/models/{key}                        anteprima: cosa crea, senza scrivere
//	POST   /api/v1/setup/models/{key}                        applica il modello
//	GET    /api/v1/setup/applied                            cosa è applicato e in che stato
//	GET    /api/v1/setup/applied/processes/{key}             anteprima del ripristino di un processo
//	POST   /api/v1/setup/applied/processes/{key}/restore  riporta il processo al pacchetto di partenza
//	POST   /api/v1/setup/applied/catalogs/{key}/verify   conferma che i testi sono stati verificati
//
// Tutto richiede tenant.admin: i passi sono per chi configura l'organizzazione.
func (s *Server) setupRoutes(mux *http.ServeMux) {
	s.launchRoutes(mux)
	mux.HandleFunc("GET /api/v1/setup", shared.Can(rbac.TenantAdmin, s.setupSteps))
	mux.HandleFunc("POST /api/v1/setup/steps/{key}/reviewed", shared.Can(rbac.TenantAdmin, s.setupReviewed(true)))
	mux.HandleFunc("DELETE /api/v1/setup/steps/{key}/reviewed", shared.Can(rbac.TenantAdmin, s.setupReviewed(false)))
	mux.HandleFunc("POST /api/v1/setup/close", shared.Can(rbac.TenantAdmin, s.setupClose(true)))
	mux.HandleFunc("DELETE /api/v1/setup/close", shared.Can(rbac.TenantAdmin, s.setupClose(false)))
	mux.HandleFunc("GET /api/v1/setup/models", shared.Can(rbac.TenantAdmin, s.setupModels))
	mux.HandleFunc("GET /api/v1/setup/models/{key}", shared.Can(rbac.TenantAdmin, s.setupPreview))
	mux.HandleFunc("POST /api/v1/setup/models/{key}", shared.Can(rbac.TenantAdmin, s.setupApply))
	mux.HandleFunc("GET /api/v1/setup/applied", shared.Can(rbac.TenantAdmin, s.setupApplied))
	mux.HandleFunc("GET /api/v1/setup/applied/processes/{key}", shared.Can(rbac.TenantAdmin, s.setupRestorePreview))
	mux.HandleFunc("POST /api/v1/setup/applied/processes/{key}/restore", shared.Can(rbac.TenantAdmin, s.setupRestore))
	mux.HandleFunc("POST /api/v1/setup/applied/catalogs/{key}/verify", shared.Can(rbac.TenantAdmin, s.setupVerify))
}

// setupStep è un passo della checklist; lo stato lo calcola il sistema da ciò che c'è nel tenant.
type setupStep struct {
	Key string `json:"key"`
	// Done: il passo è fatto (o non serve, con NotNeeded).
	Done      bool `json:"done"`
	NotNeeded bool `json:"not_needed,omitempty"`
	// Starter: c'è già qualcosa, ma viene dal modello o dall'avvio dell'organizzazione e nessuno l'ha riguardato:
	// «di partenza, da rivedere». Non conta tra i passi fatti finché qualcuno non lo conferma (setup_reviewed_steps)
	// o non lo cambia a mano.
	Starter bool `json:"starter,omitempty"`
	// Count: quanti oggetti lo soddisfano (persone, team, organi…), per la frase sotto il titolo.
	Count int `json:"count"`
	// Reason: perché un passo con oggetti già presenti resta da fare (oggi solo «ruoli_scoperti» per «Persone»:
	// ci sono colleghi, ma qualche azione non ha nessuno che la faccia). Senza, la frase «Per ora ci sei solo tu»
	// sarebbe falsa.
	Reason string `json:"reason,omitempty"`
}

type setupState struct {
	Steps  []setupStep `json:"steps"`
	Done   int         `json:"done"`
	Total  int         `json:"total"`
	Closed bool        `json:"closed"`
	// Model: il modello applicato per ultimo (vuoto = nessuno).
	Model string `json:"model"`
	// RoleGaps: azioni che fermano il lavoro di un modulo acceso e che nessuno, a parte
	// l'amministratore, può fare («Chi fa cosa»). Tengono aperto il passo «Persone».
	RoleGaps int `json:"role_gaps"`
}

func (s *Server) computeSetup(ctx context.Context, tx pgx.Tx, tenantID string) (*setupState, error) {
	off, err := s.ModulesOff(ctx, tenantID)
	if err != nil {
		off = map[string]bool{}
	}
	out := &setupState{Steps: []setupStep{}}
	model, err := setup.LastAppliedModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	out.Model = model
	hasModel := out.Model != ""
	add := func(key string, count int, done, notNeeded bool) {
		out.Steps = append(out.Steps, setupStep{Key: key, Count: count, Done: done || notNeeded, NotNeeded: notNeeded})
	}
	// Passi con contenuti di partenza: fatti se qualcuno li ha riguardati o cambiati a mano, altrimenti «di partenza».
	reviewed, err := setup.ReviewedSteps(ctx, tx)
	if err != nil {
		return nil, err
	}
	addStarter := func(key string, count int, hasContent, byHand, notNeeded bool) {
		done := slices.Contains(reviewed, key) || byHand
		out.Steps = append(out.Steps, setupStep{Key: key, Count: count, Done: (done && hasContent) || notNeeded, NotNeeded: notNeeded, Starter: hasContent && !done && !notNeeded})
	}

	n, err := setup.LanguageRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	add("organization", n, n > 0, false)

	n, err = setup.ModuleRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	add("modules", n, n > 0 || hasModel, false)

	n, err = setup.MembersAndInvitations(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Persone: fatto quando c'è qualcuno oltre a chi configura e, nei moduli accesi, ogni azione che
	// ferma il lavoro ha almeno una persona con il ruolo («Chi fa cosa», who_does_what.go).
	cov, err := responsibilitieshttp.DutiesCoverage(ctx, tx, off)
	if err != nil {
		return nil, err
	}
	out.RoleGaps = responsibilitieshttp.BlockingGaps(cov)
	add("people", n-1, n > 1 && out.RoleGaps == 0, false)
	if n > 1 && out.RoleGaps > 0 {
		out.Steps[len(out.Steps)-1].Reason = "uncovered_roles"
	}

	n, err = setup.ActiveTeams(ctx, tx)
	if err != nil {
		return nil, err
	}
	add("team", n, n > 0, false)

	// Spazi di lavoro: fatto quando ce n'è almeno uno e ognuno ha un responsabile.
	n, err = setup.ActiveSpaces(ctx, tx)
	if err != nil {
		return nil, err
	}
	noLead, err := setup.SpacesWithoutLead(ctx, tx)
	if err != nil {
		return nil, err
	}
	addStarter("spaces", n, n > 0, false, false)
	if noLead > 0 {
		// Uno spazio senza responsabile non è «da rivedere»: manca proprio, e il passo resta da fare.
		out.Steps[len(out.Steps)-1].Starter = false
		out.Steps[len(out.Steps)-1].Done = false
	}

	n, err = setup.AdaptedRequestProcesses(ctx, tx)
	if err != nil {
		return nil, err
	}
	addStarter("process", n, n > 0 || hasModel, n > 0 && !hasModel, off["demand"])

	// Valutazioni e approvazioni: i tipi di valutazione e le regole di approvazione.
	n, err = setup.ReviewTypesAndPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	addStarter("assessments", n, n > 0 || hasModel, false, off["demand"])

	n, err = setup.ActiveBodies(ctx, tx)
	if err != nil {
		return nil, err
	}
	more, err := setup.BodiesWithSeveralMembers(ctx, tx)
	if err != nil {
		return nil, err
	}
	addStarter("bodies", n, n > 0, more > 0, off["demand"])

	n, err = setup.PublishedFrameworks(ctx, tx)
	if err != nil {
		return nil, err
	}
	add("regulations", n, n > 0, off["grc"])

	// Codice e vulnerabilità: fatto quando c'è un'integrazione attiva con GitHub, Gitea o GitLab
	// (da lì «Prepara le vulnerabilità» dice, applicazione per applicazione, cosa manca).
	n, err = setup.CodeIntegrations(ctx, tx)
	if err != nil {
		return nil, err
	}
	add("code", n, n > 0, off["devsecops"])

	n, err = setup.BusinessRequests(ctx, tx)
	if err != nil {
		return nil, err
	}
	add("request", n, n > 0, off["demand"])

	for _, st := range out.Steps {
		out.Total++
		if st.Done {
			out.Done++
		}
	}
	out.Closed, err = setup.IsClosed(ctx, tx)
	return out, err
}

func (s *Server) setupSteps(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*setupState, error) {
		return s.computeSetup(r.Context(), tx, p.TenantID)
	})
}

func (s *Server) setupClose(closed bool) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*setupState, error) {
			ctx := r.Context()
			if err := setup.SetClosed(ctx, tx, closed, p.MemberID); err != nil {
				return nil, err
			}
			return s.computeSetup(ctx, tx, p.TenantID)
		})
	}
}

// setupAudit registra nel registro di audit un'azione del primo avvio.
func setupAudit(ctx context.Context, tx pgx.Tx, r *http.Request, p *auth.Principal, action string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "setup", Payload: payload,
		ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r)})
}

// setupReviewed conferma (o toglie la conferma) che un passo con contenuti di partenza è stato riguardato:
// da «di partenza, da rivedere» diventa «fatto». Solo i passi che possono avere contenuti di partenza.
func (s *Server) setupReviewed(on bool) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		step := r.PathValue("key")
		if !slices.Contains([]string{"spaces", "process", "assessments", "bodies"}, step) {
			s.EngineError(w, r, engine.InvalidCode("validation.setup.step_invalid", "key", "questo passo non ha contenuti di partenza da confermare"))
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*setupState, error) {
			ctx := r.Context()
			if err := setup.SetStepReviewed(ctx, tx, step, p.MemberID, on); err != nil {
				return nil, err
			}
			if err := setupAudit(ctx, tx, r, p, "setup.step.review", map[string]any{"step": step, "reviewed": on}); err != nil {
				return nil, err
			}
			return s.computeSetup(ctx, tx, p.TenantID)
		})
	}
}
