package requirements

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/db"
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

// ---------------------------------------------------------------------------
// Vista del requisito

// Info sono i dati del requisito.
type Info struct {
	ID            string  `json:"id"`
	Key           string  `json:"key"`
	Title         string  `json:"title"`
	Text          string  `json:"text"`
	Scope         string  `json:"scope"`
	Origin        string  `json:"origin"`
	Category      string  `json:"category"`
	Stage         string  `json:"stage"`
	Phase         string  `json:"phase"`
	RequestID     string  `json:"request_id"`
	RequestKey    string  `json:"request_key"`
	RequestTitle  string  `json:"request_title"`
	ImpactKey     *string `json:"impact_key"`
	Application   *string `json:"application"`
	ReviewKey     *string `json:"review_key"`
	ReviewTitle   *string `json:"review_title"`
	Prescription  *string `json:"prescription"`
	CatalogKey    *string `json:"catalog_key"`
	CatalogName   *string `json:"catalog_name"`
	CatalogVer    *int32  `json:"catalog_version"`
	CatalogItem   *string `json:"catalog_item"`
	BaselineKey   *string `json:"baseline_key"`
	Method        string  `json:"verification_method"`
	Check         *string `json:"verification_check"`
	Criterion     string  `json:"verification_criterion"`
	VerifierTeam  *string `json:"verifier_team"`
	VerifierTeamK *string `json:"verifier_team_key"` // codice dell'unità, o il suo id se non ne ha
	VerifierRole  *string `json:"verifier_role"`
	VerifierRoleN *string `json:"verifier_role_name"`
	CreatedAt     string  `json:"created_at"`
	// Progetto e work package: un requisito nato da una valutazione del progetto sta sul progetto, con le
	// celle sui work package (WorkPackageKey: il work package di un requisito di applicazione).
	ProjectID      *string `json:"project_id"`
	ProjectKey     *string `json:"project_key"`
	ProjectTitle   *string `json:"project_title"`
	WorkPackageKey *string `json:"work_package_key"`
}

func loadInfo(ctx context.Context, tx pgx.Tx, id string) (*Info, error) {
	row, err := reqsql.New(tx).RequirementInfo(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	info := Info(row)
	return &info, nil
}

// CellCan sono le azioni dell'attore su una cella.
type CellCan struct {
	Ready     bool   `json:"ready"`
	Verify    bool   `json:"verify"`
	Exception bool   `json:"exception"`
	WhyNot    string `json:"why_not,omitempty"` // perché non può verificare (separazione dei compiti)
	// ByAdmin: la verifica è d'ufficio (chi amministra, senza il ruolo o avendo realizzato): serve la motivazione.
	ByAdmin bool `json:"by_admin,omitempty"`
}

// Cell è una cella del requisito (un impatto) con lo stato e chi l'ha realizzata o verificata.
type Cell struct {
	ImpactID         string     `json:"impact_id"`
	ImpactKey        string     `json:"impact_key"`
	Application      string     `json:"application"`
	Team             string     `json:"team"`
	Status           string     `json:"status"`
	StatusLabel      string     `json:"status_label"`
	ExceptionKey     string     `json:"exception_key,omitempty"`
	ExpiresOn        *string    `json:"expires_on,omitempty"`
	ExceptionExpired bool       `json:"exception_expired,omitempty"`
	ImplementedBy    *string    `json:"implemented_by"`
	ImplementedAt    *time.Time `json:"implemented_at"`
	VerifiedBy       *string    `json:"verified_by"`
	VerifiedAt       *time.Time `json:"verified_at"`
	Can              CellCan    `json:"can"`
}

// VerificationView è una verifica registrata, con le evidenze e la firma.
type VerificationView struct {
	ID          string     `json:"id"`
	ImpactKey   string     `json:"impact_key"`
	Outcome     string     `json:"outcome"`
	Method      string     `json:"method"`
	Collector   *string    `json:"collector"`
	Note        string     `json:"note"`
	Links       []string   `json:"links"`
	Attachments []Evidence `json:"attachments"`
	EvidenceKey *string    `json:"evidence_key"`
	EvidenceTtl *string    `json:"evidence_title"`
	By          *string    `json:"by"`
	At          time.Time  `json:"at"`
	Signature   string     `json:"signature"`
	AttIDs      []string   `json:"-"`
}

// Evidence è un allegato citato da una verifica.
type Evidence struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Sha256 string `json:"sha256"`
}

