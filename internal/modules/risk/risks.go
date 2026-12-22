package risk

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/sqlval"
)

import (
	"encoding/csv"
	"io"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/platform/rbac"
	"strconv"
)

// Trattamenti: chiave interna e nome italiano.
var treatments = map[string]string{"mitigate": "mitigare", "accept": "accettare", "transfer": "trasferire", "avoid": "evitare"}

func normTreatment(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", true
	}
	for en, it := range treatments {
		if s == en || s == it {
			return en, true
		}
	}
	return "", false
}

var acceptanceNames = map[string]string{"none": "nessuna", "pending": "in approvazione", "accepted": "accettato", "rejected": "non approvata", "expired": "scaduta"}

// Score è una valutazione su una matrice: probabilità, impatto, punteggio e fascia.
type Score struct {
	Likelihood     int    `json:"likelihood"`
	LikelihoodName string `json:"likelihood_name"`
	Impact         int    `json:"impact"`
	ImpactName     string `json:"impact_name"`
	Score          int    `json:"score"`
	Band           string `json:"band"`
	BandName       string `json:"band_name"`
	Tone           string `json:"tone"`
	Over           bool   `json:"over_appetite"`
}

func scoreOf(m *Matrix, l, i *int16) *Score {
	if l == nil || i == nil || *l < 1 || *i < 1 || int(*l) > len(m.Likelihood) || int(*i) > len(m.Impact) {
		return nil
	}
	sc := &Score{Likelihood: int(*l), Impact: int(*i), Score: int(*l) * int(*i)}
	sc.LikelihoodName, sc.ImpactName = m.Likelihood[*l-1].Name, m.Impact[*i-1].Name
	if b := m.Band(sc.Score); b != nil {
		sc.Band, sc.BandName, sc.Tone = b.Key, b.Name, b.Tone
	}
	sc.Over = m.Over(sc.Score)
	return sc
}

// riskRow è la riga di ext_risk con i dati dell'elemento.
type riskRow struct {
	ID, Key, Title, Body          string
	Phase, PhaseCat               string
	MatrixID                      string
	IL, II, RL, RI                *int16
	Treatment                     *string
	Category, Plan                string
	TreatmentDue, ReviewDue       *time.Time
	Acceptance                    string
	ApprovalID                    *string
	AcceptedAt                    *time.Time
	AcceptedUntil                 *time.Time
	AssessedAt                    *time.Time
	ReviewNotice, TreatmentNotice *time.Time
	CreatedAt, UpdatedAt          time.Time
}

