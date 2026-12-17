package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Primo avvio guidato (usabilità, proposta 7B; migrazione 0061).
//
//	GET    /api/v1/avvio                                      i passi di «Inizia da qui», con lo stato calcolato
//	POST   /api/v1/avvio/chiudi    DELETE ...                 richiude / riapre la pagina
//	POST   /api/v1/avvio/passi/{key}/rivisto  DELETE ...      conferma / toglie la conferma di un passo «di partenza»
//	GET    /api/v1/avvio/modelli                              i modelli per tipo di azienda
//	GET    /api/v1/avvio/modelli/{key}                        anteprima: cosa crea, senza scrivere
//	POST   /api/v1/avvio/modelli/{key}                        applica il modello
//	GET    /api/v1/avvio/applicato                            cosa è applicato e in che stato
//	GET    /api/v1/avvio/applicato/processi/{key}             anteprima del ripristino di un processo
//	POST   /api/v1/avvio/applicato/processi/{key}/ripristina  riporta il processo al pacchetto di partenza
//	POST   /api/v1/avvio/applicato/cataloghi/{key}/verifica   conferma che i testi sono stati verificati
//
// Tutto richiede tenant.admin: i passi sono per chi configura l'organizzazione.
func (s *Server) avvioRoutes(mux *http.ServeMux) {
	s.launchRoutes(mux)
	mux.HandleFunc("GET /api/v1/avvio", can(rbac.TenantAdmin, s.avvioSteps))
	mux.HandleFunc("POST /api/v1/avvio/passi/{key}/rivisto", can(rbac.TenantAdmin, s.avvioReviewed(true)))
	mux.HandleFunc("DELETE /api/v1/avvio/passi/{key}/rivisto", can(rbac.TenantAdmin, s.avvioReviewed(false)))
	mux.HandleFunc("POST /api/v1/avvio/chiudi", can(rbac.TenantAdmin, s.avvioClose(true)))
	mux.HandleFunc("DELETE /api/v1/avvio/chiudi", can(rbac.TenantAdmin, s.avvioClose(false)))
	mux.HandleFunc("GET /api/v1/avvio/modelli", can(rbac.TenantAdmin, s.avvioModels))
	mux.HandleFunc("GET /api/v1/avvio/modelli/{key}", can(rbac.TenantAdmin, s.avvioPreview))
	mux.HandleFunc("POST /api/v1/avvio/modelli/{key}", can(rbac.TenantAdmin, s.avvioApply))
	mux.HandleFunc("GET /api/v1/avvio/applicato", can(rbac.TenantAdmin, s.avvioApplied))
	mux.HandleFunc("GET /api/v1/avvio/applicato/processi/{key}", can(rbac.TenantAdmin, s.avvioRestorePreview))
	mux.HandleFunc("POST /api/v1/avvio/applicato/processi/{key}/ripristina", can(rbac.TenantAdmin, s.avvioRestore))
	mux.HandleFunc("POST /api/v1/avvio/applicato/cataloghi/{key}/verifica", can(rbac.TenantAdmin, s.avvioVerify))
}

// avvioStep è un passo della checklist; lo stato lo calcola il sistema da ciò che c'è nel tenant.
type avvioStep struct {
	Key string `json:"key"`
	// Done: il passo è fatto (o non serve, con NotNeeded).
	Done      bool `json:"done"`
	NotNeeded bool `json:"not_needed,omitempty"`
	// Starter: c'è già qualcosa, ma viene dal modello o dall'avvio dell'organizzazione e nessuno l'ha riguardato:
	// «di partenza, da rivedere». Non conta tra i passi fatti finché qualcuno non lo conferma (avvio_passi_rivisti)
	// o non lo cambia a mano.
	Starter bool `json:"starter,omitempty"`
	// Count: quanti oggetti lo soddisfano (persone, team, organi…), per la frase sotto il titolo.
	Count int `json:"count"`
	// Reason: perché un passo con oggetti già presenti resta da fare (oggi solo «ruoli_scoperti» per «Persone»:
	// ci sono colleghi, ma qualche azione non ha nessuno che la faccia). Senza, la frase «Per ora ci sei solo tu»
	// sarebbe falsa (verifica di usabilità N11).
	Reason string `json:"reason,omitempty"`
}