// ExceptionSummary è una deroga del requisito.
type ExceptionSummary struct {
	ID        string    `json:"id"`
	Key       string    `json:"key"`
	Stage     string    `json:"stage"`
	Phase     string    `json:"phase"`
	RiskLevel string    `json:"risk_level"`
	RiskName  string    `json:"risk_name"`
	ExpiresOn string    `json:"expires_on"`
	Impacts   []string  `json:"impacts"`
	CreatedAt time.Time `json:"created_at"`
}

// View è la pagina del requisito.
type View struct {
	Requirement *Info `json:"requirement"`
	// Verifiers: chi ha davvero il ruolo di verificatore sull'elemento (persone e gruppi), quello che
	// decide chi può verificare. La card «Chi verifica» legge questo: il ruolo si
	// cambia anche dalla scheda dei ruoli, non solo con il team o il ruolo del requisito.
	Verifiers     []string           `json:"verifiers"`
	Element       *engine.Element    `json:"element"`
	Cells         []Cell             `json:"cells"`
	Verifications []VerificationView `json:"verifications"`
	Exceptions    []ExceptionSummary `json:"exceptions"`
	Settings      *Settings          `json:"settings"`
	Can           struct {
		Edit      bool `json:"edit"`
		Verify    bool `json:"verify"` // è tra i verificatori
		Exception bool `json:"exception"`
	} `json:"can"`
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

// View restituisce il requisito con celle, verifiche, deroghe e permessi dell'attore.
func (s *Service) View(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
	el, err := s.resolve(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	info, err := loadInfo(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	v := &View{Requirement: info, Element: el, Cells: []Cell{}, Verifications: []VerificationView{}, Exceptions: []ExceptionSummary{}}
	if v.Settings, err = loadSettings(ctx, tx); err != nil {
		return nil, err
	}
	rows, err := s.loadCells(ctx, tx, "x.element_id = $1", el.ID)
	if err != nil {
		return nil, err
	}
	owner, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleOwner})
	if err != nil {
		return nil, err
	}
	verifier, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleVerifier})
	if err != nil {
		return nil, err
	}
	pending, err := pendingExceptionImpacts(ctx, tx, el.ID, s.today())
	if err != nil {
		return nil, err
	}
	today := s.today()
	writer := actor.Has(rbac.ElementWrite)
	for _, r := range rows {
		if !r.hasCell() || r.ImpactCat == "cancelled" {
			continue
		}
		c, err := s.viewCell(ctx, tx, actor, r, today, cellRoles{owner: owner, writer: writer, verifier: verifier}, pending)
		if err != nil {
			return nil, err
		}
		v.Can.Exception = v.Can.Exception || c.Can.Exception
		v.Cells = append(v.Cells, c)
	}
	v.Can.Edit = (owner || writer) && slices.Contains([]string{StageProposed, StageAccepted}, info.Stage)
	v.Can.Verify = verifier || engine.ActsAsAdmin(actor)
	if v.Verifiers, err = verifierNames(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if v.Verifications, err = verifications(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if v.Exceptions, err = exceptionsOf(ctx, tx, el.ID, v.Settings); err != nil {
		return nil, err
	}
	return v, nil
}

// cellRoles raccoglie i ruoli di chi guarda il requisito, per decidere che cosa può fare su ogni cella.
type cellRoles struct{ owner, writer, verifier bool }

// viewCell compone una cella con lo stato e ciò che chi guarda può farne (pronto, deroga, verifica, anche d'ufficio).
func (s *Service) viewCell(ctx context.Context, tx pgx.Tx, actor engine.Actor, r cellRow, today time.Time, roles cellRoles, pending map[string]bool) (Cell, error) {
	st := r.status(today)
	c := Cell{ImpactID: r.ImpactID, ImpactKey: r.ImpactKey, Application: r.Application, Team: r.Team, Status: st,
		StatusLabel: StatusLabels[st], ExceptionKey: r.ExceptionKey, ExceptionExpired: r.exceptionExpired(today),
		ImplementedBy: r.ImplementedBy, ImplementedAt: r.ImplementedAt, VerifiedBy: r.VerifiedBy, VerifiedAt: r.VerifiedAt}
	if r.ExpiresOn != nil {
		d := r.ExpiresOn.Format(time.DateOnly)
		c.ExpiresOn = &d
	}
	impl, err := implementer(ctx, tx, r.ImpactID, actor.MemberID, r.ImplementedByID)
	if err != nil {
		return c, err
	}
	teamSide := roles.owner || roles.writer || impl
	c.Can.Ready = teamSide && st == "open" && slices.Contains([]string{StageAccepted, StageImplementing, StageToVerify, StageVerified, StageWaived}, r.Stage)
	c.Can.Exception = teamSide && (st == "proposed" || st == "open" || st == "to_verify") && !pending[r.ImpactID]
	if st == "to_verify" && engine.ActsAsAdmin(actor) && (!roles.verifier || impl) {
		c.Can.Verify, c.Can.ByAdmin = true, true // d'ufficio, con la motivazione
	} else if st == "to_verify" && roles.verifier {
		if impl {
			c.Can.WhyNot = "hai realizzato o fai parte del team che realizza: la verifica spetta a un altro verificatore"
		} else {
			c.Can.Verify = true
		}
	}
	return c, nil
}

// verifierNames: i nomi di chi ha il ruolo di verificatore sull'elemento (persone e gruppi).
func verifierNames(ctx context.Context, tx pgx.Tx, elementID string) ([]string, error) {
	return reqsql.New(tx).VerifierNames(ctx, reqsql.VerifierNamesParams{ElementID: elementID, RoleKey: RoleVerifier})
}

// AlignVerifier riallinea il team verificatore del requisito dopo un cambio del ruolo dalla scheda
// dei ruoli (rotta degli stakeholder): se ora il ruolo lo ha soltanto un'unità, quell'unità diventa
// il verificatore del requisito, così modifica e card dicono lo stesso. Negli altri casi (persone
// scelte a mano) la card legge comunque chi ha il ruolo.
func AlignVerifier(ctx context.Context, tx pgx.Tx, elementID string) error {
	return reqsql.New(tx).AlignVerifier(ctx, reqsql.AlignVerifierParams{ElementID: elementID, RoleKey: RoleVerifier})
}

func verifications(ctx context.Context, tx pgx.Tx, requirementID string) ([]VerificationView, error) {
	q := reqsql.New(tx)
	rows, err := q.Verifications(ctx, requirementID)
	if err != nil {
		return nil, err
	}
	out := make([]VerificationView, len(rows))
	for i, r := range rows {
		out[i] = VerificationView{ID: r.ID, ImpactKey: r.ImpactKey, Outcome: r.Outcome, Method: r.Method, Collector: r.Collector, Note: r.Note,
			Links: r.Links, Attachments: []Evidence{}, EvidenceKey: r.EvidenceKey, EvidenceTtl: r.EvidenceTitle, By: r.By, At: r.At,
			Signature: r.Signature, AttIDs: r.AttIds}
		if len(r.AttIds) == 0 {
			continue
		}
		atts, err := q.AttachmentsByIDs(ctx, r.AttIds)
		if err != nil {
			return nil, err
		}
		out[i].Attachments = make([]Evidence, len(atts))
		for k, a := range atts {
			out[i].Attachments[k] = Evidence(a)
		}
	}
	return out, nil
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
	id, err := verifierUnit(ctx, tx, in.VerifierTeam, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.NotFound("verifier_team", "team", "team valutatore inesistente")
	}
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
		Method: in.Method, Check: in.Check, Criterion: in.Criterion, VerifierTeamID: teamID, VerifierRole: in.VerifierRole})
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
		VerifierRole: sqlval.OptionalString(ci.VerifierRole)}); err != nil {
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

// ReadyInput segnala che la cella è realizzata e pronta per la verifica.
type ReadyInput struct {
	Note string `json:"note"`
}

// Ready: chi realizza (il team dell'impatto, il responsabile del requisito, element.write)
// segna la cella come realizzata; i verificatori ricevono la notifica.
func (s *Service) Ready(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, impactRef string, in ReadyInput) (*View, error) {
	el, c, err := s.cell(ctx, tx, actor, ref, impactRef)
	if err != nil {
		return nil, err
	}
	owner, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleOwner})
	if err != nil {
		return nil, err
	}
	impl, err := implementer(ctx, tx, c.ImpactID, actor.MemberID, nil)
	if err != nil {
		return nil, err
	}
	if !owner && !impl && !actor.Has(rbac.ElementWrite) {
		return nil, engine.ErrForbidden
	}
	switch st := c.status(s.today()); {
	case st == "proposed":
		return nil, engine.InvalidCode("validation.requirements.accept_first", "stage", "il requisito va prima accettato")
	case st != "open":
		return nil, engine.InvalidParams("validation.requirements.cell_already", "status", map[string]any{"status": strings.ToLower(StatusLabels[st])}, "la cella è già %s", strings.ToLower(StatusLabels[st]))
	}
	note := strings.TrimSpace(in.Note)
	if len(note) > 5000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	if err := reqsql.New(tx).MarkCellReady(ctx, reqsql.MarkCellReadyParams{RequirementID: el.ID, ImpactID: c.ImpactID,
		ImplementedBy: sqlval.OptionalString(actor.MemberID), Note: note}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "requirement", "ready", readyActivity{Impact: c.ImpactKey, Note: note}, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "requirement.ready", TypeKey, el.ID, readyAudit{Impact: c.ImpactID}); err != nil {
		return nil, err
	}
	if err := s.syncPhase(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	if err := s.notifyRole(ctx, tx, actor, el.ID, RoleVerifier, toVerifyNotice{Event: "to_verify", Impact: c.ImpactKey, Application: c.Application}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// VerifyInput è la verifica di una cella: esito, evidenze e nota.
type VerifyInput struct {
	Outcome     string   `json:"outcome"` // verified | rejected
	Note        string   `json:"note"`
	Links       []string `json:"links"`
	Attachments []string `json:"attachments"`      // id degli allegati del requisito
	Evidence    string   `json:"evidence_element"` // chiave o id di un elemento (facoltativo)
}

// Verify registra la verifica firmata di una cella. La può fare solo un verificatore del
// requisito che non l'ha realizzata e non fa parte del team dell'impatto (separazione dei
// compiti). Esito positivo: la cella è verificata; negativo (con motivazione): torna da
// realizzare.
func (s *Service) Verify(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, impactRef string, in VerifyInput) (*View, error) {
	el, c, err := s.cell(ctx, tx, actor, ref, impactRef)
	if err != nil {
		return nil, err
	}
	in.Note = strings.TrimSpace(in.Note)
	if err := s.authorizeVerify(ctx, tx, actor, el, c, in); err != nil {
		return nil, err
	}
	links, atts, evidenceID, err := s.verifyEvidence(ctx, tx, actor, el, in)
	if err != nil {
		return nil, err
	}
	q := reqsql.New(tx)
	id := db.NewID()
	at := s.Now().UTC().Truncate(time.Microsecond)
	// Firma: SHA-256 del contenuto verificato, di chi lo firma e del momento.
	attIDs, attSHA := make([]string, len(atts)), make([]string, len(atts))
	for i, a := range atts {
		attIDs[i], attSHA[i] = a.ID, a.Sha256
	}
	// Mappa di proposito: la firma è l'hash del JSON con le chiavi in ordine alfabetico, e quell'ordine non va cambiato.
	signed, _ := json.Marshal(map[string]any{"verification": id, "requirement": el.ID, "impact": c.ImpactID, "outcome": in.Outcome,
		"note": in.Note, "links": links, "attachments": attSHA, "evidence": evidenceID, "verifier": actor.MemberID,
		"at": at.Format(time.RFC3339Nano)})
	sum := sha256.Sum256(signed)
	signature := hex.EncodeToString(sum[:])
	if err := q.InsertVerification(ctx, reqsql.InsertVerificationParams{ID: id, RequirementID: el.ID, ImpactID: c.ImpactID, Outcome: in.Outcome,
		Note: in.Note, Links: links, AttachmentIds: attIDs, EvidenceElementID: sqlval.OptionalString(evidenceID),
		VerifiedBy: sqlval.OptionalString(actor.MemberID), VerifiedAt: at, Signature: signature}); err != nil {
		return nil, err
	}
	if in.Outcome == "verified" {
		err = q.MarkCellVerified(ctx, reqsql.MarkCellVerifiedParams{RequirementID: el.ID, ImpactID: c.ImpactID,
			VerifiedBy: sqlval.OptionalString(actor.MemberID), VerifiedAt: at, VerificationID: id})
	} else {
		err = q.MarkCellRejected(ctx, reqsql.MarkCellRejectedParams{RequirementID: el.ID, ImpactID: c.ImpactID, VerificationID: id})
	}
	if err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "verification", in.Outcome,
		verificationActivity{Impact: c.ImpactKey, Signature: signature, Links: len(links), Attachments: len(atts)}, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "requirement.verify", TypeKey, el.ID, verificationAudit{Verification: id, Impact: c.ImpactID,
		Outcome: in.Outcome, Signature: signature, Attachments: attSHA, Evidence: evidenceID}); err != nil {
		return nil, err
	}
	if err := s.syncPhase(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	members := []string{sqlval.Deref(c.ImplementedByID)}
	if err := s.notifyRole(ctx, tx, actor, el.ID, RoleOwner, verifiedNotice{Event: in.Outcome, Impact: c.ImpactKey}, members...); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// authorizeVerify decide se chi agisce può verificare la cella: verificatore che non l'ha realizzata, oppure chi amministra l'organizzazione (con motivazione e traccia).
func (s *Service) authorizeVerify(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c *cellRow, in VerifyInput) error {
	verifier, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleVerifier})
	if err != nil {
		return err
	}
	impl, err := implementer(ctx, tx, c.ImpactID, actor.MemberID, c.ImplementedByID)
	if err != nil {
		return err
	}
	// Chi amministra l'organizzazione verifica d'ufficio, anche senza il ruolo o avendo realizzato, con
	// la motivazione nella nota (engine/by_admin.go); chi verifica lo sa.
	byAdmin := (!verifier || impl) && engine.ActsAsAdmin(actor)
	if !verifier && !byAdmin {
		return engine.ErrForbidden
	}
	if impl && !byAdmin {
		return errSoD
	}
	if st := c.status(s.today()); st != "to_verify" {
		return engine.InvalidParams("validation.requirements.cell_not_ready", "status", map[string]any{"status": strings.ToLower(StatusLabels[st])}, "si verifica una cella pronta per la verifica (ora è %s)", strings.ToLower(StatusLabels[st]))
	}
	if byAdmin {
		ids, names, err := engine.RoleHolders(ctx, tx, el.ID, []string{RoleVerifier})
		if err != nil {
			return err
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "requirement.verify", ElementID: el.ID,
			InPlaceOf: engine.InPlaceOfRole(names, "i verificatori del requisito"), Members: ids, Reason: in.Note, NeedReason: true,
			Extra: map[string]any{"impact": c.ImpactKey, "outcome": in.Outcome, "separation": impl}}); err != nil {
			return err
		}
	}
	return nil
}

