package elements

import (
	"context"
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	demandhttp "regia/internal/api/demand"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/change"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/work"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/modules"
)

// search cerca elementi con il linguaggio di query `q`, a pagine (`limit`, `cursor`), anche limitandosi a un programma (`program`).
// Una query di una sola parola che è un codice di catalogo mette l'elemento in testa alla prima pagina.
func (s *Server) search(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	var page searchPage
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		page.Page, err = s.Engine.SearchInProgram(r.Context(), tx, shared.ActorOf(r, p), q.Get("q"), limit, q.Get("cursor"), q.Get("program"))
		if err != nil {
			return err
		}
		// Etichette dei riferimenti dei campi personalizzati, per le colonne della tabella.
		page.Labels, err = engine.PageLabels(r.Context(), tx, page.Items)
		if err != nil {
			return err
		}
		if q.Get("changes") == "1" {
			ids := reviewCandidateIDs(page.Items)
			if len(ids) > 0 {
				if page.Review, err = change.ScopeReviewIDs(r.Context(), tx, ids); err != nil {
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
				if page.Documents, err = knowledge.PageVersions(r.Context(), tx, keys); err != nil {
					return err
				}
			}
		}
		// Etichette (tag) degli elementi della pagina: una sola query per pagina.
		if err = engine.AttachTags(r.Context(), tx, shared.ActorOf(r, p).MemberID, page.Items); err != nil || q.Get("demand") != "1" {
			return err
		}
		var ids []string
		for _, el := range page.Items {
			if el.TypeKey == demand.TypeKey {
				ids = append(ids, el.ID)
			}
		}
		page.Demand, err = s.Demand.Columns(r.Context(), tx, ids)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, page)
}

func reviewCandidateIDs(items []*engine.Element) []string {
	var ids []string
	for _, el := range items {
		if el.TypeKey == "change" && el.State != "Registrato" && el.StateCategory != "cancelled" && el.StateCategory != "done" {
			ids = append(ids, el.ID)
		}
	}
	return ids
}

type elementDetail struct {
	Element      *engine.Element      `json:"element"`
	Stakeholders []engine.Stakeholder `json:"stakeholders"`
	// MyRoles: i ruoli che chi guarda ha su questo elemento, anche tramite un gruppo o un'unità.
	MyRoles             []string                  `json:"my_roles"`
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
	// Confidential: riservatezza della richiesta e chi la vede (confidentiality.go).
	Confidential *engine.Confidentiality `json:"confidential"`
	// ProjectLed: il processo della richiesta fa nascere il progetto da solo (regola create_project). Valutazioni,
	// requisiti, piano e gate di rilascio stanno allora sul progetto: la richiesta non ne mostra le schede.
	ProjectLed bool `json:"project_led,omitempty"`
	// Frozen: la richiesta è in portafoglio e l'organizzazione ha scelto che da lì si cambi solo il budget
	// (demand/frozen.go): la pagina toglie i comandi di modifica del contenuto e lo dice. Falso per chi amministra,
	// che modifica d'ufficio.
	Frozen bool `json:"frozen,omitempty"`
	// CanWrite: chi guarda può modificare questo elemento (organizzazione, unità, spazio, incarico, ciò che ha aperto o
	// gli è affidato). La pagina offre i comandi solo a lui: i permessi in /me non dicono su quale elemento valgono.
	CanWrite bool `json:"can_write"`
	// PreviousKeys: chiavi che l'elemento aveva prima (rinumerazione per tipo, engine/keys.go).
	PreviousKeys []string `json:"previous_keys,omitempty"`
}

// getType restituisce la definizione di un tipo di elemento.
func (s *Server) getType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var t *engine.TypeInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		t, err = engine.LoadType(r.Context(), tx, r.PathValue("key"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, t)
}