func loadRisk(ctx context.Context, tx pgx.Tx, id string, lock bool) (*riskRow, error) {
	q := risksql.New(tx)
	var (
		row risksql.RiskByElementRow
		err error
	)
	if lock {
		var locked risksql.RiskByElementForUpdateRow
		locked, err = q.RiskByElementForUpdate(ctx, id)
		row = risksql.RiskByElementRow(locked)
	} else {
		row, err = q.RiskByElement(ctx, id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r := riskRow(row)
	return &r, nil
}

// RiskInput crea o modifica un rischio. Nella modifica solo i campi valorizzati cambiano.
type RiskInput struct {
	Title              *string  `json:"title"`
	Description        *string  `json:"description"`
	Category           *string  `json:"category"`
	Matrix             *string  `json:"matrix"`
	InherentLikelihood *int     `json:"inherent_likelihood"`
	InherentImpact     *int     `json:"inherent_impact"`
	ResidualLikelihood *int     `json:"residual_likelihood"`
	ResidualImpact     *int     `json:"residual_impact"`
	Treatment          *string  `json:"treatment"`
	TreatmentPlan      *string  `json:"treatment_plan"`
	TreatmentDue       *string  `json:"treatment_due"`
	ReviewDue          *string  `json:"review_due"`
	OwnerID            *string  `json:"owner_id"`
	Targets            []string `json:"targets"` // solo alla creazione: applicazioni, asset o fornitori (chiavi o id)
}

// canEditRisk: risk.admin, oppure il titolare del rischio sui dati del trattamento.
func canEditRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (bool, error) {
	if actor.Has(PermAdmin) {
		return true, nil
	}
	return engine.HasRole(ctx, tx, id, actor.MemberID, []string{RoleRiskOwner})
}

func pair(field string, m *Matrix, l, i *int) (*int16, *int16, error) {
	if l == nil && i == nil {
		return nil, nil, nil
	}
	if l == nil || i == nil {
		return nil, nil, engine.Required(field, "servono sia la probabilità sia l'impatto")
	}
	if *l == 0 && *i == 0 {
		return nil, nil, nil // azzera la valutazione
	}
	if *l < 1 || *l > len(m.Likelihood) || *i < 1 || *i > len(m.Impact) {
		return nil, nil, engine.InvalidParams("validation.risk.matrix_levels", field, map[string]any{"likelihood": len(m.Likelihood), "impact": len(m.Impact)}, "probabilità da 1 a %d e impatto da 1 a %d", len(m.Likelihood), len(m.Impact))
	}
	a, b := int16(*l), int16(*i)
	return &a, &b, nil
}

// CreateRisk crea un rischio nel registro, con la valutazione inerente se c'è.
//
// Il risk manager (risk.admin) compila tutto. Chi crea elementi (element.write) lo segnala,
// come un incidente: titolo, descrizione, categoria, matrice,
// valutazione inerente e le applicazioni, gli asset o i fornitori esposti. Titolare, residuo
// e trattamento li decide poi il risk manager.
func (s *Service) CreateRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, in RiskInput) (*RiskView, error) {
	admin := actor.Has(PermAdmin)
	if !canReportRisk(actor) {
		return nil, engine.ErrForbidden
	}
	if !admin && setsManagerFields(in) {
		return nil, engine.InvalidCode("validation.risk.report_fields", "owner_id",
			"chi segnala un rischio indica titolo, descrizione, categoria, valutazione inerente e cosa è esposto: titolare, residuo e trattamento li decide il risk manager")
	}
	if ok, err := typeExists(ctx, tx, RiskType); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.InvalidCode("validation.risk.not_configured", "type", "i rischi non sono configurati in questo tenant")
	}
	if in.Title == nil {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	m, err := matrixFor(ctx, tx, sqlval.Deref(in.Matrix))
	if err != nil {
		return nil, err
	}
	desc := sqlval.Deref(in.Description)
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: RiskSpace, TypeKey: RiskType, Title: *in.Title, BodyText: desc, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := risksql.New(tx).InsertRisk(ctx, risksql.InsertRiskParams{ElementID: el.ID, MatrixID: m.ID}); err != nil {
		return nil, err
	}
	in.Title, in.Description, in.Matrix = nil, nil, nil
	if err := s.writeRisk(ctx, tx, actor, el.ID, m, in, true); err != nil {
		return nil, err
	}
	if err := setOwner(ctx, tx, actor, el.ID, RoleRiskOwner, sqlval.Deref(in.OwnerID)); err != nil {
		return nil, err
	}
	for _, t := range in.Targets {
		if err := s.linkRisk(ctx, tx, actor, el.ID, t, !admin); err != nil {
			return nil, err
		}
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := auditedValue(ctx, tx, actor, "risk.create", RiskType, el.ID, riskCreated{Matrix: m.Key, Reported: !admin}); err != nil {
		return nil, err
	}
	return s.RiskView(ctx, tx, actor, el.ID)
}

// writeRisk applica la valutazione e il trattamento (già autorizzati).
func (s *Service) writeRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, m *Matrix, in RiskInput, created bool) error {
	cur, err := loadRisk(ctx, tx, id, true)
	if err != nil {
		return err
	}
	var changes riskChanges
	il, ii, rl, ri, err := scoresToWrite(m, cur, in, &changes)
	if err != nil {
		return err
	}
	treatment, err := treatmentToWrite(cur, in, &changes)
	if err != nil {
		return err
	}
	category, plan, err := textsToWrite(cur, in, &changes)
	if err != nil {
		return err
	}
	tdue, rdue, err := duesToWrite(cur, in, &changes)
	if err != nil {
		return err
	}
	if err := risksql.New(tx).UpdateRiskAssessment(ctx, risksql.UpdateRiskAssessmentParams{ElementID: id,
		InherentLikelihood: il, InherentImpact: ii, ResidualLikelihood: rl, ResidualImpact: ri,
		InherentScore: scoreProduct(il, ii), ResidualScore: scoreProduct(rl, ri), Treatment: treatment,
		Category: category, TreatmentPlan: plan, TreatmentDue: tdue, ReviewDue: rdue,
		Assessed: changes.Inherent || changes.Residual, TreatmentDueChanged: changes.TreatmentDue, ReviewDueChanged: changes.ReviewDue}); err != nil {
		return err
	}
	if changes.none() || created {
		return nil
	}
	payload := riskAssessment{}
	if sc := scoreOf(m, il, ii); sc != nil && changes.Inherent {
		v := fmt.Sprintf("%d × %d = %d (%s)", sc.Likelihood, sc.Impact, sc.Score, sc.BandName)
		payload.Inherent = &v
	}
	if sc := scoreOf(m, rl, ri); sc != nil && changes.Residual {
		v := fmt.Sprintf("%d × %d = %d (%s)", sc.Likelihood, sc.Impact, sc.Score, sc.BandName)
		payload.Residual = &v
	}
	if changes.Treatment != nil {
		v := treatments[*changes.Treatment]
		payload.Treatment = &v
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "risk", "assessment", payload, nil); err != nil {
		return err
	}
	return auditedValue(ctx, tx, actor, "risk.update", RiskType, id, riskUpdated{Changed: changes.fields()})
}

// UpdateRisk modifica valutazione, trattamento, titolare e testi del rischio. Il titolare può
// aggiornare trattamento, piano, scadenze e residuo; il resto vuole risk.admin.
func (s *Service) UpdateRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in RiskInput) (*RiskView, error) {
	el, err := s.resolveTyped(ctx, tx, actor, ref, RiskType)
	if err != nil {
		return nil, err
	}
	ok, err := canEditRisk(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	admin := actor.Has(PermAdmin)
	if !admin && touchesAdminFields(in) {
		return nil, engine.ErrForbidden
	}
	cur, err := loadRisk(ctx, tx, el.ID, true)
	if err != nil {
		return nil, err
	}
	if cur.Acceptance == "pending" && (in.ResidualImpact != nil || in.ResidualLikelihood != nil || in.Treatment != nil) {
		return nil, engine.InvalidCode("validation.risk.acceptance_pending", "acceptance", "l'accettazione è in approvazione: il residuo e il trattamento non si cambiano ora")
	}
	m, err := matrixByID(ctx, tx, cur.MatrixID)
	if err != nil {
		return nil, err
	}
	if m, err = switchRiskMatrix(ctx, tx, el.ID, m, in); err != nil {
		return nil, err
	}
	if in.Title != nil || in.Description != nil {
		if _, err := s.eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: el.Version, Title: in.Title, BodyText: in.Description}); err != nil {
			return nil, err
		}
	}
	if err := s.writeRisk(ctx, tx, actor, el.ID, m, in, false); err != nil {
		return nil, err
	}
	if in.OwnerID != nil {
		if err := changeOwner(ctx, tx, actor, el.ID, RoleRiskOwner, *in.OwnerID); err != nil {
			return nil, err
		}
	}
	return s.RiskView(ctx, tx, actor, el.ID)
}

// Tipi di progetto e richiesta (moduli projects e demand): il rischio li riguarda come un'applicazione.
const (
	projectType = "project"
	requestType = "business_request"
	// workPackageType: la parte del progetto; chi la segue vi collega i rischi della sua area.
	workPackageType = "work_package"
)

// LinkRisk collega il rischio a un'applicazione, un asset, un fornitore, un progetto o una richiesta (risk_of), oppure a
// un controllo (mitigates, dal controllo al rischio). Oltre a chi gestisce i rischi, il project manager collega i
// rischi ai progetti di cui è project manager.
func (s *Service) LinkRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, riskID, target string) error {
	if !actor.Has(PermAdmin) {
		t, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(target))
		if err != nil {
			return err
		}
		if ok, err := managesProject(ctx, tx, actor, t); err != nil || !ok {
			return errors.Join(err, engine.ErrForbidden)
		}
	}
	return s.linkRisk(ctx, tx, actor, riskID, target, false)
}

// linkRisk collega il rischio (permesso già controllato). Chi segnala (reported) collega solo
// ciò che è esposto: applicazioni, asset, fornitori, progetti e richieste, non i controlli che lo mitigano.
func (s *Service) linkRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, riskID, target string, reported bool) error {
	t, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(target))
	if errors.Is(err, engine.ErrNotFound) {
		return engine.NotFound("target", "element", "elemento %q inesistente", target)
	}
	if err != nil {
		return err
	}
	switch t.TypeKey {
	case AppType, AssetType, ProviderType, projectType, requestType, workPackageType:
		_, err = relate(ctx, tx, actor, RelRiskOf, riskID, t.ID)
	case ControlType:
		if reported {
			return engine.InvalidCode("validation.risk.report_controls", "target", "i controlli che mitigano il rischio li collega il risk manager")
		}
		_, err = relate(ctx, tx, actor, RelMitigates, t.ID, riskID)
	default:
		return engine.InvalidParams("validation.risk.link_target_kind", "target", map[string]any{"kind": t.TypeName}, "un rischio si collega ad applicazioni, asset, fornitori ICT, progetti, richieste o controlli (non a %s)", t.TypeName)
	}
	return err
}