// verifyEvidence controlla l'esito e la nota, e raccoglie le evidenze della verifica: link, allegati del requisito ed elemento collegato.
func (s *Service) verifyEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in VerifyInput) ([]string, []reqsql.RequirementAttachmentsRow, string, error) {
	switch in.Outcome {
	case "verified":
	case "rejected":
		if in.Note == "" {
			return nil, nil, "", engine.Required("note", "per una verifica non superata serve la motivazione")
		}
	default:
		return nil, nil, "", engine.InvalidValue("outcome", "esito non ammesso (verified, rejected)")
	}
	if len(in.Note) > 10000 {
		return nil, nil, "", engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	links, err := evidenceLinks(in.Links)
	if err != nil {
		return nil, nil, "", err
	}
	if len(links) > 20 || len(in.Attachments) > 20 {
		return nil, nil, "", engine.InvalidCode("validation.requirements.evidence_too_many", "evidence", "al massimo 20 link e 20 allegati per verifica")
	}
	q := reqsql.New(tx)
	var atts []reqsql.RequirementAttachmentsRow
	if len(in.Attachments) > 0 {
		var err error
		if atts, err = q.RequirementAttachments(ctx, reqsql.RequirementAttachmentsParams{ElementID: el.ID, Ids: in.Attachments}); err != nil {
			return nil, nil, "", err
		}
		if len(atts) != len(slices.Compact(slices.Sorted(slices.Values(in.Attachments)))) {
			return nil, nil, "", engine.InvalidCode("validation.requirements.attachments_not_of_requirement", "attachments", "gli allegati devono essere del requisito")
		}
	}
	var evidenceID string
	if strings.TrimSpace(in.Evidence) != "" {
		ev, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(in.Evidence))
		if err != nil {
			return nil, nil, "", engine.NotFound("evidence_element", "", "elemento dell'evidenza inesistente")
		}
		evidenceID = ev.ID
	}
	if in.Outcome == "verified" && in.Note == "" && len(links) == 0 && len(atts) == 0 && evidenceID == "" {
		return nil, nil, "", engine.Required("evidence", "serve almeno un'evidenza: una nota, un link, un allegato o un elemento")
	}
	return links, atts, evidenceID, nil
}

