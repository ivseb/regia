package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// orgCal è il calendario predefinito dell'organizzazione (chiusure e festività comprese): le
// scadenze degli SLA si contano in giorni lavorativi di quel calendario. Va letto prima di
// aprire un cursore sulla stessa transazione. In caso di errore vale il calendario integrato.
func orgCal(ctx context.Context, tx pgx.Tx) *calendar.Calendar {
	set, err := calendar.Load(ctx, tx)
	if err != nil {
		return calendar.Default
	}
	return set.Default()
}

// reviewRow è la riga di ext_review con i dati di tipo e team che servono al modulo.
type reviewRow struct {
	ID, Key, Title  string
	TypeID, TypeKey string
	TypeName, Scope string
	UnitID, Team    string
	LeadID          *string
	SLADays         int
	Deciders        string
	Outcomes        []Outcome
	TemplateID      string
	// RequestID è l'oggetto principale: la richiesta, oppure il progetto (OnProject);
	// ImpactID l'oggetto per applicazione: l'impatto, oppure il work package.
	RequestID         string
	ImpactID          *string
	OnProject         bool
	Mandatory         bool
	Stage             string
	Answers           map[string]storedAnswer
	SubmittedAt       *time.Time
	DueOn, PausedOn   *time.Time
	Outcome           *string
	OutcomeLabel      *string
	OutcomePolarity   *string
	DecisionNote      string
	DecidedAt         *time.Time
	DecidedBy         *string
	SupersededBy      *string
	OpenedByRule      *string
	RequiredMissing   int
	EscalationDays    *int
	ReminderDays      int
	RemindedAt        *time.Time
	OverdueNotifiedAt *time.Time
	EscalatedAt       *time.Time
	ElementStateCat   string
	ElementState      string
	ElementCreatedAt  time.Time
	ElementVersion    int
	ElementProcessVer *string
	SupersededByKey   *string
	DecidedByName     *string
}

// storedAnswer è la risposta corrente: valore, chi, quando, origine (manual | prefill | ai).
type storedAnswer struct {
	V   any       `json:"v"`
	By  *string   `json:"by"`
	At  time.Time `json:"at"`
	Src string    `json:"src"`
	// AI: la risposta viene da una proposta dell'AI accettata (o cambiata e accettata) da By.
	AI *AnswerAI `json:"ai,omitempty"`
}

// AnswerAI è l'origine di una risposta accettata da una proposta dell'AI.
type AnswerAI struct {
	Proposal string `json:"proposal"`
	Edited   bool   `json:"edited,omitempty"`
}