// managesProject: l'elemento è un progetto e l'attore ne è il project manager.
func managesProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	switch el.TypeKey {
	case projectType:
		// Chi pianifica il progetto: i ruoli con quella capacità, non un nome fisso.
		return engine.HasRoleWith(ctx, tx, el.ID, actor.MemberID, engine.CapPlans)
	case workPackageType:
		// Chi segue la parte, oppure chi pianifica il suo progetto.
		if ok, err := engine.HasRoleWith(ctx, tx, el.ID, actor.MemberID, engine.CapPlansPart); err != nil || ok {
			return ok, err
		}
		projectID, err := risksql.New(tx).WorkPackageProject(ctx, el.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return engine.HasRoleWith(ctx, tx, projectID, actor.MemberID, engine.CapPlans)
	}
	return false, nil
}

// CanLinkToProject dice se l'attore può collegare rischi al progetto: chi gestisce i rischi o il suo project manager.
func CanLinkToProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, project *engine.Element) (bool, error) {
	if ok, err := typeExists(ctx, tx, RiskType); err != nil || !ok {
		return false, err
	}
	if actor.Has(PermAdmin) {
		return true, nil
	}
	return managesProject(ctx, tx, actor, project)
}

// managesAnyProject: l'attore è project manager di almeno un progetto.
func managesAnyProject(ctx context.Context, tx pgx.Tx, actor engine.Actor) (bool, error) {
	if actor.MemberID == "" {
		return false, nil
	}
	plans, err := engine.RolesWith(ctx, tx, engine.CapPlans)
	if err != nil {
		return false, err
	}
	part, err := engine.RolesWith(ctx, tx, engine.CapPlansPart)
	if err != nil {
		return false, err
	}
	return risksql.New(tx).ManagesAnyProject(ctx, risksql.ManagesAnyProjectParams{Member: actor.MemberID, ProjectType: projectType,
		WorkPackageType: workPackageType, Plans: plans, Part: part})
}