// evidenceLinks pulisce i link dell'evidenza e accetta solo indirizzi http o https.
func evidenceLinks(in []string) ([]string, error) {
	links := []string{}
	for _, l := range in {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		u, err := url.Parse(l)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(l) > 2000 {
			return nil, engine.InvalidValue("links", "link non valido: %s (serve http o https)", l)
		}
		links = append(links, l)
	}
	return links, nil
}

// errSoD: separazione dei compiti sulla verifica.
var errSoD = fmt.Errorf("%w: separazione dei compiti, chi realizza il requisito (o fa parte del team dell'impatto) non lo verifica", engine.ErrForbidden)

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

// ---------------------------------------------------------------------------
// Inbox dei verificatori

// InboxItem è una cella da verificare.
type InboxItem struct {
	RequirementID  string    `json:"requirement_id"`
	RequirementKey string    `json:"requirement_key"`
	Title          string    `json:"title"`
	Category       string    `json:"category"`
	Scope          string    `json:"scope"`
	ImpactKey      string    `json:"impact_key"`
	Application    string    `json:"application"`
	Team           string    `json:"team"`
	RequestKey     string    `json:"request_key"`
	RequestTitle   string    `json:"request_title"`
	ImplementedBy  *string   `json:"implemented_by"`
	Since          time.Time `json:"since"`
}