// reviewRowOf traduce la riga letta dal database; i due elenchi JSON (esiti e risposte correnti) si decodificano qui.
func reviewRowOf(x reviewsql.ReviewByIDRow) (*reviewRow, error) {
	r := &reviewRow{ID: x.ID, Key: sqlval.Deref(x.Ref), Title: x.Title, TypeID: x.TypeID, TypeKey: x.TypeKey, TypeName: x.TypeName,
		Scope: x.Scope, UnitID: x.UnitID, Team: x.Team, LeadID: x.LeadID, SLADays: int(x.SlaDays), Deciders: x.Deciders,
		TemplateID: x.TemplateID, RequestID: sqlval.Deref(x.RequestID), ImpactID: x.ImpactID, OnProject: x.OnProject,
		Mandatory: x.Mandatory, Stage: x.Stage, SubmittedAt: x.SubmittedAt, DueOn: x.DueOn, PausedOn: x.PausedOn,
		Outcome: x.Outcome, OutcomeLabel: x.OutcomeLabel, OutcomePolarity: x.OutcomePolarity, DecisionNote: x.DecisionNote,
		DecidedAt: x.DecidedAt, DecidedBy: x.DecidedBy, SupersededBy: x.SupersededBy, OpenedByRule: x.OpenedByRule,
		RequiredMissing: int(x.RequiredMissing), ReminderDays: int(x.ReminderDays), RemindedAt: x.RemindedAt,
		OverdueNotifiedAt: x.OverdueNotifiedAt, EscalatedAt: x.EscalatedAt, ElementStateCat: x.ElementStateCat,
		ElementState: x.ElementState, ElementCreatedAt: x.ElementCreatedAt, ElementVersion: int(x.ElementVersion),
		ElementProcessVer: x.ElementProcessVer, SupersededByKey: x.SupersededByKey, DecidedByName: x.DecidedByName}
	if x.EscalationDays != nil {
		days := int(*x.EscalationDays)
		r.EscalationDays = &days
	}
	if err := json.Unmarshal(x.Outcomes, &r.Outcomes); err != nil {
		return nil, err
	}
	r.Answers = map[string]storedAnswer{}
	if len(x.Answers) > 0 {
		if err := json.Unmarshal(x.Answers, &r.Answers); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// reviewResult traduce l'esito di una lettura per chiave: nessuna riga vuol dire valutazione inesistente (o riservata).
func reviewResult(x reviewsql.ReviewByIDRow, err error) (*reviewRow, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return reviewRowOf(x)
}

// loadReview legge la valutazione; lock = blocca la riga per le modifiche.
func (s *Service) loadReview(ctx context.Context, tx pgx.Tx, id string, lock bool) (*reviewRow, error) {
	q := reviewsql.New(tx)
	if lock {
		x, err := q.ReviewByIDForUpdate(ctx, id)
		return reviewResult(reviewsql.ReviewByIDRow(x), err)
	}
	x, err := q.ReviewByID(ctx, id)
	return reviewResult(x, err)
}

// resolve trova la valutazione per chiave (DEM-30) o id, verificando che l'attore la veda.
func (s *Service) resolve(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, lock bool) (*engine.Element, *reviewRow, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, nil, err
	}
	if el.TypeKey != TypeKey {
		return nil, nil, engine.ErrNotFound
	}
	r, err := s.loadReview(ctx, tx, el.ID, lock)
	return el, r, err
}

func (r *reviewRow) answerValues() map[string]any {
	out := make(map[string]any, len(r.Answers))
	for k, a := range r.Answers {
		out[k] = a.V
	}
	return out
}

// contextFacts sono i fatti su cui si valutano condizioni e precompilazioni: quelli
// dell'oggetto valutato (impatto o richiesta, work package o progetto) e, per un impatto,
// anche quelli della richiesta con il prefisso "richiesta." (per un work package quelli del
// progetto con il prefisso "progetto.").
func (s *Service) contextFacts(ctx context.Context, tx pgx.Tx, r *reviewRow) (engine.Facts, error) {
	sys := reader("")
	req, err := s.eng.Get(ctx, tx, sys, r.RequestID)
	if err != nil {
		return nil, err
	}
	rf, err := s.eng.ElementFacts(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if r.ImpactID == nil {
		return rf, nil
	}
	imp, err := s.eng.Get(ctx, tx, sys, *r.ImpactID)
	if err != nil {
		return nil, err
	}
	f, err := s.eng.ElementFacts(ctx, tx, imp)
	if err != nil {
		return nil, err
	}
	prefix := "richiesta."
	if r.OnProject {
		prefix = "progetto."
	}
	for k, v := range rf {
		f[prefix+k] = v
	}
	return f, nil
}

func (s *Service) evaluate(ctx context.Context, tx pgx.Tx, r *reviewRow) (*Evaluation, *Definition, error) {
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return nil, nil, err
	}
	f, err := s.contextFacts(ctx, tx, r)
	if err != nil {
		return nil, nil, err
	}
	return Evaluate(def, f, r.answerValues()), def, nil
}

// ---------------------------------------------------------------------------
// Apertura

// setRole assegna un ruolo sulla valutazione senza la notifica generica dei ruoli: il
// modulo manda le sue (valutazione aperta, sezione assegnata).
func setRole(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, role, memberID, groupID string) error {
	n, err := reviewsql.New(tx).AssignRole(ctx, reviewsql.AssignRoleParams{ElementID: elementID, Role: role,
		MemberID: sqlval.OptionalString(memberID), GroupID: sqlval.OptionalString(groupID)})
	if err != nil || n == 0 {
		return err
	}
	return engine.AddActivity(ctx, tx, elementID, actor.MemberID, "stakeholder", role,
		struct {
			MemberID string `json:"member_id"`
			GroupID  string `json:"group_id"`
		}{memberID, groupID}, nil)
}

type holder struct{ member, group *string }

// owners: i titolari del primo ruolo di owner_roles presente sull'impatto o sulla richiesta.
func ownersFor(ctx context.Context, tx pgx.Tx, roles []string, elements ...string) ([]holder, error) {
	for _, role := range roles {
		for _, id := range elements {
			if id == "" {
				continue
			}
			rows, err := reviewsql.New(tx).RoleHolders(ctx, reviewsql.RoleHoldersParams{ElementID: id, Role: role})
			if err != nil {
				return nil, err
			}
			var hs []holder
			for _, h := range rows {
				hs = append(hs, holder{member: h.MemberID, group: h.GroupID})
			}
			if len(hs) > 0 {
				return hs, nil
			}
		}
	}
	return nil, nil
}

// open apre una valutazione del tipo per la richiesta o per un impatto. Con byRule una
// valutazione già esistente (aperta o conclusa) fa saltare l'apertura (nil, nil); a mano
// si può riaprire solo dopo la conclusione, e la nuova sostituisce la precedente.
func (s *Service) open(ctx context.Context, tx pgx.Tx, actor engine.Actor, typ *ReviewType, req, imp *engine.Element, rule string, byRule bool) (*engine.Element, error) {
	q := reviewsql.New(tx)
	prevID, skip, err := s.checkOpenable(ctx, q, typ, req, imp, byRule)
	if err != nil || skip {
		return nil, err
	}
	title, err := reviewTitle(ctx, q, typ, req, imp)
	if err != nil {
		return nil, err
	}
	el, err := s.insertReview(ctx, tx, q, actor, typ, req, imp, rule, title, prevID)
	if err != nil {
		return nil, err
	}
	impRef := ""
	if imp != nil {
		impRef = imp.ID
	}
	ownerMembers, ownerGroups, err := s.assignReviewRoles(ctx, tx, actor, typ, el.ID, req.ID, impRef)
	if err != nil {
		return nil, err
	}
	if err := s.prefillNewReview(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := s.recordReviewOpened(ctx, tx, actor, typ, req, el, rule, impRef, ownerMembers, ownerGroups); err != nil {
		return nil, err
	}
	return el, nil
}

// checkOpenable controlla che il modello sia pubblicato e prende il blocco per tipo e oggetto; restituisce la valutazione che la nuova sostituirà, e skip se un'apertura da regola va saltata.
func (s *Service) checkOpenable(ctx context.Context, q *reviewsql.Queries, typ *ReviewType, req, imp *engine.Element, byRule bool) (prevID string, skip bool, err error) {
	if typ.TemplateIDCu == nil {
		if byRule {
			return "", true, nil
		}
		return "", false, engine.InvalidParams("validation.reviews.template_unpublished", "type", map[string]any{"template": typ.TemplateKey}, "il modello di questionario %q non ha una versione pubblicata", typ.TemplateKey)
	}
	target := req.ID
	if imp != nil {
		target = imp.ID
	}
	// Una sola apertura alla volta per tipo e oggetto (la regola può scattare in parallelo).
	if err := q.AdvisoryLock(ctx, typ.ID+"/"+target); err != nil {
		return "", false, err
	}
	prev, err := q.ActiveReviewOf(ctx, reviewsql.ActiveReviewOfParams{ReviewTypeID: typ.ID, Subject: target})
	prevID = prev.ElementID
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		prevID = ""
	case err != nil:
		return "", false, err
	case byRule:
		return "", true, nil
	case prev.Stage != StageConcluded:
		return "", false, engine.Duplicate("type", "c'è già una valutazione %s aperta", typ.Name)
	}
	return prevID, false, nil
}

// reviewTitle compone il titolo: tipo, applicazione toccata (per impatto o work package) e richiesta o progetto.
func reviewTitle(ctx context.Context, q *reviewsql.Queries, typ *ReviewType, req, imp *engine.Element) (string, error) {
	title := typ.Name + " · " + req.Title
	onProject := req.TypeKey == ProjectType
	if imp != nil && onProject {
		// Work package: il nome dell'applicazione che tocca, altrimenti il suo titolo.
		app, err := q.WorkPackageApplicationTitle(ctx, imp.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		title = typ.Name + " · " + derefOr(app, imp.Title) + " · " + req.Title
	} else if imp != nil {
		app, err := q.ImpactApplicationTitle(ctx, imp.ID)
		if err != nil {
			return "", err
		}
		title = typ.Name + " · " + app + " · " + req.Title
	}
	if len(title) > 500 {
		title = title[:497] + "…"
	}
	return title, nil
}

// insertReview crea l'elemento e la riga della valutazione, e segna come sostituita quella precedente.
func (s *Service) insertReview(ctx context.Context, tx pgx.Tx, q *reviewsql.Queries, actor engine.Actor, typ *ReviewType, req, imp *engine.Element, rule, title, prevID string) (*engine.Element, error) {
	onProject := req.TypeKey == ProjectType
	parent := req.ID
	if imp != nil {
		parent = imp.ID
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeKey, Title: title, ParentID: parent, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if prevID != "" {
		if err := q.SupersedeReview(ctx, reviewsql.SupersedeReviewParams{ElementID: prevID, SupersededBy: el.ID}); err != nil {
			return nil, err
		}
	}
	in := reviewsql.InsertReviewParams{ElementID: el.ID, ReviewTypeID: typ.ID, UnitID: typ.UnitID, TemplateID: *typ.TemplateIDCu,
		Mandatory: typ.Mandatory, OpenedByRule: sqlval.OptionalString(rule)}
	var impID *string
	if imp != nil {
		impID = &imp.ID
	}
	if onProject {
		in.ProjectID, in.WorkPackageID = &req.ID, impID
	} else {
		in.RequestID, in.ImpactID = &req.ID, impID
	}
	if err := q.InsertReview(ctx, in); err != nil {
		return nil, err
	}
	return el, nil
}

// assignReviewRoles assegna il team (l'unità), il suo responsabile e chi compila; restituisce chi compila, per gli avvisi.
func (s *Service) assignReviewRoles(ctx context.Context, tx pgx.Tx, actor engine.Actor, typ *ReviewType, elID, reqID, impRef string) ([]string, []string, error) {
	if err := setUnitRole(ctx, tx, actor, elID, RoleTeam, typ.UnitID); err != nil {
		return nil, nil, err
	}
	if typ.LeadID != nil {
		if err := setRole(ctx, tx, actor, elID, RoleLead, *typ.LeadID, ""); err != nil {
			return nil, nil, err
		}
	}
	owners, err := ownersFor(ctx, tx, typ.OwnerRoles, impRef, reqID)
	if err != nil {
		return nil, nil, err
	}
	if len(owners) == 0 && actor.MemberID != "" {
		owners = []holder{{member: &actor.MemberID}}
	}
	var ownerMembers, ownerGroups []string
	for _, h := range owners {
		if err := setRole(ctx, tx, actor, elID, RoleOwner, sqlval.Deref(h.member), sqlval.Deref(h.group)); err != nil {
			return nil, nil, err
		}
		ownerMembers, ownerGroups = append(ownerMembers, sqlval.Deref(h.member)), append(ownerGroups, sqlval.Deref(h.group))
	}
	return ownerMembers, ownerGroups, nil
}

// prefillNewReview precompila le risposte dai fatti dell'oggetto valutato e dai dati del dossier (con la fonte, nella pagina).
func (s *Service) prefillNewReview(ctx context.Context, tx pgx.Tx, elID string) error {
	r, err := s.loadReview(ctx, tx, elID, true)
	if err != nil {
		return err
	}
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return err
	}
	facts, err := s.contextFacts(ctx, tx, r)
	if err != nil {
		return err
	}
	pre := map[string]any{}
	for _, sec := range def.Sections {
		for i := range sec.Questions {
			q := &sec.Questions[i]
			if q.Prefill == "" {
				continue
			}
			if v := q.prefill(facts[strings.ToLower(q.Prefill)]); v != nil {
				pre[q.Key] = v
			}
		}
	}
	// Le domande legate a un dato del dossier prendono il dato dichiarato (con la fonte, nella pagina).
	dossier, err := s.dossierPrefill(ctx, tx, r, def)
	if err != nil {
		return err
	}
	for k, v := range dossier {
		pre[k] = v
	}
	return s.writeAnswers(ctx, tx, engine.Actor{}, r, def, facts, pre, "prefill")
}

// recordReviewOpened scrive l'apertura nella storia della richiesta (e dell'impatto), nel registro e avvisa team e chi compila.
func (s *Service) recordReviewOpened(ctx context.Context, tx pgx.Tx, actor engine.Actor, typ *ReviewType, req, el *engine.Element, rule, impRef string, ownerMembers, ownerGroups []string) error {
	payload := struct {
		reviewHead
		Rule string `json:"rule,omitempty"`
	}{reviewHead{Review: el.Key, Type: typ.Name, Team: typ.Unit}, rule}
	for _, id := range []string{req.ID, impRef} {
		if id == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "review", "opened", payload, nil); err != nil {
			return err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "review.open", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			Type    string `json:"type"`
			Request string `json:"request"`
			Rule    string `json:"rule"`
		}{typ.Key, req.Key, rule}); err != nil {
		return err
	}
	teamMembers, err := unitMembers(ctx, tx, typ.UnitID)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: el.ID, ActorID: actor.MemberID,
		Groups: ownerGroups, Members: append(teamMembers, ownerMembers...)},
		openedNotice{Event: "opened", Team: typ.Unit, Type: typ.Name})
	return err
}

