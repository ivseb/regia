package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func actorOf(r *http.Request, p *auth.Principal) engine.Actor {
	return engine.Actor{AccountID: p.AccountID, MemberID: p.MemberID, Permissions: p.Permissions, IP: clientIP(r), Person: true}
}

// inTenant richiede una sessione con un tenant attivo; i permessi fini li verifica il motore.
func inTenant(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return authed(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.TenantID == "" {
			writeProblem(w, r, http.StatusForbidden, "tenant.required", "nessun tenant attivo")
			return
		}
		h(w, r, p)
	})
}

// engineError traduce gli errori del dominio in risposte HTTP.
func (s *Server) engineError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *engine.ValidationError
	var qe *engine.QueryError
	var cc *engine.ErrConfirmChange
	var tr *engine.TypeReadError
	switch {
	case errors.As(err, &tr):
		// Lettura per tipo (engine/lettura_tipo.go): l'elemento c'è, manca il permesso di leggerne il tipo.
		params := map[string]any{"perm": tr.Perm, "type": tr.TypeKey}
		switch tr.TypeKey {
		case "risk":
			writeProblemParams(w, r, http.StatusForbidden, "element.read_denied.risk", "Questo rischio "+tr.Error()+".", params)
		case "incident":
			writeProblemParams(w, r, http.StatusForbidden, "element.read_denied.incident", "Questo incidente "+tr.Error()+".", params)
		case "ict_provider":
			writeProblemParams(w, r, http.StatusForbidden, "element.read_denied.ict_provider", "Questo fornitore "+tr.Error()+".", params)
		default:
			writeProblemParams(w, r, http.StatusForbidden, "element.read_denied", "Questo elemento "+tr.Error()+".", params)
		}
	case errors.As(err, &qe):
		// Errore della query con la posizione (unità UTF-16), per sottolinearlo nella barra.
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		writeJSONBody(w, map[string]any{"type": "about:blank", "title": "Unprocessable Entity", "status": http.StatusUnprocessableEntity,
			"detail": qe.Msg, "code": "query.invalid", "field": "q", "pos": qe.Pos, "end": qe.End, "request_id": requestID(r.Context())})
	case errors.As(err, &ve):
		pr := Problem{Type: "about:blank", Title: "Unprocessable Entity", Status: http.StatusUnprocessableEntity,
			Detail: ve.Error(), Code: cmp.Or(ve.Code, "validation"), RequestID: requestID(r.Context())}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(pr.Status)
		body := map[string]any{"type": pr.Type, "title": pr.Title, "status": pr.Status, "detail": pr.Detail,
			"code": pr.Code, "field": ve.Field, "request_id": pr.RequestID}
		if len(ve.Params) > 0 {
			body["params"] = ve.Params
		}
		writeJSONBody(w, body)
	case errors.As(err, &cc):
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusConflict)
		writeJSONBody(w, map[string]any{"type": "about:blank", "title": "Conflict", "status": http.StatusConflict,
			"detail": cc.Error(), "code": "element.confirm_change", "effects": cc.Effects, "request_id": requestID(r.Context())})
	case errors.Is(err, engine.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "element.not_found", err.Error())
	case errors.Is(err, engine.ErrForbidden):
		writeProblem(w, r, http.StatusForbidden, "auth.forbidden", err.Error())
	case errors.Is(err, engine.ErrProposalClosed):
		writeProblem(w, r, http.StatusConflict, "quattro_occhi.closed", err.Error())
	case errors.Is(err, engine.ErrProposalStale):
		writeProblem(w, r, http.StatusConflict, "quattro_occhi.stale", err.Error())
	case errors.Is(err, engine.ErrConflict):
		writeProblem(w, r, http.StatusConflict, "element.version_conflict", err.Error())
	case errors.Is(err, approval.ErrNotPending), errors.Is(err, approval.ErrNotYourTurn):
		writeProblem(w, r, http.StatusConflict, "approval.state", err.Error())
	default:
		s.internal(w, r, err)
	}
}