// riskForLink trova il rischio da collegare o da scollegare. Chi lo può leggere lo risolve come sempre. Il
// project manager collega ai suoi progetti i rischi che trova per titolo (LinkableRisks) anche senza leggere
// il registro: per lui il rischio si risolve lo stesso, ma readable è falso e della scheda non torna nulla.
func (s *Service) riskForLink(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (el *engine.Element, readable bool, err error) {
	el, err = s.resolveTyped(ctx, tx, actor, ref, RiskType)
	if err == nil {
		return el, true, nil
	}
	if !errors.Is(err, engine.ErrNotFound) || seesAll(actor, RiskType) {
		return nil, false, err
	}
	if ok, e := managesAnyProject(ctx, tx, actor); e != nil || !ok {
		return nil, false, errors.Join(e, err)
	}
	el, err = s.resolveTyped(ctx, tx, reader(actor.MemberID), ref, RiskType)
	return el, false, err
}

// linkedView è ciò che torna dopo un collegamento o dopo averlo tolto: la scheda del rischio a chi lo legge, solo
// la chiave agli altri. Si guarda a cose fatte: il project manager legge i rischi collegati ai suoi progetti,
// quindi collegandone uno lo legge e togliendo il collegamento smette.
func (s *Service) linkedView(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, _ bool) (*RiskView, error) {
	readable, err := s.eng.CanRead(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if !readable {
		return &RiskView{Key: el.Key, Targets: []Ref{}, Controls: []Ref{}, Incidents: []Ref{}, Can: map[string]bool{}}, nil
	}
	return s.RiskView(ctx, tx, actor, el.ID)
}

// LinkableRisks cerca per chiave o titolo i rischi aperti da collegare a un progetto: solo chiave e titolo,
// non il registro. Per chi legge i rischi e per chi è project manager di almeno un progetto.
func (s *Service) LinkableRisks(ctx context.Context, tx pgx.Tx, actor engine.Actor, q string, limit int, ids []string) ([]Ref, error) {
	if !seesAll(actor, RiskType) {
		if ok, err := managesAnyProject(ctx, tx, actor); err != nil || !ok {
			return nil, errors.Join(err, engine.ErrForbidden)
		}
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := risksql.New(tx).LinkableRisks(ctx, risksql.LinkableRisksParams{Search: strings.TrimSpace(q), MaxRows: int32(limit), Ids: ids})
	if err != nil {
		return nil, err
	}
	found := make([]Ref, len(rows))
	for i, r := range rows {
		found[i] = Ref{ID: r.ID, Key: r.Key, Title: r.Title}
	}
	// Gli spazi riservati valgono anche qui: resta fuori ciò che l'attore non vedrebbe nemmeno in breve.
	out := found[:0]
	for _, r := range found {
		ok, err := s.eng.CanRead(ctx, tx, actor.Brief(), r.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, r)
		}
	}
	return out, nil
}

// UnlinkRiskRef è UnlinkRisk che restituisce la vista del rischio (solo la chiave a chi non lo legge).
func (s *Service) UnlinkRiskRef(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, target string) (*RiskView, error) {
	el, readable, err := s.riskForLink(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if err := s.UnlinkRisk(ctx, tx, actor, el.ID, target); err != nil {
		return nil, err
	}
	return s.linkedView(ctx, tx, actor, el, readable)
}

// UnlinkRisk toglie il collegamento: chi gestisce i rischi li toglie tutti, il project manager solo quelli che ha
// messo lui sui suoi progetti.
func (s *Service) UnlinkRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, target string) error {
	el, _, err := s.riskForLink(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	t, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(target))
	if err != nil {
		return err
	}
	if !actor.Has(PermAdmin) {
		if ok, err := managesProject(ctx, tx, actor, t); err != nil || !ok {
			return errors.Join(err, engine.ErrForbidden)
		}
		own, err := risksql.New(tx).OwnRelationExists(ctx, risksql.OwnRelationExistsParams{RelKey: RelRiskOf, SourceID: el.ID, TargetID: t.ID,
			CreatedBy: optionalTrim(actor.MemberID)})
		if err != nil {
			return err
		}
		if !own {
			return engine.ErrForbidden
		}
	}
	if t.TypeKey == ControlType {
		return unrelate(ctx, tx, actor, RelMitigates, t.ID, el.ID)
	}
	return unrelate(ctx, tx, actor, RelRiskOf, el.ID, t.ID)
}

// LinkRiskRef è LinkRisk con il riferimento del rischio.
func (s *Service) LinkRiskRef(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, target string) (*RiskView, error) {
	el, readable, err := s.riskForLink(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if err := s.LinkRisk(ctx, tx, actor, el.ID, target); err != nil {
		return nil, err
	}
	return s.linkedView(ctx, tx, actor, el, readable)
}

// RiskView è la vista del rischio.
type RiskView struct {
	Route         *approval.Route `json:"route,omitempty"`
	Element       *engine.Element `json:"element"`
	Key           string          `json:"key"`
	Matrix        *Matrix         `json:"matrix"`
	Category      string          `json:"category"`
	Inherent      *Score          `json:"inherent"`
	Residual      *Score          `json:"residual"`
	Treatment     *string         `json:"treatment"`
	TreatmentName string          `json:"treatment_name"`
	TreatmentPlan string          `json:"treatment_plan"`
	TreatmentDue  *string         `json:"treatment_due"`
	ReviewDue     *string         `json:"review_due"`
	Acceptance    string          `json:"acceptance"`
	AcceptanceNm  string          `json:"acceptance_name"`
	AcceptedAt    *time.Time      `json:"accepted_at"`
	AcceptedUntil *string         `json:"accepted_until"`
	OwnerID       *string         `json:"owner_id"`
	Owner         *string         `json:"owner"`
	Targets       []Ref           `json:"targets"`
	Controls      []Ref           `json:"controls"`
	Incidents     []Ref           `json:"incidents"`
	Can           map[string]bool `json:"can"`
}

func (s *Service) viewOf(ctx context.Context, tx pgx.Tx, r *riskRow, m *Matrix) (*RiskView, error) {
	v := &RiskView{Key: r.Key, Matrix: m, Category: r.Category, Inherent: scoreOf(m, r.IL, r.II), Residual: scoreOf(m, r.RL, r.RI),
		Treatment: r.Treatment, TreatmentPlan: r.Plan, TreatmentDue: dateStr(r.TreatmentDue), ReviewDue: dateStr(r.ReviewDue),
		Acceptance: r.Acceptance, AcceptanceNm: acceptanceNames[r.Acceptance], AcceptedAt: r.AcceptedAt, AcceptedUntil: dateStr(r.AcceptedUntil)}
	if r.Treatment != nil {
		v.TreatmentName = treatments[*r.Treatment]
	}
	var err error
	if v.OwnerID, v.Owner, err = holderName(ctx, tx, r.ID, RoleRiskOwner); err != nil {
		return nil, err
	}
	return v, nil
}

// RiskView restituisce il rischio con valutazioni, collegamenti e permessi.
func (s *Service) RiskView(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*RiskView, error) {
	el, err := s.resolveTyped(ctx, tx, actor, ref, RiskType)
	if err != nil {
		return nil, err
	}
	r, err := loadRisk(ctx, tx, el.ID, false)
	if err != nil {
		return nil, err
	}
	m, err := matrixByID(ctx, tx, r.MatrixID)
	if err != nil {
		return nil, err
	}
	v, err := s.viewOf(ctx, tx, r, m)
	if err != nil {
		return nil, err
	}
	v.Element = el
	if s.ap != nil && v.Residual != nil && r.Acceptance != "pending" {
		v.Route, err = s.ap.PreviewRisk(ctx, tx, actor, el, PolicyAcceptance, v.Residual.Score)
		if err != nil {
			return nil, err
		}
	}
	if v.Targets, err = targetsOf(ctx, tx, RelRiskOf, el.ID, true); err != nil {
		return nil, err
	}
	if v.Controls, err = targetsOf(ctx, tx, RelMitigates, el.ID, false); err != nil {
		return nil, err
	}
	if v.Incidents, err = targetsOf(ctx, tx, RelMaterializes, el.ID, false); err != nil {
		return nil, err
	}
	owner, err := canEditRisk(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	v.Can = map[string]bool{"edit": actor.Has(PermAdmin), "treat": owner && r.Acceptance != "pending",
		"request_acceptance": owner && r.Acceptance != "pending" && r.Treatment != nil && *r.Treatment == "accept" && v.Residual != nil}
	return v, nil
}

func (s *Service) riskFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	r, err := loadRisk(ctx, tx, el.ID, false)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	m, err := matrixByID(ctx, tx, r.MatrixID)
	if err != nil {
		return err
	}
	if sc := scoreOf(m, r.IL, r.II); sc != nil {
		f.Set("inherent_score", sc.Score)
		f.Set("inherent_level", sc.Band, sc.BandName)
	}
	if sc := scoreOf(m, r.RL, r.RI); sc != nil {
		f.Set("residual_score", sc.Score)
		f.Set("residual_level", sc.Band, sc.BandName)
		f.Set("over_threshold", sc.Over)
	} else {
		f.Set("over_threshold", false)
	}
	if r.Treatment != nil {
		f.Set("treatment", *r.Treatment, treatments[*r.Treatment])
	}
	if r.Plan != "" {
		f.Set("treatment_plan", true)
	}
	f.Set("treatment_due", r.TreatmentDue)
	f.Set("review", r.ReviewDue)
	if r.Category != "" {
		f.Set("category", r.Category)
	}
	f.Set("acceptance", r.Acceptance, acceptanceNames[r.Acceptance])
	var apps, providers []any
	counts, err := risksql.New(tx).RiskLinkCounts(ctx, risksql.RiskLinkCountsParams{ElementID: el.ID, MitigatesKey: RelMitigates,
		MaterializesKey: RelMaterializes, RiskOfKey: RelRiskOf})
	if err != nil {
		return err
	}
	targets, err := targetsOf(ctx, tx, RelRiskOf, el.ID, true)
	if err != nil {
		return err
	}
	for _, t := range targets {
		switch t.Type {
		case AppType:
			apps = append(apps, t.Title, t.Key)
		case ProviderType:
			providers = append(providers, t.Title, t.Key)
		}
	}
	f.Set("controls", int(counts.Controls))
	f.Set("incidents", int(counts.Incidents))
	f.Set("critical_function", counts.Critical)
	f.Set("applications", apps...)
	f.Set("suppliers", providers...)
	return nil
}

// ---------------------------------------------------------------------------
// Accettazione con approvazione

// RequestAcceptance chiede l'accettazione del residuo fino a una data: imposta il trattamento
// «accettare» e porta il rischio nella fase dell'azione risk_acceptance submitted.
func (s *Service) RequestAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, until, comment string) (*RiskView, error) {
	el, err := s.resolveTyped(ctx, tx, actor, ref, RiskType)
	if err != nil {
		return nil, err
	}
	ok, err := canEditRisk(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	u, err := parseDate("until", until)
	if err != nil {
		return nil, err
	}
	if u == nil || !u.After(s.today()) {
		return nil, engine.Required("until", "indica fino a quando vale l'accettazione (una data futura)")
	}
	if u.After(s.today().AddDate(3, 0, 0)) {
		return nil, engine.InvalidCode("validation.risk.acceptance_max_3y", "until", "un'accettazione dura al massimo tre anni")
	}
	if err := risksql.New(tx).RequestRiskAcceptance(ctx, risksql.RequestRiskAcceptanceParams{ElementID: el.ID, AcceptedUntil: u}); err != nil {
		return nil, err
	}
	phase, err := s.phaseFor(ctx, tx, el, ActionAcceptance, "submitted")
	if err != nil {
		return nil, err
	}
	if phase == "" {
		return nil, engine.InvalidCode("validation.risk.process_no_acceptance_stage", "process", "il processo dei rischi non ha una fase con l'azione risk_acceptance submitted")
	}
	if _, err := s.eng.Transition(ctx, tx, actor, el.ID, phase, comment, engine.TransitionOpts{}); err != nil {
		return nil, err
	}
	return s.RiskView(ctx, tx, actor, el.ID)
}

func (s *Service) actionAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != RiskType {
		return "risk_acceptance vale solo sui rischi", nil
	}
	r, err := loadRisk(ctx, tx, el.ID, true)
	if errors.Is(err, engine.ErrNotFound) {
		return "", engine.ErrNoEffect
	}
	if err != nil {
		return "", err
	}
	m, err := matrixByID(ctx, tx, r.MatrixID)
	if err != nil {
		return "", err
	}
	switch a.Ref {
	case "submitted":
		return s.acceptanceSubmitted(ctx, tx, actor, el, m, r)
	case "accepted":
		return s.acceptanceAccepted(ctx, tx, actor, el, r)
	case "reopened":
		return s.acceptanceReopened(ctx, tx, actor, el, r)
	}
	return "stadio " + a.Ref + " non ammesso", nil
}

// closeAcceptance applica l'esito dell'approvazione con un passaggio di sistema: accettato,
// oppure (respinta o rinviata) di nuovo da valutare.
func (s *Service) closeAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	id, err := risksql.New(tx).ApprovalRequestElement(ctx, requestID)
	if err != nil {
		return err
	}
	stage := map[string]string{"approved": "accepted", "approved_with_conditions": "accepted", "rejected": "reopened", "deferred": "reopened"}[outcome]
	if stage == "" {
		return nil
	}
	el, err := s.eng.Get(ctx, tx, reader(actor.MemberID), id)
	if err != nil {
		return err
	}
	phase, err := s.phaseFor(ctx, tx, el, ActionAcceptance, stage)
	if err != nil {
		return err
	}
	if phase == "" {
		return engine.InvalidParams("validation.risk.process_no_stage", "process", map[string]any{"stage": stage}, "il processo dei rischi non ha una fase per lo stadio %s", stage)
	}
	sys := engine.Actor{AccountID: actor.AccountID, MemberID: actor.MemberID, IP: actor.IP, Permissions: []string{rbac.ElementRead}}
	_, err = s.eng.Transition(ctx, tx, sys, id, phase, comment, engine.TransitionOpts{System: true})
	return err
}

// notifyRisk avvisa il titolare e il comitato rischi.
func (s *Service) notifyRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string, payload any) error {
	members, groups, err := roleHolders(ctx, tx, elementID, RoleRiskOwner, RoleRiskCommittee)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRisk, ElementID: elementID, ActorID: actor.MemberID,
		Members: members, Groups: groups}, payload)
	return err
}