// OpenManual apre a mano una valutazione di un tipo sulla richiesta o su un impatto.
// Possono farlo chi ha un ruolo di analisi sulla richiesta (o element.write) e i membri
// del team del tipo.
func (s *Service) OpenManual(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, typeKey, impactRef string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	typ, err := s.reviewType(ctx, tx, typeKey)
	if errors.Is(err, engine.ErrNotFound) {
		return nil, engine.NotFound("type", "type", "tipo di valutazione inesistente")
	}
	if err != nil {
		return nil, err
	}
	if typ.Archived {
		return nil, engine.InvalidParams("validation.reviews.type_archived", "type", map[string]any{"name": typ.Name}, "il tipo %s è archiviato", typ.Name)
	}
	req, imp, err := s.manualSubject(ctx, tx, actor, el, typ, impactRef)
	if err != nil {
		return nil, err
	}
	if onProjectScope(typ.Scope) != (req.TypeKey == ProjectType) {
		return nil, engine.InvalidParams("validation.reviews.scope_mismatch", "type", map[string]any{"name": typ.Name},
			"il tipo %s non si apre su questo elemento: guarda il suo ambito", typ.Name)
	}
	if imp != nil && req.TypeKey == ProjectType && (imp.TypeKey != WorkPackageType || sqlval.Deref(imp.ParentID) != req.ID) {
		return nil, engine.InvalidCode("validation.reviews.wp_not_of_project", "impact", "il work package non è di questo progetto")
	}
	if imp != nil && req.TypeKey != ProjectType && (imp.TypeKey != ImpactType || sqlval.Deref(imp.ParentID) != req.ID) {
		return nil, engine.InvalidCode("validation.requirements.impact_not_of_request", "impact", "l'impatto non è di questa richiesta")
	}
	ok, err := s.canOpen(ctx, tx, actor, req, typ)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	return s.open(ctx, tx, actor, typ, req, imp, "", false)
}