// Inbox: le celle da verificare per cui l'attore è verificatore e che non ha realizzato
// (né il suo team), dalla più vecchia.
func (s *Service) Inbox(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]InboxItem, error) {
	items, _, err := s.InboxN(ctx, tx, actor, InboxLimit)
	return items, err
}

// InboxLimit: celle della coda per risposta se il client non chiede altro; InboxMax è il tetto.
// Oltre il limite la risposta porta more e l'interfaccia chiede il resto.
const (
	InboxLimit = 500
	InboxMax   = 5000
)

// InboxN è Inbox con il numero di voci (0 = InboxLimit) e se la coda ne ha altre.
func (s *Service) InboxN(ctx context.Context, tx pgx.Tx, actor engine.Actor, limit int) ([]InboxItem, bool, error) {
	if limit <= 0 {
		limit = InboxLimit
	}
	limit = min(limit, InboxMax)
	// Il menu chiede questa coda a ogni pagina: chi non è verificatore di nulla (quasi tutti) non
	// paga il join a 13 tabelle.
	// Il ruolo si risolve prima: con il join Postgres leggeva tutte le assegnazioni dell'attore
	// (243.000 nel benchmark, 50 ms) invece di partire dall'indice (tenant, ruolo, persona).
	q := reqsql.New(tx)
	roleID, err := q.VerifierRoleID(ctx, RoleVerifier)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []InboxItem{}, false, nil
		}
		return nil, false, err
	}
	verifier, err := q.IsVerifierAnywhere(ctx, reqsql.IsVerifierAnywhereParams{RoleID: roleID, MemberID: actor.MemberID})
	if err != nil {
		return nil, false, err
	}
	if !verifier {
		return []InboxItem{}, false, nil
	}
	rows, err := q.VerificationInbox(ctx, reqsql.VerificationInboxParams{RoleKey: RoleVerifier, MemberID: actor.MemberID, RowLimit: int64(limit) + 1})
	if err != nil {
		return nil, false, err
	}
	out := make([]InboxItem, len(rows))
	for i, r := range rows {
		out[i] = InboxItem(r)
	}
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, nil
}
