package requirements

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Il requisito: vista, creazione manuale, modifica del criterio, celle (pronta per la
// verifica, verifica con evidenze e firma), inbox dei verificatori.

// analystRoles possono creare requisiti sulla richiesta (come le valutazioni).
var analystRoles = []string{"demand_manager", "pmo", "project_manager", "architect", "technical_analyst"}

// canCreate: element.write, un ruolo di analisi sulla richiesta, oppure il referente del
// team sull'impatto (per i requisiti del suo impatto).
func (s *Service) canCreate(ctx context.Context, tx pgx.Tx, actor engine.Actor, req, el *engine.Element) (bool, error) {
	if actor.Has(rbac.ElementWrite) {
		return true, nil
	}
	if ok, err := engine.HasRole(ctx, tx, req.ID, actor.MemberID, analystRoles); err != nil || ok {
		return ok, err
	}
	if el != nil && (el.TypeKey == ImpactType || el.TypeKey == WorkPackageType) {
		return engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{"team_lead"})
	}
	return false, nil
}

// implementer: il membro realizza la cella (l'ha segnata come pronta, è referente del
// team dell'impatto, ne è responsabile o membro). Serve alla separazione dei compiti.
func implementer(ctx context.Context, tx pgx.Tx, impactID, memberID string, implementedBy *string) (bool, error) {
	if memberID == "" {
		return false, nil
	}
	if implementedBy != nil && *implementedBy == memberID {
		return true, nil
	}
	return reqsql.New(tx).IsImplementer(ctx, reqsql.IsImplementerParams{ImpactID: impactID, MemberID: memberID})
}

// resolve trova il requisito per chiave o id, verificando che l'attore lo veda.
func (s *Service) resolve(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeKey {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// AlignVerifier riallinea il team verificatore del requisito dopo un cambio del ruolo dalla scheda
// dei ruoli (rotta degli stakeholder): se ora il ruolo lo ha soltanto un'unità, quell'unità diventa
// il verificatore del requisito, così modifica e card dicono lo stesso. Negli altri casi (persone
// scelte a mano) la card legge comunque chi ha il ruolo.
func AlignVerifier(ctx context.Context, tx pgx.Tx, elementID string) error {
	return reqsql.New(tx).AlignVerifier(ctx, reqsql.AlignVerifierParams{ElementID: elementID, RoleKey: RoleVerifier})
}

// ---------------------------------------------------------------------------
// Creazione manuale e modifica

// CreateInput è un requisito inserito a mano.
type CreateInput struct {
	Title        string `json:"title"`
	Text         string `json:"text"`
	Category     string `json:"category"`
	Scope        string `json:"scope"`  // project | application
	Impact       string `json:"impact"` // per l'ambito di applicazione da una richiesta
	Method       string `json:"verification_method"`
	Check        string `json:"verification_check"`
	Criterion    string `json:"verification_criterion"`
	VerifierTeam string `json:"verifier_team"` // codice o id dell'unità che verifica
	VerifierRole string `json:"verifier_role"`
	// verifierArea: la competenza che verificherà, se non ha ancora un'unità.
	verifierArea string
}

func (in *CreateInput) verifier(ctx context.Context, tx pgx.Tx) (string, error) {
	v := Verification{Method: in.Method, Check: in.Check, Criterion: in.Criterion, Team: in.VerifierTeam, Role: in.VerifierRole}
	if v.Method == "" {
		v.Method = "manual"
		in.Method = "manual"
	}
	var msgs []string
	v.validate("verification", func(_, msg string) { msgs = append(msgs, msg) })
	if len(msgs) > 0 {
		return "", engine.InvalidParams("validation.requirements.verification_error", "verification", map[string]any{"detail": msgs[0]}, "%s", msgs[0])
	}
	if in.VerifierRole != "" {
		ok, err := reqsql.New(tx).ObjectRoleExists(ctx, in.VerifierRole)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", engine.InvalidCode("validation.role_not_found", "verifier_role", "ruolo inesistente")
		}
		return "", nil
	}
	id, area, err := verifierUnit(ctx, tx, in.VerifierTeam, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.NotFound("verifier_team", "team", "team valutatore inesistente")
	}
	in.verifierArea = area
	return id, err
}

// createSubject dice a quale richiesta, impatto, progetto o work package si aggancia il nuovo requisito e quale è l'oggetto principale per i permessi.
func (s *Service) createSubject(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in CreateInput) (subject, *engine.Element, error) {
	switch el.TypeKey {
	case RequestType:
		return s.subjectOnRequest(ctx, tx, actor, el, in)
	case ImpactType:
		return s.subjectOnImpact(ctx, tx, actor, el, in)
	case ProjectType:
		return s.subjectOnProject(ctx, tx, actor, el, in)
	case WorkPackageType:
		return s.subjectOnWorkPackage(ctx, tx, actor, el, in)
	}
	return subject{}, nil, engine.InvalidCode("validation.requirements.element_kind", "element", "i requisiti si creano su richieste, impatti, progetti e work package")
}

// subjectOnRequest: il requisito nasce sulla richiesta, di progetto o (con l'impatto indicato) di applicazione.
func (s *Service) subjectOnRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in CreateInput) (subject, *engine.Element, error) {
	sub := subject{req: el}
	if in.Scope == "application" {
		if in.Impact == "" {
			return subject{}, nil, engine.Required("impact", "indica l'impatto (applicazione) del requisito")
		}
		var err error
		if sub.imp, err = s.eng.Get(ctx, tx, actor, in.Impact); err != nil {
			return subject{}, nil, err
		}
		if sub.imp.TypeKey != ImpactType || sqlval.Deref(sub.imp.ParentID) != el.ID {
			return subject{}, nil, engine.InvalidCode("validation.requirements.impact_not_of_request", "impact", "l'impatto non è di questa richiesta")
		}
	} else if in.Scope != "" && in.Scope != "project" {
		return subject{}, nil, engine.InvalidValue("scope", "ambito non ammesso (project, application)")
	}
	return sub, el, nil
}