// manualSubject dice su quale richiesta o progetto, e su quale impatto o work package, si apre a mano la valutazione, secondo l'elemento di partenza e l'ambito del tipo.
func (s *Service) manualSubject(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, typ *ReviewType, impactRef string) (*engine.Element, *engine.Element, error) {
	sys := reader(actor.MemberID)
	var req, imp *engine.Element
	var err error
	switch el.TypeKey {
	case RequestType:
		req = el
		if typ.Scope == "impact" {
			if impactRef == "" {
				return nil, nil, engine.Required("impact", "indica l'impatto da valutare")
			}
			if imp, err = s.eng.Get(ctx, tx, actor, impactRef); err != nil {
				return nil, nil, err
			}
		}
	case ImpactType:
		imp = el
		if req, err = s.eng.Get(ctx, tx, sys, sqlval.Deref(el.ParentID)); err != nil {
			return nil, nil, err
		}
		if typ.Scope == "request" {
			imp = nil
		}
	case ProjectType:
		req = el
		if typ.Scope == ScopeWorkPackage {
			if impactRef == "" {
				return nil, nil, engine.Required("impact", "indica il work package da valutare")
			}
			if imp, err = s.eng.Get(ctx, tx, actor, impactRef); err != nil {
				return nil, nil, err
			}
		}
	case WorkPackageType:
		imp = el
		if req, err = s.eng.Get(ctx, tx, sys, sqlval.Deref(el.ParentID)); err != nil {
			return nil, nil, err
		}
		if typ.Scope == ScopeProject {
			imp = nil
		}
	default:
		return nil, nil, engine.InvalidCode("validation.reviews.element_kind", "element", "le valutazioni si aprono su richieste, impatti, progetti e work package")
	}
	return req, imp, nil
}

var analystRoles = []string{"demand_manager", "pmo", "project_manager", "architect", "technical_analyst"}

func (s *Service) canOpen(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element, typ *ReviewType) (bool, error) {
	if engine.WritesOn(actor, req.UnitID, req.SharedWrite) {
		return true, nil
	}
	if ok, err := engine.HasRole(ctx, tx, req.ID, actor.MemberID, analystRoles); err != nil || ok {
		return ok, err
	}
	if typ == nil {
		return false, nil
	}
	return inUnit(ctx, tx, typ.UnitID, actor.MemberID)
}

// inUnit: la persona è membro in corso di validità dell'unità che valuta.
func inUnit(ctx context.Context, tx pgx.Tx, unitID, memberID string) (bool, error) {
	if memberID == "" {
		return false, nil
	}
	return reviewsql.New(tx).UnitHasMember(ctx, reviewsql.UnitHasMemberParams{UnitID: unitID, MemberID: memberID})
}

// unitMembers: le persone attive che valutano per conto dell'unità.
func unitMembers(ctx context.Context, tx pgx.Tx, unitID string) ([]string, error) {
	return reviewsql.New(tx).UnitMembers(ctx, unitID)
}

// setUnitRole assegna all'unità un ruolo sulla valutazione.
func setUnitRole(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, role, unitID string) error {
	n, err := reviewsql.New(tx).AssignUnitRole(ctx, reviewsql.AssignUnitRoleParams{ElementID: elementID, Role: role, UnitID: unitID})
	if err != nil || n == 0 {
		return err
	}
	return engine.AddActivity(ctx, tx, elementID, actor.MemberID, "stakeholder", role, struct {
		UnitID string `json:"unit_id"`
	}{unitID}, nil)
}

// ---------------------------------------------------------------------------
// Permessi sulla valutazione

type perms struct {
	conflict, independent bool
	member                string
	// admin: chi guarda amministra l'organizzazione e può tutto, d'ufficio (engine.ActsAsAdmin).
	admin       bool
	owner       bool
	team        bool
	lead        bool
	sections    []string // sezioni assegnate all'attore
	assignments map[string]string
}