func roleHolders(ctx context.Context, tx pgx.Tx, elementID string, roles ...string) (members, groups []string, err error) {
	rows, err := risksql.New(tx).ElementRoleHolders(ctx, risksql.ElementRoleHoldersParams{ElementID: elementID, Roles: roles})
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		if r.MemberID != "" {
			members = append(members, r.MemberID)
		}
		if r.GroupID != "" {
			groups = append(groups, r.GroupID)
		}
	}
	return members, groups, nil
}

// ---------------------------------------------------------------------------
// Registro dei rischi

// PhaseOpen nel filtro del registro vale per tutti i rischi non chiusi né annullati.
const PhaseOpen = "open"

// RiskFilter filtra il registro.
type RiskFilter struct {
	Q         string
	Phase     string // nome della fase oppure PhaseOpen
	Band      string // chiave della fascia del residuo (o dell'inerente se il residuo manca)
	Treatment string
	Category  string
	Over      bool
	Owner     string
	Target    string // chiave o id di un'applicazione, asset o fornitore collegato
	// Linked: i rischi collegati a una scheda che l'attore legge (sintesi della richiesta, scheda
	// dell'applicazione): tutti, perché chi chiama ne mostra solo chiave, titolo, fase e livello. Non viene
	// mai dalla rotta dell'elenco.
	Linked bool
}

// RiskItem è una riga del registro.
type RiskItem struct {
	MatrixID      string   `json:"matrix_id"`
	ID            string   `json:"id"`
	Key           string   `json:"key"`
	Title         string   `json:"title"`
	Phase         string   `json:"phase"`
	PhaseCategory string   `json:"phase_category"`
	Category      string   `json:"category"`
	Inherent      *Score   `json:"inherent"`
	Residual      *Score   `json:"residual"`
	Treatment     string   `json:"treatment"`
	TreatmentName string   `json:"treatment_name"`
	TreatmentDue  *string  `json:"treatment_due"`
	ReviewDue     *string  `json:"review_due"`
	Acceptance    string   `json:"acceptance"`
	AcceptanceNm  string   `json:"acceptance_name"`
	Owner         *string  `json:"owner"`
	Targets       []string `json:"targets"`
	Controls      int      `json:"controls"`
	Overdue       bool     `json:"overdue"`
}

// RiskRegister è il registro dei rischi filtrato, con le fasi per il filtro.
type RiskRegister struct {
	Items      []RiskItem `json:"items"`
	Phases     []string   `json:"phases"`
	Categories []string   `json:"categories"`
	Matrix     *Matrix    `json:"matrix"`
	CanCreate  bool       `json:"can_create"`
	// Partial: l'attore non legge il registro (risk.read): vede solo i rischi in cui è coinvolto.
	Partial bool `json:"partial"`
}