func (s *Server) search(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	type documentVersion struct {
		Current    int  `json:"current"`
		Approved   *int `json:"approved"`
		Controlled bool `json:"controlled"`
	}
	var page struct {
		Review    []string                   `json:"review,omitempty"`
		Documents map[string]documentVersion `json:"documents,omitempty"`
		engine.Page
		// Demand: colonne della domanda per le richieste della pagina (solo con demand=1).
		Demand map[string]demand.Column `json:"demand,omitempty"`
	}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		page.Page, err = s.eng.Search(r.Context(), tx, actorOf(r, p), q.Get("q"), limit, q.Get("cursor"))
		if err != nil {
			return err
		}
		// Etichette dei riferimenti dei campi personalizzati, per le colonne della tabella.
		page.Labels, err = engine.PageLabels(r.Context(), tx, page.Items)
		if err != nil {
			return err
		}
		if q.Get("changes") == "1" {
			var ids []string
			for _, el := range page.Items {
				if el.TypeKey == "change" && el.State != "Registrato" && el.StateCategory != "cancelled" && el.StateCategory != "done" {
					ids = append(ids, el.ID)
				}
			}
			if len(ids) > 0 {
				rows, err := tx.Query(r.Context(), `select element_id::text from changes where element_id=any($1::uuid[]) and scope_review<>''`, ids)
				if err != nil {
					return err
				}
				page.Review, err = pgx.CollectRows(rows, pgx.RowTo[string])
				if err != nil {
					return err
				}
			}
		}
		// Solo documenti già filtrati dal motore per organizzazione, ruolo e spazio.
		if q.Get("documents") == "1" {
			var keys []string
			for _, el := range page.Items {
				if el.TypeKey == "page" {
					keys = append(keys, el.ID)
				}
			}
			if len(keys) > 0 {
				rows, err := tx.Query(r.Context(), `select element_id::text, version, approved_version, controlled
                    from kb_pages where element_id = any($1::uuid[])`, keys)
				if err != nil {
					return err
				}
				defer rows.Close()
				page.Documents = make(map[string]documentVersion)
				for rows.Next() {
					var id string
					var v documentVersion
					if err := rows.Scan(&id, &v.Current, &v.Approved, &v.Controlled); err != nil {
						return err
					}
					page.Documents[id] = v
				}
				if err := rows.Err(); err != nil {
					return err
				}
			}
		}
		// Etichette (tag) degli elementi della pagina: una sola query per pagina.
		if err = engine.AttachTags(r.Context(), tx, actorOf(r, p).MemberID, page.Items); err != nil || q.Get("demand") != "1" {
			return err
		}
		var ids []string
		for _, el := range page.Items {
			if el.TypeKey == demand.TypeKey {
				ids = append(ids, el.ID)
			}
		}
		page.Demand, err = s.demand.Columns(r.Context(), tx, ids)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

type elementDetail struct {
	Element             *engine.Element           `json:"element"`
	Stakeholders        []engine.Stakeholder      `json:"stakeholders"`
	Transitions         []engine.TransitionView   `json:"transitions"`
	ReservedTransitions []engine.TransitionView   `json:"reserved_transitions"`
	Demand              *demand.View              `json:"demand,omitempty"`
	Approvals           []approval.RequestView    `json:"approvals"`
	Impact              *architecture.Impact      `json:"impact,omitempty"`
	Application         *architecture.Application `json:"application,omitempty"`
	Phases              []engine.State            `json:"phases"`
	Process             *engine.ProcessRef        `json:"process"`
	// CustomFields: campi personalizzati del tipo con valore, visibilità e obbligatorietà.
	CustomFields []engine.FieldView `json:"custom_fields"`
	// Confidential: riservatezza della richiesta e chi la vede (riservatezza.go).
	Confidential *engine.Confidentiality `json:"confidential"`
	// ProjectLed: il processo della richiesta fa nascere il progetto da solo (regola create_project). Valutazioni,
	// requisiti, piano e gate di rilascio stanno allora sul progetto: la richiesta non ne mostra le schede.
	ProjectLed bool `json:"project_led,omitempty"`
	// Frozen: la richiesta è in portafoglio e l'organizzazione ha scelto che da lì si cambi solo il budget
	// (demand/congelata.go): la pagina toglie i comandi di modifica del contenuto e lo dice. Falso per chi amministra,
	// che modifica d'ufficio.
	Frozen bool `json:"frozen,omitempty"`
	// PreviousKeys: chiavi che l'elemento aveva prima (rinumerazione per tipo, engine/chiavi.go).
	PreviousKeys []string `json:"previous_keys,omitempty"`
}

// projectLed: il processo che la richiesta segue fa nascere il progetto da solo (una regola con l'azione
// create_project). Da lì in poi valutazioni, requisiti, piano e gate di rilascio si seguono sul progetto.
func (s *Server) projectLed(ctx context.Context, tx pgx.Tx, el *engine.Element) bool {
	if el.TypeKey != projects.RequestType {
		return false
	}
	wf := s.loadPcWorkflow(ctx, tx, el)
	return wf != nil && slices.ContainsFunc(wf.Rules, func(r engine.Rule) bool {
		return slices.ContainsFunc(r.Actions, func(a engine.Action) bool { return a.Kind == projects.ActionCreateProject })
	})
}

func (s *Server) getType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var t *engine.TypeInfo
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		t, err = engine.LoadType(r.Context(), tx, r.PathValue("key"))
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) getElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out elementDetail
	actor := actorOf(r, p)
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		ctx := r.Context()
		el, err := s.eng.Get(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return err
		}
		out.Element = el
		if out.Stakeholders, err = engine.Stakeholders(ctx, tx, el.ID); err != nil {
			return err
		}
		if out.Transitions, err = s.eng.Available(ctx, tx, actor, el); err != nil {
			return err
		}
		// Passaggi riservati a un ruolo che chi guarda non ha: forzabili da chi amministra, o da leggere.
		if out.ReservedTransitions, err = s.eng.Reserved(ctx, tx, actor, el); err != nil {
			return err
		}
		if out.Phases, out.Process, err = s.eng.Phases(ctx, tx, el); err != nil {
			return err
		}
		if out.CustomFields, err = s.eng.FieldViews(ctx, tx, el); err != nil {
			return err
		}
		out.ProjectLed = s.projectLed(ctx, tx, el)
		if engine.ActsAsAdmin(actor) { // i campi bloccati per fase restano modificabili d'ufficio
			for i := range out.CustomFields {
				if l := out.CustomFields[i].Locked; l != nil {
					l.ByAdmin = true
				}
			}
		}
		if s.arch != nil {
			switch el.TypeKey {
			case architecture.ImpactType:
				if out.Impact, err = s.arch.ImpactView(ctx, tx, el.ID); err != nil {
					return err
				}
				// La stima che il processo chiede per una fase già raggiunta si cambia, non si svuota: la scheda lo dice prima.
				if out.Impact != nil && out.Impact.EffortDays != nil {
					n, err := s.eng.ClearNeedOf(ctx, tx, el, "giornate", "Stima in giornate", "giornate")
					if err != nil {
						return err
					}
					if n != nil {
						n.ByAdmin = engine.ActsAsAdmin(actor)
						out.Impact.EffortNeeded = n
					}
				}
			case architecture.AppType:
				if out.Application, err = s.arch.Application(ctx, tx, el.ID); err != nil {
					return err
				}
			}
		}
		if el.TypeKey == demand.TypeKey {
			if out.Demand, err = s.demand.View(ctx, tx, el.ID); err != nil {
				return err
			}
			if !engine.ActsAsAdmin(actor) {
				if out.Frozen, err = s.demand.Frozen(ctx, tx, el); err != nil {
					return err
				}
			}
			if out.Demand != nil && engine.ActsAsAdmin(actor) {
				for k, l := range out.Demand.Locks {
					l.ByAdmin = true
					out.Demand.Locks[k] = l
				}
				for k, n := range out.Demand.Needed {
					n.ByAdmin = true
					out.Demand.Needed[k] = n
				}
			}
		}
		if out.Confidential, err = s.eng.ConfidentialityOf(ctx, tx, actor, el); err != nil {
			return err
		}
		if out.PreviousKeys, err = engine.PreviousKeys(ctx, tx, el.ID); err != nil {
			return err
		}
		out.Approvals, err = s.approvals.ForElement(ctx, tx, actor, el.ID)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Version  int            `json:"version"`
		Title    *string        `json:"title"`
		BodyText *string        `json:"body_text"`
		Fields   map[string]any `json:"fields"`
		// Ask: se la modifica cambia il processo o la fase, o chiude valutazioni e documenti, non salvarla e dillo
		// (409 element.confirm_change, con gli effetti). Chi conferma rimanda la stessa modifica senza ask.
		Ask bool `json:"ask"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	var el *engine.Element
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		actor := actorOf(r, p)
		update := s.eng.Update
		if in.Ask {
			update = s.eng.UpdateAsking
		}
		var err error
		el, err = update(r.Context(), tx, actor, r.PathValue("id"),
			engine.UpdateInput{Version: in.Version, Title: in.Title, BodyText: in.BodyText, Fields: in.Fields, Manual: true})
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, el)
}

func (s *Server) transition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		To      string `json:"to"`
		Comment string `json:"comment"`
		// Override: chi amministra scavalca d'ufficio i controlli non superati, con la motivazione in comment.
		Override bool `json:"override"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	var el *engine.Element
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		el, err = s.eng.Transition(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.To, in.Comment, engine.TransitionOpts{Override: in.Override})
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, el)
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	var items []engine.Activity
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		el, err := s.eng.Get(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		if err != nil {
			return err
		}
		ctx := langCtx(r.Context(), tx, p)
		hours, err := work.HoursOf(ctx, tx, actorOf(r, p))
		if err != nil {
			return err
		}
		if items, err = engine.History(ctx, tx, el.ID, after, 200, hours); err != nil {
			return err
		}
		return s.eng.Describe(ctx, tx, actorOf(r, p), el.ID, items)
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ---------------------------------------------------------------------
// Demand
// ---------------------------------------------------------------------

func (s *Server) createRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.NewRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	var el *engine.Element
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		el, err = s.demand.Create(r.Context(), tx, actorOf(r, p), in)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	// Analisi all'invio (se accesa): in background, dopo il salvataggio; non ferma mai la creazione.
	s.startSubmitAnalysis(r, p, el)
	w.Header().Set("Location", "/api/v1/elements/"+el.Key)
	writeJSON(w, http.StatusCreated, el)
}

