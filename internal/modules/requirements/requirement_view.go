package requirements

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/rbac"
)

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
	// VerifierUnassigned: chi verifica è una competenza (VerifierTeam) che non ha ancora un'unità.
	VerifierUnassigned bool    `json:"verifier_unassigned"`
	VerifierRoleN      *string `json:"verifier_role_name"`
	CreatedAt          string  `json:"created_at"`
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