// Risks restituisce il registro dei rischi (risk.read); chi non lo legge trova solo i rischi in cui è coinvolto.
func (s *Service) Risks(ctx context.Context, tx pgx.Tx, actor engine.Actor, f RiskFilter) (*RiskRegister, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := risksql.New(tx).RiskRegister(ctx, risksql.RiskRegisterParams{AllVisible: f.Linked || seesAll(actor, RiskType), Member: optionalTrim(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	list := make([]*riskRow, len(rows))
	for i, row := range rows {
		r := riskRow(row)
		list[i] = &r
	}
	matrices := map[string]*Matrix{}
	ms, err := s.Matrices(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		matrices[m.ID] = m
	}
	ex, err := registerExtras(ctx, tx, list)
	if err != nil {
		return nil, err
	}
	reg := &RiskRegister{Items: []RiskItem{}, Phases: []string{}, Categories: []string{}, CanCreate: actor.Has(PermAdmin), Partial: !seesAll(actor, RiskType)}
	if len(ms) > 0 {
		reg.Matrix = ms[0]
	}
	seenPhase, seenCat := map[string]bool{}, map[string]bool{}
	q := strings.ToLower(strings.TrimSpace(f.Q))
	today := s.today()
	for _, r := range list {
		m := matrices[r.MatrixID]
		if m == nil {
			continue
		}
		if !seenPhase[r.Phase] && r.Phase != "" {
			seenPhase[r.Phase] = true
			reg.Phases = append(reg.Phases, r.Phase)
		}
		if !seenCat[r.Category] && r.Category != "" {
			seenCat[r.Category] = true
			reg.Categories = append(reg.Categories, r.Category)
		}
		e := ex[r.ID]
		it, open := registerItem(r, m, e, today)
		if riskFiltered(f, q, r, it, e, open) {
			continue
		}
		reg.Items = append(reg.Items, it)
	}
	return reg, nil
}

// registerExtra raccoglie per ogni rischio i collegamenti, i controlli e il titolare mostrati nel registro.
type registerExtra struct {
	targets  []string
	targetID []string
	controls int
	owner    *string
	ownerID  *string
}

// registerExtras legge collegamenti, controlli e titolari di tutti i rischi con tre query.
func registerExtras(ctx context.Context, tx pgx.Tx, list []*riskRow) (map[string]*registerExtra, error) {
	q := risksql.New(tx)
	ex := make(map[string]*registerExtra, len(list))
	for _, r := range list {
		ex[r.ID] = &registerExtra{targets: []string{}}
	}
	targets, err := q.RiskTargets(ctx, RelRiskOf)
	if err != nil {
		return nil, err
	}
	for _, t := range targets {
		if e := ex[t.RiskID]; e != nil {
			e.targets = append(e.targets, t.Title)
			e.targetID = append(e.targetID, t.ID, t.Key)
		}
	}
	controls, err := q.ControlCounts(ctx, RelMitigates)
	if err != nil {
		return nil, err
	}
	for _, c := range controls {
		if e := ex[c.RiskID]; e != nil {
			e.controls = int(c.Count)
		}
	}
	owners, err := q.RiskOwners(ctx, RoleRiskOwner)
	if err != nil {
		return nil, err
	}
	for _, o := range owners {
		if e := ex[o.RiskID]; e != nil && e.owner == nil {
			e.owner, e.ownerID = o.Name, o.MemberID
		}
	}
	return ex, nil
}

func containsFold(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, strings.TrimSpace(v)) {
			return true
		}
	}
	return false
}

// WriteRisksCSV scrive il registro in CSV (separatore punto e virgola, come gli altri export).
func (reg *RiskRegister) WriteCSV(w io.Writer) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write([]string{"Chiave", "Titolo", "Fase", "Categoria", "Probabilità inerente", "Impatto inerente", "Punteggio inerente", "Livello inerente",
		"Probabilità residua", "Impatto residuo", "Punteggio residuo", "Livello residuo", "Oltre la soglia", "Trattamento", "Scadenza trattamento",
		"Revisione", "Accettazione", "Titolare", "Collegato a", "Controlli", "Base della soglia"})
	num := func(sc *Score, f func(*Score) string) string {
		if sc == nil {
			return ""
		}
		return f(sc)
	}
	for _, it := range reg.Items {
		over := "no"
		score, basis := it.currentScore()
		if score == nil {
			over = ""
		} else if score.Over {
			over = "sì"
		}
		_ = cw.Write([]string{it.Key, it.Title, it.Phase, it.Category,
			num(it.Inherent, func(s *Score) string { return strconv.Itoa(s.Likelihood) }), num(it.Inherent, func(s *Score) string { return strconv.Itoa(s.Impact) }),
			num(it.Inherent, func(s *Score) string { return strconv.Itoa(s.Score) }), num(it.Inherent, func(s *Score) string { return s.BandName }),
			num(it.Residual, func(s *Score) string { return strconv.Itoa(s.Likelihood) }), num(it.Residual, func(s *Score) string { return strconv.Itoa(s.Impact) }),
			num(it.Residual, func(s *Score) string { return strconv.Itoa(s.Score) }), num(it.Residual, func(s *Score) string { return s.BandName }),
			over, it.TreatmentName, sqlval.Deref(it.TreatmentDue), sqlval.Deref(it.ReviewDue), it.AcceptanceNm, sqlval.Deref(it.Owner), strings.Join(it.Targets, ", "), strconv.Itoa(it.Controls), basis})
	}
	cw.Flush()
	return cw.Error()
}

// ---------------------------------------------------------------------------
// Heatmap

// Cell è una cella della heatmap con i rischi che vi cadono.
type Cell struct {
	Likelihood int      `json:"likelihood"`
	Impact     int      `json:"impact"`
	Score      int      `json:"score"`
	Band       string   `json:"band"`
	Tone       string   `json:"tone"`
	Count      int      `json:"count"`
	Keys       []string `json:"keys"`
}

// Heatmap è la matrice con i conteggi del rischio inerente e residuo dei rischi aperti.
type Heatmap struct {
	Matrix   *Matrix `json:"matrix"`
	Inherent []Cell  `json:"inherent"`
	Residual []Cell  `json:"residual"`
}