// getElement restituisce un elemento con i coinvolti e i passaggi di fase disponibili.
func (s *Server) getElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out elementDetail
	actor := shared.ActorOf(r, p)
	if err := s.confAdminOpen(r, p, actor); err != nil {
		s.EngineError(w, r, err)
		return
	}
	off, err := s.ModulesOff(r.Context(), p.TenantID)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	hidden := false
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		ctx := r.Context()
		el, err := s.Engine.Get(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return err
		}
		out.Element = el
		if out.CanWrite, err = s.Engine.WriteBySpace(ctx, tx, actor, el); err != nil {
			return err
		}
		if hidden = modules.Hidden(off, el.TypeKey); hidden {
			return nil
		}
		if err := loadElementRoles(ctx, tx, actor, &out); err != nil {
			return err
		}
		if out.Transitions, err = s.Engine.Available(ctx, tx, actor, el); err != nil {
			return err
		}
		// Passaggi riservati a un ruolo che chi guarda non ha: forzabili da chi amministra, o da leggere.
		if out.ReservedTransitions, err = s.Engine.Reserved(ctx, tx, actor, el); err != nil {
			return err
		}
		if out.Phases, out.Process, err = s.Engine.Phases(ctx, tx, el); err != nil {
			return err
		}
		if out.CustomFields, err = s.Engine.FieldViews(ctx, tx, el); err != nil {
			return err
		}
		out.ProjectLed = (&demandhttp.Server{State: s.State}).ProjectLed(ctx, tx, el)
		var locks []*engine.FieldLock
		for i := range out.CustomFields {
			if l := out.CustomFields[i].Locked; l != nil {
				locks = append(locks, l)
			}
		}
		if err := s.Engine.LocksFor(ctx, tx, actor, el, locks...); err != nil {
			return err
		}
		if s.Architecture != nil {
			if err := s.loadElementArchitecture(ctx, tx, actor, &out); err != nil {
				return err
			}
		}
		if el.TypeKey == demand.TypeKey {
			if err := s.loadElementDemand(ctx, tx, actor, &out); err != nil {
				return err
			}
		}
		if out.Confidential, err = s.Engine.ConfidentialityOf(ctx, tx, actor, el); err != nil {
			return err
		}
		if out.PreviousKeys, err = engine.PreviousKeys(ctx, tx, el.ID); err != nil {
			return err
		}
		out.Approvals, err = s.Approvals.ForElement(ctx, tx, actor, el.ID)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if hidden {
		shared.ModuleDisabled(w, r, modules.OfType(out.Element.TypeKey))
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func loadElementRoles(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *elementDetail) error {
	var err error
	if out.Stakeholders, err = engine.Stakeholders(ctx, tx, out.Element.ID); err != nil {
		return err
	}
	out.MyRoles, err = engine.RolesHeldBy(ctx, tx, out.Element.ID, actor.MemberID)
	return err
}

func (s *Server) loadElementArchitecture(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *elementDetail) error {
	el := out.Element
	var err error
	switch el.TypeKey {
	case architecture.ImpactType:
		if out.Impact, err = s.Architecture.ImpactView(ctx, tx, el.ID); err != nil {
			return err
		}
		// La stima che il processo chiede per una fase già raggiunta si cambia, non si svuota: la scheda lo dice prima.
		if out.Impact != nil && out.Impact.EffortDays != nil {
			n, err := s.Engine.ClearNeedOf(ctx, tx, el, "person_days", "Stima in giornate", "person_days")
			if err != nil {
				return err
			}
			if n != nil {
				n.ByAdmin = engine.ActsAsAdmin(actor)
				out.Impact.EffortNeeded = n
			}
		}
	case architecture.AppType:
		if out.Application, err = s.Architecture.Application(ctx, tx, el.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) loadElementDemand(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *elementDetail) error {
	el := out.Element
	var err error
	if out.Demand, err = s.Demand.View(ctx, tx, el.ID); err != nil {
		return err
	}
	if !engine.ActsAsAdmin(actor) {
		if out.Frozen, err = s.Demand.Frozen(ctx, tx, el); err != nil {
			return err
		}
	}
	if out.Demand != nil {
		if err := s.lockAccess(ctx, tx, actor, el, out.Demand.Locks); err != nil {
			return err
		}
	}
	if out.Demand != nil && engine.ActsAsAdmin(actor) {
		for k, n := range out.Demand.Needed {
			n.ByAdmin = true
			out.Demand.Needed[k] = n
		}
	}
	return nil
}

// updateElement modifica titolo, testo e campi di un elemento; i campi non indicati restano come sono.
// `version` deve essere quella corrente. Con `ask=true` una modifica che cambia processo o fase, o chiude valutazioni e documenti, non viene salvata e risponde 409 `element.confirm_change` con gli effetti; chi conferma rimanda la stessa modifica senza `ask`.
func (s *Server) updateElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Il corpo resta dichiarato qui: i campi personalizzati dipendono dal tipo (li definisce l'organizzazione),
	// quindi chiavi e tipi non sono noti.
	var in struct {
		Version  int            `json:"version"`
		Title    *string        `json:"title"`
		BodyText *string        `json:"body_text"`
		Fields   map[string]any `json:"fields"`
		// Ask: se la modifica cambia il processo o la fase, o chiude valutazioni e documenti, non salvarla e dillo
		// (409 element.confirm_change, con gli effetti). Chi conferma rimanda la stessa modifica senza ask.
		Ask bool `json:"ask"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if shared.PatchField(r, "title") == shared.PatchNull {
		shared.ProblemField(w, r, http.StatusUnprocessableEntity, "validation", i18n.T(i18n.Lang(r.Context()), "request.patch.title"), "title")
		return
	}
	if shared.PatchField(r, "body_text") == shared.PatchNull {
		in.BodyText = new(string)
	}
	var el *engine.Element
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		actor := shared.ActorOf(r, p)
		update := s.Engine.Update
		if in.Ask {
			update = s.Engine.UpdateAsking
		}
		var err error
		el, err = update(r.Context(), tx, actor, r.PathValue("id"),
			engine.UpdateInput{Version: in.Version, Title: in.Title, BodyText: in.BodyText, Fields: in.Fields, Manual: true})
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, el)
}

// transition porta un elemento in un'altra fase, con un commento facoltativo.
// Con `override=true` chi amministra l'organizzazione scavalca d'ufficio i controlli non superati; la motivazione va in `comment`.
func (s *Server) transition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in transitionRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var el *engine.Element
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		el, err = s.Engine.Transition(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.To, in.Comment, engine.TransitionOpts{Override: in.Override})
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, el)
}

// activity restituisce le ultime 200 voci della storia di un elemento, dalla più vecchia. `before` chiede le 200 prima di quella voce (lo dà `previous`), `after` le prime 200 che la seguono.
func (s *Server) activity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	page := engine.HistoryPage{Limit: 200}
	page.After, _ = strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	page.Before, _ = strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	var items []engine.Activity
	var previous *int64
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		el, err := s.Engine.Get(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		if err != nil {
			return err
		}
		ctx := shared.LangCtx(r.Context(), tx, p)
		hours, err := work.HoursOf(ctx, tx, shared.ActorOf(r, p))
		if err != nil {
			return err
		}
		var more bool
		if items, more, err = engine.History(ctx, tx, el.ID, page, hours); err != nil {
			return err
		}
		if more && page.After == 0 { // prima di togliere le voci nascoste: la pagina può restarne senza nessuna
			first := items[0].ID
			previous = &first
		}
		if items, err = devsecops.VisibleHistory(ctx, tx, items); err != nil {
			return err
		}
		return s.Engine.Describe(ctx, tx, shared.ActorOf(r, p), el.ID, items)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, historyResponse{Items: items, Previous: previous})
}

// MemberView riusa la rappresentazione delle persone selezionabili definita dal servizio di amministrazione.
type MemberView = admin.MemberChoice

// setConfidential marca o smarca la richiesta come riservata e imposta chi la vede.
func (s *Server) setConfidential(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in confidentialRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.Confidentiality
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.SetConfidential(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.On, in.Members, in.Groups)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// confAdminOpen: la prima volta che chi amministra apre una richiesta riservata di cui non è nel pubblico ne resta
// traccia (engine/config/confidential_admin.go). Non gli si chiede perché.
func (s *Server) confAdminOpen(r *http.Request, p *auth.Principal, actor engine.Actor) error {
	if !engine.ActsAsAdmin(actor) {
		return nil
	}
	var rootID string
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil // l'errore lo dà la lettura vera
		}
		rootID, err = engine.ConfAdminPending(r.Context(), tx, actor, el.ID)
		return err
	})
	if err != nil || rootID == "" {
		return err
	}
	return s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return engine.RecordConfAdminRead(r.Context(), tx, actor, rootID)
	})
}