func (s *Service) permsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow) (*perms, error) {
	p := &perms{member: actor.MemberID, assignments: map[string]string{}, admin: engine.ActsAsAdmin(actor)}
	var err error
	if p.owner, err = engine.HasRole(ctx, tx, r.ID, actor.MemberID, []string{RoleOwner}); err != nil {
		return nil, err
	}
	if p.team, err = inUnit(ctx, tx, r.UnitID, actor.MemberID); err != nil {
		return nil, err
	}
	rules, e := rbac.Governance(ctx, tx)
	if e != nil {
		return nil, e
	}
	p.independent = rules.IndependentReviews
	p.conflict = p.owner
	for _, answer := range r.Answers {
		if answer.By != nil && *answer.By == actor.MemberID && answer.Src != "prefill" {
			p.conflict = true
		}
	}
	p.lead = r.LeadID != nil && *r.LeadID == actor.MemberID
	rows, err := reviewsql.New(tx).SectionAssignments(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range rows {
		p.assignments[a.SectionKey] = a.MemberID
		if a.MemberID == actor.MemberID {
			p.sections = append(p.sections, a.SectionKey)
		}
	}
	return p, nil
}

// canAnswer: mentre si compila (o durante i chiarimenti) rispondono chi avvia il
// questionario, chi ha la sezione assegnata e il team (che può correggere); durante
// l'esame solo il team. Una volta inviata, conclusa o annullata nessuno.
func (p *perms) canAnswer(stage, section string, teamOnly bool) bool {
	if p.ownAnswer(stage, section, teamOnly) {
		return true
	}
	// Chi amministra compila d'ufficio finché la valutazione è aperta (anche inviata, in attesa del team).
	return p.admin && stage != StageConcluded && stage != StageCancelled
}

// ownAnswer: risponde per il proprio ruolo (senza i poteri d'ufficio).
func (p *perms) ownAnswer(stage, section string, teamOnly bool) bool {
	switch stage {
	case StageCompile, StageClarification:
		if teamOnly {
			return p.team || slices.Contains(p.sections, section)
		}
		return p.owner || p.team || slices.Contains(p.sections, section)
	case StageExam:
		return p.team
	}
	return false
}

func (p *perms) canDecide(r *reviewRow) bool { return p.ownDecide(r) || p.admin }

// ownDecide: decide per il proprio ruolo (senza i poteri d'ufficio).
func (p *perms) ownDecide(r *reviewRow) bool {
	if p.independent && p.conflict {
		return false
	}
	if r.Deciders == "lead" {
		return p.lead
	}
	return p.team || p.lead
}

// ---------------------------------------------------------------------------
// Risposte

// writeAnswers salva le risposte (già normalizzate) con la storia, aggiorna il riepilogo
// della valutazione e le prescrizioni proposte dalle regole di derivazione.
func (s *Service) writeAnswers(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, def *Definition, facts engine.Facts, vals map[string]any, source string) error {
	return s.writeAnswersFrom(ctx, tx, actor, r, def, facts, vals, source, nil)
}

// writeAnswersFrom è writeAnswers con l'origine delle risposte accettate da una proposta dell'AI
// (source "ai"): resta nella storia (ai_proposal_id, ai_edited) e nella risposta corrente.
func (s *Service) writeAnswersFrom(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, def *Definition, facts engine.Facts, vals map[string]any, source string, origin map[string]*AnswerAI) error {
	q := reviewsql.New(tx)
	changed, err := storeAnswers(ctx, q, actor, r, vals, source, origin)
	if err != nil {
		return err
	}
	ev := Evaluate(def, facts, r.answerValues())
	answers, _ := json.Marshal(r.Answers)
	if err := q.UpdateReviewAnswers(ctx, reviewsql.UpdateReviewAnswersParams{ElementID: r.ID, Answers: answers,
		RequiredTotal: int32(ev.Required), RequiredMissing: int32(len(ev.Missing))}); err != nil {
		return err
	}
	if err := syncDerived(ctx, tx, actor, r.ID, ev.Derived); err != nil {
		return err
	}
	if err := syncDerivedRequirements(ctx, tx, r.ID, ev.DerivedRequirements); err != nil {
		return err
	}
	if err := syncDerivedCatalog(ctx, tx, r.ID, ev.DerivedCatalog); err != nil {
		return err
	}
	return s.afterAnswersChanged(ctx, tx, actor, r, def, q, changed, source)
}

// storeAnswers scrive le risposte cambiate (anche sull'oggetto in memoria) e restituisce quelle che sono davvero cambiate.
func storeAnswers(ctx context.Context, q *reviewsql.Queries, actor engine.Actor, r *reviewRow, vals map[string]any, source string, origin map[string]*AnswerAI) (map[string]any, error) {
	now := time.Now().UTC()
	changed := map[string]any{}
	for k, v := range vals {
		cur, had := r.Answers[k]
		if had && jsonEqual(cur.V, v) && !(cur.Src == "prefill" && source != "prefill") && source != "ai" {
			continue // nessun cambiamento (una conferma di una precompilazione invece conta)
		}
		if !had && v == nil {
			continue
		}
		raw, _ := json.Marshal(v)
		if v == nil {
			raw = nil
		}
		var propID *string
		edited := false
		if o := origin[k]; o != nil {
			propID, edited = &o.Proposal, o.Edited
		}
		if err := q.InsertAnswer(ctx, reviewsql.InsertAnswerParams{ReviewID: r.ID, QuestionKey: k, Value: raw, Source: source,
			AnsweredBy: sqlval.OptionalString(actor.MemberID), AiProposalID: propID, AiEdited: edited}); err != nil {
			return nil, err
		}
		if v == nil {
			delete(r.Answers, k)
		} else {
			var by *string
			if actor.MemberID != "" {
				by = &actor.MemberID
			}
			r.Answers[k] = storedAnswer{V: v, By: by, At: now, Src: source, AI: origin[k]}
		}
		changed[k] = v
	}
	return changed, nil
}

// afterAnswersChanged porta nel dossier le risposte nuove, le scrive nella storia e toglie le proposte dell'AI sulle domande che hanno ora una risposta.
func (s *Service) afterAnswersChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, def *Definition, q *reviewsql.Queries, changed map[string]any, source string) error {
	if len(changed) > 0 && source != "prefill" {
		// Il dato del dossier ancora vuoto prende la risposta (mai al posto di un dato dichiarato).
		if err := s.dossierWrite(ctx, tx, actor, r, def, changed); err != nil {
			return err
		}
	}
	if len(changed) > 0 && source != "prefill" {
		keys := make([]string, 0, len(changed))
		for k := range changed {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		payload := struct {
			Questions []string `json:"questions"`
			AI        bool     `json:"ai,omitempty"`
		}{keys, source == "ai"}
		if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "answers", "", payload, nil); err != nil {
			return err
		}
	}
	// Una domanda che riceve una risposta non ha più proposte dell'AI in attesa (di nessuno).
	if len(changed) > 0 {
		keys := make([]string, 0, len(changed))
		for k := range changed {
			keys = append(keys, k)
		}
		if err := q.SupersedeAIProposalsOfQuestions(ctx, reviewsql.SupersedeAIProposalsOfQuestionsParams{ReviewID: r.ID, Questions: keys}); err != nil {
			return err
		}
	}
	return nil
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// syncDerived allinea le prescrizioni proposte dalle regole alle risposte: le nuove si
// aggiungono, quelle non più proposte si tolgono finché il team non le ha confermate o scartate.
func syncDerived(ctx context.Context, tx pgx.Tx, actor engine.Actor, reviewID string, derived []Derivation) error {
	q := reviewsql.New(tx)
	keys := make([]string, 0, len(derived))
	for _, d := range derived {
		keys = append(keys, d.Key)
		if err := q.InsertRulePrescription(ctx, reviewsql.InsertRulePrescriptionParams{ID: db.NewID(), ReviewID: reviewID, RuleKey: d.Key,
			Text: strings.TrimSpace(d.Text), Category: d.Category, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
	}
	return q.DeleteStaleRulePrescriptions(ctx, reviewsql.DeleteStaleRulePrescriptionsParams{ReviewID: reviewID, Keys: keys})
}

// syncDerivedRequirements allinea i «requisiti proposti» alle risposte: i nuovi si aggiungono,
// quelli non più derivati si tolgono se non sono ancora diventati requisiti. Una regola che in
// una versione precedente aveva già prodotto una prescrizione decisa (accettata o scartata)
// non propone anche il requisito: la prescrizione già creata resta com'è.
func syncDerivedRequirements(ctx context.Context, tx pgx.Tx, reviewID string, derived []Derivation) error {
	q := reviewsql.New(tx)
	keys := make([]string, 0, len(derived))
	for _, d := range derived {
		keys = append(keys, d.Key)
		if err := q.UpsertRequirementProposal(ctx, reviewsql.UpsertRequirementProposalParams{ReviewID: reviewID, RuleKey: d.Key,
			Title: strings.TrimSpace(d.Title), Text: strings.TrimSpace(d.Text), Category: d.Category, Method: d.Method,
			CheckKey: sqlval.OptionalString(strings.TrimSpace(d.Check))}); err != nil {
			return err
		}
	}
	return q.DeleteStaleRequirementProposals(ctx, reviewsql.DeleteStaleRequirementProposalsParams{ReviewID: reviewID, Keys: keys})
}

// syncDerivedCatalog allinea le voci di catalogo accese dalle risposte (derivazioni di tipo
// «catalog»): durante la compilazione restano proposte della valutazione, alla conclusione il
// modulo dei requisiti le trasforma in requisiti con origine catalogo.
func syncDerivedCatalog(ctx context.Context, tx pgx.Tx, reviewID string, derived []Derivation) error {
	q := reviewsql.New(tx)
	keys := make([]string, 0, len(derived))
	for _, d := range derived {
		keys = append(keys, d.Key)
		if err := q.UpsertCatalogProposal(ctx, reviewsql.UpsertCatalogProposalParams{ReviewID: reviewID, RuleKey: d.Key, CatalogKey: d.Catalog,
			Baselines: nonNil(d.Baselines), Items: nonNil(d.Items)}); err != nil {
			return err
		}
	}
	return q.DeleteStaleCatalogProposals(ctx, reviewsql.DeleteStaleCatalogProposalsParams{ReviewID: reviewID, Keys: keys})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// SaveAnswers salva in parte le risposte (salvataggio automatico): valori nil cancellano.
// Il primo salvataggio porta la valutazione da "da compilare" alla fase di compilazione.
func (s *Service) SaveAnswers(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in map[string]any) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return nil, err
	}
	vals, byAdmin, err := s.normalizeAnswers(ctx, tx, p, r, def, in)
	if err != nil {
		return nil, err
	}
	facts, err := s.contextFacts(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	if byAdmin {
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.answer", false, "", false); err != nil {
			return nil, err
		}
	}
	if err := s.writeAnswers(ctx, tx, actor, r, def, facts, vals, "manual"); err != nil {
		return nil, err
	}
	if r.ElementStateCat == "todo" && r.Stage == StageCompile {
		if err := s.startCompiling(ctx, tx, actor, el); err != nil {
			return nil, err
		}
	} else if err := reviewsql.New(tx).TouchElement(ctx, reviewsql.TouchElementParams{ID: el.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// normalizeAnswers controlla che ogni risposta sia di una domanda del modello, che la persona la possa dare in questa fase e che il valore valga; dice se serve la registrazione d'ufficio.
func (s *Service) normalizeAnswers(ctx context.Context, tx pgx.Tx, p *perms, r *reviewRow, def *Definition, in map[string]any) (map[string]any, bool, error) {
	if len(in) > 500 {
		return nil, false, engine.InvalidCode("validation.reviews.answers_too_many", "answers", "troppe risposte in un salvataggio")
	}
	vals := map[string]any{}
	byAdmin := false
	for k, v := range in {
		q, sec := def.question(k)
		if q == nil {
			return nil, false, engine.InvalidCode("validation.reviews.question_unknown", "answers."+k, "domanda inesistente in questo modello")
		}
		if !p.ownAnswer(r.Stage, sec.Key, sec.FilledBy == "team") && p.canAnswer(r.Stage, sec.Key, sec.FilledBy == "team") {
			byAdmin = true
		}
		if !p.canAnswer(r.Stage, sec.Key, sec.FilledBy == "team") {
			if r.Stage == StageCompile || r.Stage == StageClarification || r.Stage == StageExam {
				return nil, false, engine.ErrForbidden
			}
			return nil, false, engine.InvalidCode("validation.reviews.not_fillable", "answers", "la valutazione non si compila in questa fase")
		}
		nv, err := q.NormalizeValue(v)
		if err != nil {
			return nil, false, err
		}
		if q.Type == QAttachment && nv != nil {
			ids := nv.([]string)
			n, err := reviewsql.New(tx).UploadedAttachmentCount(ctx, reviewsql.UploadedAttachmentCountParams{ElementID: r.ID, Ids: ids})
			if err != nil {
				return nil, false, err
			}
			if int(n) != len(ids) {
				return nil, false, engine.InvalidCode("validation.reviews.attachment_not_uploaded", "answers."+k, "allegato non caricato su questa valutazione")
			}
		}
		vals[k] = nv
	}
	return vals, byAdmin, nil
}

// startCompiling porta la valutazione nella prima fase "in corso" raggiungibile, come
// farebbe "Inizia la compilazione".
func (s *Service) startCompiling(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) error {
	phases, _, err := s.eng.Phases(ctx, tx, el)
	if err != nil {
		return err
	}
	for _, ph := range phases {
		if ph.Category != "in_progress" || ph.OffPath {
			continue
		}
		_, err := s.eng.Transition(ctx, tx, actor, el.ID, ph.Name, "", engine.TransitionOpts{System: true})
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			continue // passaggio non previsto da questa fase: si prova la successiva
		}
		return err
	}
	return nil
}

// AnswerHistory è una voce della storia delle risposte.
type AnswerHistory struct {
	ID       int64  `json:"id"`
	Question string `json:"question"`
	Value    any    `json:"value"`
	Source   string `json:"source"`
	// AIEdited: per source "ai", la proposta è stata cambiata prima di accettarla.
	AIEdited bool      `json:"ai_edited,omitempty"`
	By       *string   `json:"by"`
	At       time.Time `json:"at"`
}

// History restituisce la storia delle risposte (tutte o di una domanda), dalla più recente.
func (s *Service) History(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, question string) ([]AnswerHistory, error) {
	_, r, err := s.resolve(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
	}
	rows, err := reviewsql.New(tx).AnswerHistory(ctx, reviewsql.AnswerHistoryParams{ReviewID: r.ID, Question: question})
	if err != nil {
		return nil, err
	}
	out := make([]AnswerHistory, 0, len(rows))
	for _, x := range rows {
		h := AnswerHistory{ID: x.ID, Question: x.QuestionKey, Source: x.Source, AIEdited: x.AiEdited, By: x.AnsweredByName, At: x.AnsweredAt}
		if len(x.Value) > 0 {
			if err := json.Unmarshal(x.Value, &h.Value); err != nil {
				return nil, err
			}
		}
		out = append(out, h)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Sezioni assegnate

// Assign assegna una sezione a una persona (memberID vuoto = toglie l'assegnazione). Lo
// fanno chi avvia il questionario e il team.
func (s *Service) Assign(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, section, memberID string) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	if !(p.owner || p.team || p.admin) {
		return nil, engine.ErrForbidden
	}
	if r.Stage == StageConcluded || r.Stage == StageCancelled {
		return nil, engine.InvalidCode("validation.reviews.closed", "section", "la valutazione è chiusa")
	}
	if !(p.owner || p.team) {
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.assign", false, "", false); err != nil {
			return nil, err
		}
	}
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return nil, err
	}
	var sec *Section
	for i := range def.Sections {
		if def.Sections[i].Key == section {
			sec = &def.Sections[i]
		}
	}
	if sec == nil {
		return nil, engine.NotFound("section", "", "sezione inesistente")
	}
	same, err := s.changeSectionAssignee(ctx, tx, actor, p, r, sec, memberID)
	if err != nil {
		return nil, err
	}
	if same {
		return s.View(ctx, tx, actor, el.ID)
	}
	if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "assignment", section, struct {
		MemberID string `json:"member_id"`
	}{memberID}, nil); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// changeSectionAssignee toglie o dà la sezione a un membro (il compilatore ottiene il ruolo e l'avviso); same dice che la sezione era già sua e non c'è niente da fare.
func (s *Service) changeSectionAssignee(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *perms, r *reviewRow, sec *Section, memberID string) (same bool, err error) {
	section := sec.Key
	if memberID == "" {
		if err := reviewsql.New(tx).DeleteSectionAssignment(ctx, reviewsql.DeleteSectionAssignmentParams{ReviewID: r.ID, SectionKey: section}); err != nil {
			return false, err
		}
		return false, nil
	}
	_, err = reviewsql.New(tx).ActiveMemberName(ctx, memberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, engine.InvalidCode("validation.member_not_found", "member_id", "membro inesistente o non attivo")
	}
	if err != nil {
		return false, err
	}
	if p.assignments[sec.Key] == memberID {
		return true, nil
	}
	if err := reviewsql.New(tx).UpsertSectionAssignment(ctx, reviewsql.UpsertSectionAssignmentParams{ReviewID: r.ID, SectionKey: sec.Key,
		MemberID: memberID, AssignedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return false, err
	}
	// Il compilatore vede la valutazione (ruolo sull'elemento) e riceve l'avviso.
	if err := setRole(ctx, tx, actor, r.ID, RoleCompiler, memberID, ""); err != nil {
		return false, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: r.ID, ActorID: actor.MemberID,
		Members: []string{memberID}}, sectionNotice{Event: "section", Section: sec.Title, Team: r.Team}); err != nil {
		return false, err
	}
	return false, nil
}

// ---------------------------------------------------------------------------
// Prescrizioni ed esito

// Prescription è una prescrizione della valutazione.
type Prescription struct {
	ID        string    `json:"id"`
	Source    string    `json:"source"` // rule | manual
	RuleKey   *string   `json:"rule_key"`
	Text      string    `json:"text"`
	Category  string    `json:"category"`
	Status    string    `json:"status"` // proposed | accepted | rejected
	CreatedBy *string   `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	DecidedBy *string   `json:"decided_by"`
}

func prescriptions(ctx context.Context, tx pgx.Tx, reviewID string) ([]Prescription, error) {
	rows, err := reviewsql.New(tx).Prescriptions(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	return convertRows(rows, func(r reviewsql.PrescriptionsRow) Prescription { return Prescription(r) }), nil
}

// RequirementProposal è un requisito proposto da una regola del questionario. Finché la
// valutazione non si chiude Requirement è vuoto; dopo porta la chiave del requisito creato.
type RequirementProposal struct {
	RuleKey     string  `json:"rule_key"`
	Title       string  `json:"title"`
	Text        string  `json:"text"`
	Category    string  `json:"category"`
	Method      string  `json:"method"`
	Check       *string `json:"check"`
	Requirement *string `json:"requirement"`
}

func requirementProposals(ctx context.Context, tx pgx.Tx, reviewID string) ([]RequirementProposal, error) {
	rows, err := reviewsql.New(tx).RequirementProposals(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	return convertRows(rows, func(r reviewsql.RequirementProposalsRow) RequirementProposal { return RequirementProposal(r) }), nil
}

// PrescriptionInput aggiunge o modifica una prescrizione.
type PrescriptionInput struct {
	Text     *string `json:"text"`
	Category *string `json:"category"`
	Status   *string `json:"status"`
}

func (s *Service) teamInExam(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, *reviewRow, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, nil, err
	}
	if !p.canDecide(r) && !p.team {
		return nil, nil, engine.ErrForbidden
	}
	if r.Stage != StageExam {
		// Con un disaccordo aperto il livello sopra, per decidere, rivede anche le prescrizioni (disagreement.go).
		d, err := s.disputeOf(ctx, tx, r)
		if err != nil {
			return nil, nil, err
		}
		if r.Stage == StageConcluded && d != nil && d.Open && decidesDispute(p, r) {
			return el, r, nil
		}
		return nil, nil, engine.InvalidCode("validation.reviews.prescriptions_in_review", "stage", "le prescrizioni e l'esito si decidono durante l'esame del team")
	}
	if !p.ownDecide(r) && !p.team {
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.prescription", true, "", false); err != nil {
			return nil, nil, err
		}
	}
	return el, r, nil
}

// AddPrescription aggiunge a mano una prescrizione (il team, durante l'esame).
func (s *Service) AddPrescription(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in PrescriptionInput) (*View, error) {
	el, r, err := s.teamInExam(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(sqlval.Deref(in.Text))
	if text == "" || len(text) > 10000 {
		return nil, engine.TooLong("text", 10000, "testo della prescrizione obbligatorio (massimo 10000 caratteri)")
	}
	if err := reviewsql.New(tx).InsertManualPrescription(ctx, reviewsql.InsertManualPrescriptionParams{ID: db.NewID(), ReviewID: r.ID, Text: text,
		Category: strings.TrimSpace(sqlval.Deref(in.Category)), MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "prescription", "added", struct {
		Text string `json:"text"`
	}{text}, nil); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// UpdatePrescription conferma o scarta una proposta, o corregge il testo (il team).
func (s *Service) UpdatePrescription(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, id string, in PrescriptionInput) (*View, error) {
	el, r, err := s.teamInExam(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if in.Status != nil && !slices.Contains([]string{"proposed", "accepted", "rejected"}, *in.Status) {
		return nil, engine.InvalidValue("status", "stato non ammesso (proposed, accepted, rejected)")
	}
	if in.Text != nil {
		if t := strings.TrimSpace(*in.Text); t == "" || len(t) > 10000 {
			return nil, engine.TooLong("text", 10000, "testo della prescrizione obbligatorio (massimo 10000 caratteri)")
		}
	}
	n, err := reviewsql.New(tx).UpdatePrescription(ctx, reviewsql.UpdatePrescriptionParams{ID: id, ReviewID: r.ID, Text: in.Text, Category: in.Category,
		Status: in.Status, DecidedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, engine.ErrNotFound
	}
	if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "prescription", "updated", struct {
		ID     string  `json:"id"`
		Status *string `json:"status"`
	}{id, in.Status}, nil); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// RemovePrescription toglie una prescrizione aggiunta a mano.
func (s *Service) RemovePrescription(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, id string) (*View, error) {
	el, r, err := s.teamInExam(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	n, err := reviewsql.New(tx).DeleteManualPrescription(ctx, reviewsql.DeleteManualPrescriptionParams{ID: id, ReviewID: r.ID})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, engine.InvalidCode("validation.reviews.prescription_manual_only", "id", "si tolgono solo le prescrizioni aggiunte a mano: quelle proposte si scartano")
	}
	return s.View(ctx, tx, actor, el.ID)
}

// DecisionInput è l'esito della valutazione.
type DecisionInput struct {
	Outcome string `json:"outcome"`
	Note    string `json:"note"`
	// Reason: perché chi amministra decide d'ufficio al posto del team (obbligatoria in quel caso; se
	// manca vale la nota dell'esito).
	Reason string `json:"reason,omitempty"`
}

// Decide registra l'esito: solo il team (o il responsabile, se il tipo lo prevede),
// durante l'esame. Le proposte devono essere confermate o scartate; un esito
// favorevole non ha prescrizioni accettate, uno "con prescrizioni" ne ha almeno una.
// La valutazione passa alla fase conclusiva del suo processo.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in DecisionInput) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	if !p.canDecide(r) {
		return nil, engine.ErrForbidden
	}
	if r.Stage != StageExam {
		return nil, engine.InvalidCode("validation.reviews.outcome_in_review", "stage", "l'esito si decide durante l'esame del team")
	}
	o, accepted, suggested, err := s.checkDecision(ctx, tx, r, in)
	if err != nil {
		return nil, err
	}
	overridden := suggested != "" && suggested != o.Key
	if !p.ownDecide(r) {
		reason := strings.TrimSpace(in.Reason)
		if reason == "" {
			reason = strings.TrimSpace(in.Note)
		}
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.decide", true, reason, true); err != nil {
			return nil, err
		}
	}
	if err := reviewsql.New(tx).ConcludeReview(ctx, reviewsql.ConcludeReviewParams{ElementID: r.ID, Outcome: &o.Key, OutcomeLabel: &o.Label,
		OutcomePolarity: &o.Polarity, DecisionNote: strings.TrimSpace(in.Note), DecidedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := s.moveToFinalPhase(ctx, tx, actor, el, r, in.Note); err != nil {
		return nil, err
	}
	payload := decideAudit{Outcome: o.Key, Prescriptions: accepted, ByAdmin: !p.ownDecide(r), Proposed: suggested}
	if suggested != "" {
		payload.Overridden = &overridden
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "review.decide", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	if err := s.requestActivity(ctx, tx, actor, r, "decided", decidedEvent{reviewHead: r.head(), Outcome: o.Label, Polarity: o.Polarity, Prescriptions: accepted}); err != nil {
		return nil, err
	}
	// Il dato dell'elemento: i campi di uscita e le regole «review:<tipo>» (exits.go).
	if err := s.writeOutputs(ctx, tx, actor, r, o, suggested); err != nil {
		return nil, err
	}
	if err := s.notifyOwners(ctx, tx, actor, r, "decided", o.Label); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// checkDecision sceglie l'esito tra quelli del tipo e controlla prescrizioni, motivazioni e l'eventuale esito proposto dal punteggio; restituisce l'esito, le prescrizioni accettate e l'esito proposto.
func (s *Service) checkDecision(ctx context.Context, tx pgx.Tx, r *reviewRow, in DecisionInput) (*Outcome, int, string, error) {
	var o *Outcome
	for i := range r.Outcomes {
		if r.Outcomes[i].Key == in.Outcome {
			o = &r.Outcomes[i]
		}
	}
	if o == nil {
		return nil, 0, "", engine.InvalidValue("outcome", "esito non ammesso per questo tipo di valutazione")
	}
	counts, err := reviewsql.New(tx).PrescriptionCounts(ctx, r.ID)
	if err != nil {
		return nil, 0, "", err
	}
	proposed, accepted := int(counts.Proposed), int(counts.Accepted)
	switch {
	case proposed > 0:
		return nil, 0, "", engine.InvalidParams("validation.reviews.prescriptions_pending", "prescriptions", map[string]any{"n": proposed}, "conferma o scarta le %d prescrizioni proposte prima dell'esito", proposed)
	case o.Polarity == "positive" && accepted > 0:
		return nil, 0, "", engine.InvalidCode("validation.reviews.outcome_with_prescriptions", "outcome", "ci sono prescrizioni accettate: scegli un esito con prescrizioni")
	case o.Polarity == "conditional" && accepted == 0:
		return nil, 0, "", engine.InvalidParams("validation.reviews.outcome_needs_prescription", "outcome", map[string]any{"label": o.Label}, "«%s» richiede almeno una prescrizione accettata", o.Label)
	case o.Polarity == "negative" && strings.TrimSpace(in.Note) == "":
		return nil, 0, "", engine.Required("note", "per un esito non favorevole serve la motivazione")
	}
	// Il questionario a punteggio propone un esito: sceglierne un altro è lecito, ma serve dire perché.
	suggested := ""
	if ev, _, err := s.evaluate(ctx, tx, r); err != nil {
		return nil, 0, "", err
	} else if ev.Proposed != "" && slices.ContainsFunc(r.Outcomes, func(x Outcome) bool { return x.Key == ev.Proposed }) {
		suggested = ev.Proposed
	}
	if suggested != "" && suggested != o.Key && strings.TrimSpace(in.Note) == "" {
		return nil, 0, "", engine.InvalidCode("validation.reviews.outcome_override_reason", "note", "il questionario proponeva un altro esito: scrivi perché lo cambi")
	}
	if len(in.Note) > 10000 {
		return nil, 0, "", engine.InvalidCode("validation.reviews.note_too_long", "note", "motivazione troppo lunga")
	}
	return o, accepted, suggested, nil
}

// moveToFinalPhase porta il processo della valutazione alla fase conclusiva con un passaggio di sistema.
func (s *Service) moveToFinalPhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, r *reviewRow, note string) error {
	// Fase conclusiva del processo della valutazione (passaggio di sistema).
	phases, _, err := s.eng.Phases(ctx, tx, el)
	if err != nil {
		return err
	}
	moved := false
	for _, ph := range phases {
		if ph.Category != "done" || ph.OffPath {
			continue
		}
		if _, err := s.eng.Transition(ctx, tx, actor, el.ID, ph.Name, note, engine.TransitionOpts{System: true}); err != nil {
			var ve *engine.ValidationError
			if errors.As(err, &ve) {
				continue
			}
			return err
		}
		moved = true
		break
	}
	if !moved {
		return engine.InvalidParams("validation.reviews.process_no_final_transition", "process", map[string]any{"state": r.ElementState}, "il processo della valutazione non ha un passaggio di sistema verso una fase conclusiva da %q", r.ElementState)
	}
	return nil
}

// requestActivity scrive nella storia della richiesta (e dell'impatto) un evento della valutazione.
// Il contenuto è quello dell'evento (decidedEvent, disputeOpenedEvent…), che porta già reviewHead.
func (s *Service) requestActivity(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, event string, payload any) error {
	for _, id := range []string{r.RequestID, sqlval.Deref(r.ImpactID)} {
		if id == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "review", event, payload, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) notifyTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, event string) error {
	members, err := unitMembers(ctx, tx, r.UnitID)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: r.ID, ActorID: actor.MemberID,
		Members: append(members, sqlval.Deref(r.LeadID))}, reviewNotice{Event: event, Team: r.Team})
	return err
}

// notifyOwners avvisa chi compila: i titolari del ruolo di owner e i compilatori. Con outcome l'avviso
// riporta anche l'esito.
func (s *Service) notifyOwners(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, event string, outcome ...string) error {
	rows, err := reviewsql.New(tx).OwnerAndCompilerHolders(ctx, reviewsql.OwnerAndCompilerHoldersParams{ElementID: r.ID, Roles: []string{RoleOwner, RoleCompiler}})
	if err != nil {
		return err
	}
	var members, groups []string
	for _, h := range rows {
		members, groups = append(members, sqlval.Deref(h.MemberID)), append(groups, sqlval.Deref(h.GroupID))
	}
	payload := reviewNotice{Event: event, Team: r.Team}
	if len(outcome) > 0 {
		payload.Outcome = &outcome[0]
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: r.ID, ActorID: actor.MemberID,
		Members: members, Groups: groups}, payload)
	return err
}