type avvioState struct {
	Steps  []avvioStep `json:"steps"`
	Done   int         `json:"done"`
	Total  int         `json:"total"`
	Closed bool        `json:"closed"`
	// Model: il modello applicato per ultimo (vuoto = nessuno).
	Model string `json:"model"`
	// RoleGaps: azioni che fermano il lavoro di un modulo acceso e che nessuno, a parte
	// l'amministratore, può fare («Chi fa cosa»). Tengono aperto il passo «Persone».
	RoleGaps int `json:"role_gaps"`
}

func (s *Server) computeAvvio(ctx context.Context, tx pgx.Tx, tenantID string) (*avvioState, error) {
	off, err := s.modulesOff(ctx, tenantID)
	if err != nil {
		off = map[string]bool{}
	}
	one := func(sql string) (int, error) {
		var n int
		err := tx.QueryRow(ctx, sql).Scan(&n)
		return n, err
	}
	out := &avvioState{Steps: []avvioStep{}}
	if err := tx.QueryRow(ctx, `select coalesce((select key from avvio_applicazioni where kind = 'modello' order by applied_at desc limit 1), '')`).Scan(&out.Model); err != nil {
		return nil, err
	}
	hasModel := out.Model != ""
	add := func(key string, count int, done, notNeeded bool) {
		out.Steps = append(out.Steps, avvioStep{Key: key, Count: count, Done: done || notNeeded, NotNeeded: notNeeded})
	}
	// Passi con contenuti di partenza: fatti se qualcuno li ha riguardati o cambiati a mano, altrimenti «di partenza».
	reviewedRows, err := tx.Query(ctx, `select step from avvio_passi_rivisti`)
	if err != nil {
		return nil, err
	}
	reviewed, err := pgx.CollectRows(reviewedRows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	addStarter := func(key string, count int, hasContent, byHand, notNeeded bool) {
		done := slices.Contains(reviewed, key) || byHand
		out.Steps = append(out.Steps, avvioStep{Key: key, Count: count, Done: (done && hasContent) || notNeeded, NotNeeded: notNeeded, Starter: hasContent && !done && !notNeeded})
	}

	n, err := one(`select count(*) from tenant_language`)
	if err != nil {
		return nil, err
	}
	add("organizzazione", n, n > 0, false)

	n, err = one(`select count(*) from tenant_modules`)
	if err != nil {
		return nil, err
	}
	add("moduli", n, n > 0 || hasModel, false)

	n, err = one(`select (select count(*) from members) + (select count(*) from invitations)`)
	if err != nil {
		return nil, err
	}
	// Persone: fatto quando c'è qualcuno oltre a chi configura e, nei moduli accesi, ogni azione che
	// ferma il lavoro ha almeno una persona con il ruolo («Chi fa cosa», chi_fa_cosa.go).
	cov, err := dutiesCoverage(ctx, tx, off)
	if err != nil {
		return nil, err
	}
	out.RoleGaps = blockingGaps(cov)
	add("persone", n-1, n > 1 && out.RoleGaps == 0, false)
	if n > 1 && out.RoleGaps > 0 {
		out.Steps[len(out.Steps)-1].Reason = "ruoli_scoperti"
	}

	n, err = one(`select count(*) from teams where not archived`)
	if err != nil {
		return nil, err
	}
	add("team", n, n > 0, false)

	// Spazi di lavoro: fatto quando ce n'è almeno uno e ognuno ha un responsabile.
	n, err = one(`select count(*) from spaces where not archived`)
	if err != nil {
		return nil, err
	}
	noLead, err := one(`select (select count(*) from spaces where not archived and kind = 'knowledge' and lead_id is null)
		+ (select count(*) from teams where not archived and delivery_space_id is not null and lead_id is null)`)
	if err != nil {
		return nil, err
	}
	addStarter("spazi", n, n > 0, false, false)
	if noLead > 0 {
		// Uno spazio senza responsabile non è «da rivedere»: manca proprio, e il passo resta da fare.
		out.Steps[len(out.Steps)-1].Starter = false
		out.Steps[len(out.Steps)-1].Done = false
	}

	n, err = one(`select count(*) from process_versions v join process_definitions d on d.id = v.process_id
		join element_types t on t.id = d.type_id where t.key = 'business_request' and v.status = 'published' and v.number > 1`)
	if err != nil {
		return nil, err
	}
	addStarter("processo", n, n > 0 || hasModel, n > 0 && !hasModel, off["demand"])

	// Valutazioni e approvazioni: i tipi di valutazione e le regole di approvazione.
	n, err = one(`select (select count(*) from review_types where not archived) + (select count(*) from approval_policies where active and stage not like '@%')`)
	if err != nil {
		return nil, err
	}
	addStarter("valutazioni", n, n > 0 || hasModel, false, off["demand"])

	n, err = one(`select count(*) from governance_bodies where not archived`)
	if err != nil {
		return nil, err
	}
	more, err := one(`select count(*) from (select body_id from governance_body_members group by body_id having count(*) > 1) x`)
	if err != nil {
		return nil, err
	}
	addStarter("organi", n, n > 0, more > 0, off["demand"])

	n, err = one(`select count(distinct f.id) from frameworks f join framework_versions v on v.framework_id = f.id
		where f.owner_tenant_id = app_tenant() and v.status = 'published'`)
	if err != nil {
		return nil, err
	}
	add("norme", n, n > 0, off["grc"])

	// Codice e vulnerabilità: fatto quando c'è un'integrazione attiva con GitHub, Gitea o GitLab
	// (da lì «Prepara le vulnerabilità» dice, applicazione per applicazione, cosa manca).
	n, err = one(`select count(*) from integrations where active and kind in ('github', 'gitea', 'gitlab')`)
	if err != nil {
		return nil, err
	}
	add("codice", n, n > 0, off["devsecops"])

	n, err = one(`select count(*) from elements e join element_types t on t.id = e.type_id where t.key = 'business_request'`)
	if err != nil {
		return nil, err
	}
	add("richiesta", n, n > 0, off["demand"])

	for _, st := range out.Steps {
		out.Total++
		if st.Done {
			out.Done++
		}
	}
	err = tx.QueryRow(ctx, `select exists (select 1 from avvio_stato)`).Scan(&out.Closed)
	return out, err
}

func (s *Server) avvioSteps(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*avvioState, error) {
		return s.computeAvvio(r.Context(), tx, p.TenantID)
	})
}