// subjectOnImpact: il requisito nasce sull'impatto, oppure sulla sua richiesta se l'ambito è di progetto.
func (s *Service) subjectOnImpact(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in CreateInput) (subject, *engine.Element, error) {
	sub := subject{imp: el}
	req, err := s.eng.Get(ctx, tx, reader(actor.MemberID), sqlval.Deref(el.ParentID))
	if err != nil {
		return subject{}, nil, err
	}
	sub.req = req
	if in.Scope == "project" {
		sub.imp = nil
	}
	return sub, req, nil
}

// subjectOnProject: il requisito nasce sul progetto, di progetto o (con il work package indicato) di applicazione.
func (s *Service) subjectOnProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in CreateInput) (subject, *engine.Element, error) {
	sub := subject{proj: el}
	var err error
	if sub.req, err = s.originRequest(ctx, tx, reader(actor.MemberID), el.ID); err != nil {
		return subject{}, nil, err
	}
	if in.Scope == "application" {
		if in.Impact == "" {
			return subject{}, nil, engine.Required("impact", "indica il work package del requisito")
		}
		if sub.wp, err = s.eng.Get(ctx, tx, actor, in.Impact); err != nil {
			return subject{}, nil, err
		}
		if sub.wp.TypeKey != WorkPackageType || sqlval.Deref(sub.wp.ParentID) != el.ID {
			return subject{}, nil, engine.InvalidCode("validation.requirements.wp_not_of_project", "impact", "il work package non è di questo progetto")
		}
	} else if in.Scope != "" && in.Scope != "project" {
		return subject{}, nil, engine.InvalidValue("scope", "ambito non ammesso (project, application)")
	}
	return sub, el, nil
}

// subjectOnWorkPackage: il requisito nasce sul work package, oppure sul suo progetto se l'ambito è di progetto.
func (s *Service) subjectOnWorkPackage(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in CreateInput) (subject, *engine.Element, error) {
	sys := reader(actor.MemberID)
	sub := subject{wp: el}
	req, err := s.eng.Get(ctx, tx, sys, sqlval.Deref(el.ParentID))
	if err != nil {
		return subject{}, nil, err
	}
	sub.proj = req
	if sub.req, err = s.originRequest(ctx, tx, sys, req.ID); err != nil {
		return subject{}, nil, err
	}
	if in.Scope == "project" {
		sub.wp = nil
	}
	return sub, req, nil
}

// normalizeText ripulisce titolo e testo (il titolo di ripiego è l'inizio del testo) e ne controlla i limiti.
func (in *CreateInput) normalizeText() error {
	in.Title, in.Text = strings.TrimSpace(in.Title), strings.TrimSpace(in.Text)
	if in.Title == "" && in.Text != "" {
		in.Title = titleOf(in.Text)
	}
	if in.Title == "" || len(in.Title) > 500 {
		return engine.TooLong("title", 500, "titolo obbligatorio (massimo 500 caratteri)")
	}
	if len(in.Text) > 10000 || len(in.Category) > 120 {
		return engine.InvalidCode("validation.requirements.text_too_long", "text", "testo o categoria troppo lunghi")
	}
	return nil
}