func (s *Server) updateRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.Data
	if !decodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	if in.OnlyBudget() {
		// In portafoglio il contenuto è fermo, ma il budget si cambia ancora (demand/congelata.go).
		ctx = demand.BudgetOnly(ctx)
	}
	err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		// Chiusa, in approvazione o ferma in portafoglio la richiesta non si modifica (ritirare l'approvazione, riaprire).
		if err := s.eng.CheckEditableByID(ctx, tx, actorOf(r, p), r.PathValue("id")); err != nil {
			return err
		}
		return s.demand.UpdateData(ctx, tx, actorOf(r, p), r.PathValue("id"), in)
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) inbox(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var items []approval.InboxItem
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if r.URL.Query().Get("type") == "change" {
			items, err = s.approvals.ChangeInbox(r.Context(), tx, actorOf(r, p))
		} else {
			items, err = s.approvals.Inbox(r.Context(), tx, actorOf(r, p))
		}
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Decision   string `json:"decision"`
		Comment    string `json:"comment"`
		Conditions string `json:"conditions"`
		// Le condizioni una per una, con responsabile e scadenza (G12).
		ConditionItems []approval.ConditionInput `json:"condition_items"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.approvals.Decide(r.Context(), tx, actorOf(r, p), r.PathValue("id"),
			approval.DecideInput{Decision: in.Decision, Comment: in.Comment, Conditions: in.Conditions, ConditionItems: in.ConditionItems})
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------
// Organizzazione
// ---------------------------------------------------------------------

func (s *Server) listOrgUnits(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var items []demand.OrgUnit
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		q, limit, ids := searchParams(r)
		items, err = demand.SearchOrgUnits(r.Context(), tx, likeEscape(q), limit, ids)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) createOrgUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.OrgUnit
	if !decodeJSON(w, r, &in) {
		return
	}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		in, err = demand.CreateOrgUnit(r.Context(), tx, actorOf(r, p), in)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, in)
}

type memberView struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	MemberType  string `json:"member_type"`
	// Email sotto il nome nelle tendine, per distinguere gli omonimi (verifica di usabilità K19); solo per
	// chi lavora nell'organizzazione, non per richiedenti e ospiti.
	Email string `json:"email,omitempty"`
	// Service: un utente di servizio (ha solo il ruolo «Pipeline»): scrive per conto della pipeline, non è una persona
	// da mettere in un organo (N22).
	Service bool `json:"service,omitempty"`
}

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var items []memberView
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		q, limit, ids := searchParams(r)
		// q cerca nel nome, ids restringe a quelle voci, limit 0 = tutti.
		showEmail := p.MemberType == "" || p.MemberType == "standard"
		// Il richiedente del portale non sfoglia l'elenco: senza una ricerca per nome o voci già scelte gli
		// restano le persone delle sue richieste (chi le ha in carico, gli stakeholder, chi vi ha commentato).
		restricted, search := portalNamesOnly(p, q, ids)
		mine := restricted && !search
		if restricted && search && len(ids) == 0 {
			limit = 20
		}
		rows, err := tx.Query(r.Context(), `select id, display_name, member_type, case when $4 then coalesce(email, '') else '' end,
			exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id where ra.member_id = members.id and ro.key = 'pipeline')
			  and not exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id where ra.member_id = members.id and ro.key is distinct from 'pipeline')
			from members
			where status = 'active' and ($1 = '' or display_name ilike '%' || $1 || '%')
			  and (cardinality($2::text[]) = 0 or id::text = any($2))
			  and (not $5 or id = $6 or exists (
			    select 1 from elements e
			    where e.tenant_id = members.tenant_id and e.deleted_at is null
			      and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			      and (e.reporter_id = $6 or exists (select 1 from stakeholders mine where mine.element_id = e.id
			            and (mine.member_id = $6 or mine.group_id in (select member_groups($6)))))
			      and (e.reporter_id = members.id or e.assignee_id = members.id
			           or exists (select 1 from stakeholders sh where sh.element_id = e.id and sh.member_id = members.id)
			           or exists (select 1 from comments c where c.element_id = e.id and c.author_id = members.id))))
			order by display_name, id limit nullif($3, 0)`, likeEscape(q), ids, limit, showEmail, mine, p.MemberID)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[memberView])
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// setConfidential marca o smarca la richiesta come riservata e imposta chi la vede.
func (s *Server) setConfidential(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		On      bool     `json:"on"`
		Members []string `json:"members"`
		Groups  []string `json:"groups"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	var out *engine.Confidentiality
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.eng.SetConfidential(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.On, in.Members, in.Groups)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