// HeatmapOf calcola la heatmap della matrice predefinita sui rischi aperti.
func (s *Service) HeatmapOf(ctx context.Context, tx pgx.Tx, m *Matrix) (*Heatmap, error) {
	h := &Heatmap{Matrix: m}
	cells := func() []Cell {
		out := make([]Cell, 0, m.MaxScore())
		for l := 1; l <= len(m.Likelihood); l++ {
			for i := 1; i <= len(m.Impact); i++ {
				c := Cell{Likelihood: l, Impact: i, Score: l * i, Keys: []string{}}
				if b := m.Band(c.Score); b != nil {
					c.Band, c.Tone = b.Key, b.Tone
				}
				out = append(out, c)
			}
		}
		return out
	}
	h.Inherent, h.Residual = cells(), cells()
	rows, err := risksql.New(tx).HeatmapRisks(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	var key string
	add := func(list []Cell, l, i *int16) {
		if l == nil || i == nil {
			return
		}
		idx := (int(*l)-1)*len(m.Impact) + int(*i) - 1
		if idx >= 0 && idx < len(list) {
			list[idx].Count++
			if len(list[idx].Keys) < 20 {
				list[idx].Keys = append(list[idx].Keys, key)
			}
		}
	}
	for _, r := range rows {
		key = r.Key
		add(h.Inherent, r.IL, r.II)
		add(h.Residual, r.RL, r.RI)
	}
	return h, nil
}

// phaseFor trova la fase del processo dell'elemento in cui una regola esegue l'azione
// indicata con quel riferimento (le fasi restano configurabili).
func (s *Service) phaseFor(ctx context.Context, tx pgx.Tx, el *engine.Element, kind, ref string) (string, error) {
	if el.ProcessVersionID == nil {
		return "", nil
	}
	raw, err := risksql.New(tx).ProcessDefinition(ctx, *el.ProcessVersionID)
	if err != nil {
		return "", err
	}
	w, err := engine.DecodeDefinition(raw)
	if err != nil {
		return "", err
	}
	for _, r := range w.Rules {
		ph, ok := strings.CutPrefix(r.On, "enter:")
		if !ok || r.When != "" {
			continue
		}
		for _, a := range r.Actions {
			if a.Kind == kind && a.Ref == ref {
				return ph, nil
			}
		}
	}
	return "", nil
}

// currentScore usa l'inerente solo finché non è disponibile il residuo.
// La matrice dei residui continua a mostrare esclusivamente misure effettive.
func (it RiskItem) currentScore() (*Score, string) {
	if it.Residual != nil {
		return it.Residual, "residuo"
	}
	if it.Inherent != nil {
		return it.Inherent, "inerente"
	}
	return nil, "da valutare"
}

// setsManagerFields dice se l'input compila campi riservati al risk manager (titolare, residuo, trattamento).
func setsManagerFields(in RiskInput) bool {
	return sqlval.Deref(in.OwnerID) != "" || in.ResidualLikelihood != nil || in.ResidualImpact != nil || in.Treatment != nil ||
		in.TreatmentPlan != nil || in.TreatmentDue != nil || in.ReviewDue != nil
}

// scoresToWrite applica le valutazioni indicate sopra quelle correnti e rifiuta un residuo oltre l'inerente.
func scoresToWrite(m *Matrix, cur *riskRow, in RiskInput, changes *riskChanges) (il, ii, rl, ri *int16, err error) {
	il, ii, rl, ri = cur.IL, cur.II, cur.RL, cur.RI
	if in.InherentLikelihood != nil || in.InherentImpact != nil {
		if il, ii, err = pair("inherent", m, in.InherentLikelihood, in.InherentImpact); err != nil {
			return nil, nil, nil, nil, err
		}
		changes.Inherent = true
	}
	if in.ResidualLikelihood != nil || in.ResidualImpact != nil {
		if rl, ri, err = pair("residual", m, in.ResidualLikelihood, in.ResidualImpact); err != nil {
			return nil, nil, nil, nil, err
		}
		changes.Residual = true
	}
	// Il residuo non supera l'inerente: la valutazione si fa dopo i controlli, non prima.
	if il != nil && rl != nil && int(*rl)*int(*ri) > int(*il)*int(*ii) {
		return nil, nil, nil, nil, engine.InvalidCode("validation.risk.residual_over_inherent", "residual", "il rischio residuo non può superare quello inerente")
	}
	return il, ii, rl, ri, nil
}

// treatmentToWrite ricava il trattamento da scrivere, validando quello indicato.
func treatmentToWrite(cur *riskRow, in RiskInput, changes *riskChanges) (*string, error) {
	treatment := cur.Treatment
	if in.Treatment != nil {
		t, ok := normTreatment(*in.Treatment)
		if !ok {
			return nil, engine.InvalidValue("treatment", "trattamento non ammesso (mitigare, accettare, trasferire, evitare)")
		}
		if t == "" {
			treatment = nil
		} else {
			treatment = &t
		}
		changes.Treatment = &t
	}
	return treatment, nil
}

// textsToWrite ricava categoria e piano di trattamento da scrivere, con i limiti di lunghezza.
func textsToWrite(cur *riskRow, in RiskInput, changes *riskChanges) (string, string, error) {
	category, plan := cur.Category, cur.Plan
	if in.Category != nil {
		category = strings.TrimSpace(*in.Category)
		if len(category) > 120 {
			return "", "", engine.TooLong("category", 120, "categoria troppo lunga (massimo 120 caratteri)")
		}
		changes.Category = true
	}
	if in.TreatmentPlan != nil {
		plan = strings.TrimSpace(*in.TreatmentPlan)
		if len(plan) > 10000 {
			return "", "", engine.InvalidCode("validation.risk.plan_too_long", "treatment_plan", "piano troppo lungo")
		}
		changes.TreatmentPlan = true
	}
	return category, plan, nil
}

// duesToWrite ricava le scadenze di trattamento e di revisione da scrivere.
func duesToWrite(cur *riskRow, in RiskInput, changes *riskChanges) (tdue, rdue *time.Time, err error) {
	tdue, rdue = cur.TreatmentDue, cur.ReviewDue
	if in.TreatmentDue != nil {
		if tdue, err = parseDate("treatment_due", *in.TreatmentDue); err != nil {
			return nil, nil, err
		}
		changes.TreatmentDue = true
	}
	if in.ReviewDue != nil {
		if rdue, err = parseDate("review_due", *in.ReviewDue); err != nil {
			return nil, nil, err
		}
		changes.ReviewDue = true
	}
	return tdue, rdue, nil
}

// touchesAdminFields dice se l'input cambia campi che solo risk.admin può modificare.
func touchesAdminFields(in RiskInput) bool {
	return in.Title != nil || in.Description != nil || in.Category != nil || in.Matrix != nil || in.OwnerID != nil ||
		in.InherentImpact != nil || in.InherentLikelihood != nil
}

// switchRiskMatrix passa il rischio alla matrice indicata (azzerando la valutazione) e restituisce quella in uso.
func switchRiskMatrix(ctx context.Context, tx pgx.Tx, id string, m *Matrix, in RiskInput) (*Matrix, error) {
	if in.Matrix != nil {
		nm, err := matrixFor(ctx, tx, *in.Matrix)
		if err != nil {
			return nil, err
		}
		if nm.ID != m.ID {
			// Cambiando matrice la valutazione va rifatta sui nuovi livelli.
			if err := risksql.New(tx).ResetRiskMatrix(ctx, risksql.ResetRiskMatrixParams{ElementID: id, MatrixID: nm.ID}); err != nil {
				return nil, err
			}
			m = nm
		}
	}
	return m, nil
}

// acceptanceSubmitted apre la richiesta di approvazione dell'accettazione e segna il rischio in attesa.
func (s *Service) acceptanceSubmitted(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, m *Matrix, r *riskRow) (string, error) {
	res := scoreOf(m, r.RL, r.RI)
	if res == nil {
		return "", engine.InvalidCode("validation.risk.residual_first", "residual", "valuta il rischio residuo prima di chiederne l'accettazione")
	}
	if r.AcceptedUntil == nil || !r.AcceptedUntil.After(s.today()) {
		// Passaggio fatto dal processo senza la data: un anno, poi si rivaluta.
		d := s.today().AddDate(1, 0, 0)
		r.AcceptedUntil = &d
	}
	if s.ap == nil {
		return "", engine.InvalidCode("validation.approval.engine_unavailable", "approval", "motore delle approvazioni non disponibile")
	}
	score := res.Score
	reqID, err := s.ap.OpenSubjectWith(ctx, tx, actor, el, SubjectAcceptance, PolicyAcceptance, "Accettazione del rischio", approval.Facts{Risk: &score})
	if err != nil {
		return "", err
	}
	if reqID == "" {
		return "", engine.InvalidCode("validation.risk.no_acceptance_policy", "approval", "nessuna politica di accettazione attiva: configurala in Rischi e incidenti → Configurazione")
	}
	if err := risksql.New(tx).MarkAcceptancePending(ctx, risksql.MarkAcceptancePendingParams{ElementID: el.ID, ApprovalRequestID: &reqID,
		AcceptedUntil: r.AcceptedUntil}); err != nil {
		return "", err
	}
	if err := auditedValue(ctx, tx, actor, "risk.acceptance_requested", RiskType, el.ID, acceptanceRequested{Score: score, Until: r.AcceptedUntil.Format(time.DateOnly)}); err != nil {
		return "", err
	}
	return fmt.Sprintf("residuo %d (%s), fino al %s", score, res.BandName, r.AcceptedUntil.Format(time.DateOnly)), nil
}

// acceptanceAccepted registra l'accettazione approvata e avvisa chi segue il rischio.
func (s *Service) acceptanceAccepted(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, r *riskRow) (string, error) {
	if err := risksql.New(tx).MarkRiskAccepted(ctx, el.ID); err != nil {
		return "", err
	}
	until := ""
	if r.AcceptedUntil != nil {
		until = r.AcceptedUntil.Format(time.DateOnly)
	}
	if err := s.notifyRisk(ctx, tx, actor, el.ID, riskNotice{Event: "risk_accepted", Until: &until}); err != nil {
		return "", err
	}
	if err := auditedValue(ctx, tx, actor, "risk.accepted", RiskType, el.ID, riskAccepted{Until: until}); err != nil {
		return "", err
	}
	return "accettato fino al " + until, nil
}

// acceptanceReopened riporta l'accettazione allo stadio che le spetta (respinta, scaduta o nessuna).
func (s *Service) acceptanceReopened(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, r *riskRow) (string, error) {
	next := ""
	switch r.Acceptance {
	case "pending":
		next = "rejected"
	case "accepted":
		next = "none"
		if r.AcceptedUntil != nil && !r.AcceptedUntil.After(s.today()) {
			next = "expired"
		}
	default:
		return "", engine.ErrNoEffect
	}
	if err := risksql.New(tx).SetAcceptanceStage(ctx, risksql.SetAcceptanceStageParams{ElementID: el.ID, AcceptanceStage: next}); err != nil {
		return "", err
	}
	if next == "rejected" {
		if err := s.notifyRisk(ctx, tx, actor, el.ID, riskNotice{Event: "risk_rejected"}); err != nil {
			return "", err
		}
	}
	if err := audited(ctx, tx, actor, "risk.acceptance_"+next, RiskType, el.ID, nil); err != nil {
		return "", err
	}
	return "accettazione: " + acceptanceNames[next], nil
}

// registerItem compone la riga del registro di un rischio e dice se è ancora aperto.
func registerItem(r *riskRow, m *Matrix, e *registerExtra, today time.Time) (RiskItem, bool) {
	it := RiskItem{MatrixID: r.MatrixID, ID: r.ID, Key: r.Key, Title: r.Title, Phase: r.Phase, PhaseCategory: r.PhaseCat, Category: r.Category,
		Inherent: scoreOf(m, r.IL, r.II), Residual: scoreOf(m, r.RL, r.RI), TreatmentDue: dateStr(r.TreatmentDue), ReviewDue: dateStr(r.ReviewDue),
		Acceptance: r.Acceptance, AcceptanceNm: acceptanceNames[r.Acceptance], Owner: e.owner, Targets: e.targets, Controls: e.controls}
	if r.Treatment != nil {
		it.Treatment, it.TreatmentName = *r.Treatment, treatments[*r.Treatment]
	}
	open := r.PhaseCat != "done" && r.PhaseCat != "cancelled"
	it.Overdue = open && ((r.TreatmentDue != nil && r.TreatmentDue.Before(today) && r.PhaseCat == "in_progress" && strings.EqualFold(r.Phase, "In trattamento")) ||
		(r.ReviewDue != nil && r.ReviewDue.Before(today)))
	return it, open
}

// riskFiltered applica i filtri del registro: true se la riga va esclusa.
func riskFiltered(f RiskFilter, q string, r *riskRow, it RiskItem, e *registerExtra, open bool) bool {
	return riskFilteredByState(f, r, it, open) || riskFilteredByLink(f, q, r, e)
}

// riskFilteredByState applica i filtri su fase, fascia, trattamento, categoria e soglia.
func riskFilteredByState(f RiskFilter, r *riskRow, it RiskItem, open bool) bool {
	current, _ := it.currentScore()
	switch {
	case f.Phase == PhaseOpen && !open:
		return true
	case f.Phase != "" && f.Phase != PhaseOpen && !strings.EqualFold(f.Phase, r.Phase):
		return true
	case f.Band != "" && (current == nil || current.Band != f.Band):
		return true
	case f.Treatment != "" && (r.Treatment == nil || (*r.Treatment != f.Treatment && treatments[*r.Treatment] != f.Treatment)):
		return true
	case f.Category != "" && !strings.EqualFold(f.Category, r.Category):
		return true
	case f.Over && (current == nil || !current.Over || !open):
		return true
	}
	return false
}

// riskFilteredByLink applica i filtri su titolare, collegamenti e testo libero.
func riskFilteredByLink(f RiskFilter, q string, r *riskRow, e *registerExtra) bool {
	switch {
	case f.Owner != "" && (e.ownerID == nil || *e.ownerID != f.Owner):
		return true
	case f.Target != "" && !containsFold(e.targetID, f.Target):
		return true
	case q != "" && !strings.Contains(strings.ToLower(r.Title+" "+r.Key+" "+r.Category+" "+strings.Join(e.targets, " ")), q):
		return true
	}
	return false
}