// Create inserisce a mano un requisito su una richiesta (di progetto, o di applicazione
// indicando l'impatto) o su un impatto (di applicazione).
func (s *Service) Create(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in CreateInput) (*View, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	sub, req, err := s.createSubject(ctx, tx, actor, el, in)
	if err != nil {
		return nil, err
	}
	ok, err := s.canCreate(ctx, tx, actor, req, el)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	if err := in.normalizeText(); err != nil {
		return nil, err
	}
	teamID, err := in.verifier(ctx, tx)
	if err != nil {
		return nil, err
	}
	r, err := s.create(ctx, tx, actor, sub, NewRequirement{Title: in.Title, Text: in.Text, Category: in.Category, Origin: "manual",
		Method: in.Method, Check: in.Check, Criterion: in.Criterion, VerifierTeamID: teamID, VerifierArea: in.verifierArea, VerifierRole: in.VerifierRole})
	if err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, r.ID)
}

// UpdateInput modifica categoria e criterio di verifica (titolo e testo si modificano
// sull'elemento). Solo finché il requisito è proposto o accettato.
type UpdateInput struct {
	Category     *string `json:"category"`
	Method       *string `json:"verification_method"`
	Check        *string `json:"verification_check"`
	Criterion    *string `json:"verification_criterion"`
	VerifierTeam *string `json:"verifier_team"`
	VerifierRole *string `json:"verifier_role"`
	// Scope e Impact cambiano l'ambito (project = tutta la richiesta, application = solo l'impatto indicato).
	// Assenti = invariato. Vale per i requisiti di una richiesta, non per quelli di progetto o work package.
	Scope  *string `json:"scope"`
	Impact *string `json:"impact"`
}

// Update modifica il criterio di verifica del requisito.
func (s *Service) Update(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in UpdateInput) (*View, error) {
	el, err := s.resolve(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	info, err := loadInfo(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	owner, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleOwner})
	if err != nil {
		return nil, err
	}
	if !owner && !actor.Has(rbac.ElementWrite) {
		return nil, engine.ErrForbidden
	}
	if info.Stage != StageProposed && info.Stage != StageAccepted {
		return nil, engine.InvalidCode("validation.requirements.verification_after_stage", "stage", "il criterio di verifica si cambia solo prima della realizzazione")
	}
	scopeNow := ""
	if in.Scope != nil && *in.Scope != "" {
		var err error
		if scopeNow, err = s.changeScope(ctx, tx, actor, el, info, *in.Scope, sqlval.Deref(in.Impact)); err != nil {
			return nil, err
		}
	}
	ci := mergeCriterion(info, in)
	teamID, err := ci.verifier(ctx, tx)
	if err != nil {
		return nil, err
	}
	category := info.Category
	if in.Category != nil {
		category = strings.TrimSpace(*in.Category)
	}
	q := reqsql.New(tx)
	if err := q.UpdateRequirementCriterion(ctx, reqsql.UpdateRequirementCriterionParams{ElementID: el.ID, Category: category, VerificationMethod: ci.Method,
		VerificationCheck: sqlval.OptionalString(ci.Check), VerificationCriterion: ci.Criterion, VerifierUnitID: sqlval.OptionalString(teamID),
		VerifierRole: sqlval.OptionalString(ci.VerifierRole), VerifierArea: sqlval.OptionalString(ci.verifierArea)}); err != nil {
		return nil, err
	}
	// Chi verifica cambia: si riassegna il ruolo.
	if in.VerifierTeam != nil || in.VerifierRole != nil {
		if err := reassignVerifiers(ctx, tx, actor, el.ID, teamID, ci.VerifierRole, cmp.Or(info.RequestID, sqlval.Deref(info.ProjectID))); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "requirement", "criterion",
		criterionActivity{Category: category, Method: ci.Method, Criterion: ci.Criterion}, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "requirement.update", TypeKey, el.ID, requirementUpdateAudit{Method: ci.Method, VerifierTeam: teamID, VerifierRole: ci.VerifierRole, Scope: scopeNow}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// mergeCriterion parte dal criterio di verifica di oggi e ci applica i campi che l'aggiornamento indica; senza evidenza non c'è un controllo.
func mergeCriterion(info *Info, in UpdateInput) CreateInput {
	ci := CreateInput{Method: info.Method, Check: sqlval.Deref(info.Check), Criterion: info.Criterion, VerifierTeam: sqlval.Deref(info.VerifierTeamK), VerifierRole: sqlval.Deref(info.VerifierRole)}
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = strings.TrimSpace(*v)
		}
	}
	set(&ci.Method, in.Method)
	set(&ci.Check, in.Check)
	set(&ci.Criterion, in.Criterion)
	if in.VerifierTeam != nil || in.VerifierRole != nil {
		ci.VerifierTeam, ci.VerifierRole = "", ""
		set(&ci.VerifierTeam, in.VerifierTeam)
		set(&ci.VerifierRole, in.VerifierRole)
	}
	if ci.Method != "evidence" {
		ci.Check = ""
	}
	return ci
}