func (s *Server) avvioClose(closed bool) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*avvioState, error) {
			ctx := r.Context()
			var err error
			if closed {
				_, err = tx.Exec(ctx, `insert into avvio_stato (tenant_id, closed_by) values (app_tenant(), $1)
					on conflict (tenant_id) do update set closed_by = excluded.closed_by, closed_at = now()`, p.MemberID)
			} else {
				_, err = tx.Exec(ctx, `delete from avvio_stato`)
			}
			if err != nil {
				return nil, err
			}
			return s.computeAvvio(ctx, tx, p.TenantID)
		})
	}
}

// avvioAudit registra nel registro di audit un'azione del primo avvio.
func avvioAudit(ctx context.Context, tx pgx.Tx, r *http.Request, p *auth.Principal, action string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "avvio", Payload: payload,
		ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: clientIP(r)})
}

// avvioReviewed conferma (o toglie la conferma) che un passo con contenuti di partenza è stato riguardato:
// da «di partenza, da rivedere» diventa «fatto». Solo i passi che possono avere contenuti di partenza.
func (s *Server) avvioReviewed(on bool) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		step := r.PathValue("key")
		if !slices.Contains([]string{"spazi", "processo", "valutazioni", "organi"}, step) {
			s.engineError(w, r, engine.InvalidCode("validation.avvio.step_invalid", "key", "questo passo non ha contenuti di partenza da confermare"))
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*avvioState, error) {
			ctx := r.Context()
			var err error
			if on {
				_, err = tx.Exec(ctx, `insert into avvio_passi_rivisti (tenant_id, step, reviewed_by) values (app_tenant(), $1, $2)
					on conflict (tenant_id, step) do update set reviewed_by = excluded.reviewed_by, reviewed_at = now()`, step, p.MemberID)
			} else {
				_, err = tx.Exec(ctx, `delete from avvio_passi_rivisti where step = $1`, step)
			}
			if err != nil {
				return nil, err
			}
			if err := avvioAudit(ctx, tx, r, p, "avvio.step.review", map[string]any{"step": step, "reviewed": on}); err != nil {
				return nil, err
			}
			return s.computeAvvio(ctx, tx, p.TenantID)
		})
	}
}