// reassignVerifiers toglie i verificatori del requisito e dà il ruolo al team scelto o ai titolari del ruolo indicato
// sulla cella (o, in mancanza, sull'oggetto principale).
func reassignVerifiers(ctx context.Context, tx pgx.Tx, actor engine.Actor, requirementID, teamID, role, mainID string) error {
	q := reqsql.New(tx)
	if err := q.DeleteRoleAssignments(ctx, reqsql.DeleteRoleAssignmentsParams{ElementID: requirementID, RoleKey: RoleVerifier}); err != nil {
		return err
	}
	if teamID != "" {
		return setUnitRole(ctx, tx, actor, requirementID, RoleVerifier, teamID)
	}
	impID, err := q.CellImpactOrWorkPackage(ctx, requirementID)
	if err != nil {
		return err
	}
	hs, err := holdersOf(ctx, tx, []string{role}, sqlval.Deref(impID), mainID)
	if err != nil {
		return err
	}
	for _, h := range hs {
		if err := h.assign(ctx, tx, actor, requirementID, RoleVerifier); err != nil {
			return err
		}
	}
	return nil
}

// changeScope cambia l'ambito di un requisito di richiesta, ancora proposto o accettato: da «tutta la richiesta» a
// «solo un impatto» (si tolgono le celle degli altri impatti), da un impatto a un altro, o da un impatto a tutta la
// richiesta (si aggiungono le celle mancanti). Le regole sono quelle della creazione; una cella già lavorata
// (realizzata, verificata, non applicabile, coperta da deroga o con una verifica firmata) non si perde: in quel caso
// l'ambito non si cambia. Chi realizza il requisito resta chi è: si cambia dalla scheda dei ruoli. Restituisce
// l'ambito scritto, o "" se non è cambiato niente.
func (s *Service) changeScope(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, info *Info, scope, impactRef string) (string, error) {
	if info.ProjectID != nil || info.RequestID == "" {
		return "", engine.InvalidCode("validation.requirements.scope_fixed", "scope", "l'ambito si cambia solo nei requisiti di una richiesta")
	}
	if scope != "project" && scope != "application" {
		return "", engine.InvalidValue("scope", "ambito non ammesso (project, application)")
	}
	q := reqsql.New(tx)
	cur, err := q.RequirementImpactForUpdate(ctx, el.ID)
	if err != nil {
		return "", err
	}
	impID, err := s.scopeImpact(ctx, tx, actor, info, scope, impactRef)
	if err != nil {
		return "", err
	}
	if (scope == "project" && cur == nil) || (scope == "application" && sqlval.Deref(cur) == impID) {
		return "", nil
	}
	newParent := info.RequestID
	if impID != "" {
		newParent = impID
	}
	// Il requisito si sposta sotto un altro elemento: la riservatezza dev'essere la stessa (altrimenti si cambierebbe chi lo vede).
	sameConf, err := q.SameConfidentiality(ctx, reqsql.SameConfidentialityParams{ElementID: el.ID, ParentID: newParent})
	if err != nil {
		return "", err
	}
	if !sameConf {
		return "", engine.InvalidCode("validation.requirements.scope_confidential", "scope", "il nuovo ambito ha una riservatezza diversa: l'ambito non si cambia")
	}
	if err := s.moveCells(ctx, tx, q, el, info, scope, impID); err != nil {
		return "", err
	}
	if err := q.SetRequirementScope(ctx, reqsql.SetRequirementScopeParams{ElementID: el.ID, Scope: scope, ImpactID: sqlval.OptionalString(impID)}); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return "", engine.InvalidCode("validation.requirements.scope_duplicate", "scope", "c'è già lo stesso requisito di catalogo sul nuovo ambito")
		}
		return "", err
	}
	if err := q.SetElementParent(ctx, reqsql.SetElementParentParams{ElementID: el.ID, ParentID: newParent}); err != nil {
		return "", err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "requirement", "scope", scopeActivity{Scope: scope}, nil); err != nil {
		return "", err
	}
	return scope, nil
}

// scopeImpact risolve l'impatto su cui il requisito diventa di applicazione (vuoto se l'ambito è di progetto) e controlla che sia della richiesta.
func (s *Service) scopeImpact(ctx context.Context, tx pgx.Tx, actor engine.Actor, info *Info, scope, impactRef string) (string, error) {
	impID := ""
	if scope == "application" {
		if impactRef == "" {
			return "", engine.Required("impact", "indica l'impatto (applicazione) del requisito")
		}
		imp, err := s.eng.Get(ctx, tx, actor, impactRef)
		if errors.Is(err, engine.ErrNotFound) {
			return "", engine.NotFound("impact", "impact", "impatto inesistente")
		}
		if err != nil {
			return "", err
		}
		if imp.TypeKey != ImpactType || sqlval.Deref(imp.ParentID) != info.RequestID {
			return "", engine.InvalidCode("validation.requirements.impact_not_of_request", "impact", "l'impatto non è di questa richiesta")
		}
		impID = imp.ID
	}
	return impID, nil
}

// moveCells adegua le celle al nuovo ambito: su un'applicazione sola non si perdono celle lavorate; su tutta la richiesta si aggiungono quelle che mancano.
func (s *Service) moveCells(ctx context.Context, tx pgx.Tx, q *reqsql.Queries, el *engine.Element, info *Info, scope, impID string) error {
	if scope == "application" {
		worked, err := q.CountWorkedCells(ctx, reqsql.CountWorkedCellsParams{RequirementID: el.ID, ImpactID: impID})
		if err != nil {
			return err
		}
		if worked > 0 {
			return engine.InvalidParams("validation.requirements.scope_cells_worked", "scope", map[string]any{"count": worked},
				"%d celle sono già lavorate (realizzate, verificate o coperte da deroga) e non si perdono: l'ambito non si restringe", worked)
		}
		if err := q.DeleteOtherCells(ctx, reqsql.DeleteOtherCellsParams{RequirementID: el.ID, ImpactID: impID}); err != nil {
			return err
		}
		if err := addCell(ctx, tx, el.ID, info.RequestID, "", impID); err != nil {
			return err
		}
	} else if err := q.AddRequestCells(ctx, reqsql.AddRequestCellsParams{RequirementID: el.ID, RequestID: info.RequestID}); err != nil {
		return err
	}
	return nil
}

// ---------------------------------------------------------------------------
// Celle: pronta per la verifica, verifica

// cell carica una cella bloccandola per la modifica.
func (s *Service) cell(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, impactRef string) (*engine.Element, *cellRow, error) {
	el, err := s.resolve(ctx, tx, actor, ref)
	if err != nil {
		return nil, nil, err
	}
	imp, err := s.eng.Get(ctx, tx, reader(actor.MemberID), impactRef)
	if err != nil {
		return nil, nil, err
	}
	if err := reqsql.New(tx).LockCell(ctx, reqsql.LockCellParams{RequirementID: el.ID, ImpactID: imp.ID}); err != nil {
		return nil, nil, err
	}
	rows, err := s.loadCells(ctx, tx, "x.element_id = $1 and c.target_element_id = $2", el.ID, imp.ID)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 || !rows[0].hasCell() || rows[0].ImpactCat == "cancelled" {
		return nil, nil, engine.InvalidCode("validation.requirements.not_for_impact", "impact", "il requisito non si applica a questo impatto")
	}
	return el, &rows[0], nil
}

// notifyRole avvisa i titolari di un ruolo sull'elemento (più i membri indicati).
func (s *Service) notifyRole(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, role string, payload any, members ...string) error {
	hs, err := holdersOf(ctx, tx, []string{role}, elementID)
	if err != nil {
		return err
	}
	var groups []string
	for _, h := range hs {
		members, groups = append(append(members, h.member), h.people...), append(groups, h.group)
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRequirement, ElementID: elementID, ActorID: actor.MemberID,
		Members: members, Groups: groups}, payload)
	return err
}
