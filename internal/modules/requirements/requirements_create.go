package requirements

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// FromReview crea i requisiti dalle prescrizioni accettate di una valutazione conclusa che
// non li hanno ancora, dai requisiti proposti dalle regole del questionario e dalle voci del
// catalogo che le risposte accendono. È idempotente. Restituisce le chiavi create.
//
// Una valutazione di richiesta o di impatto mette i requisiti sulla richiesta (o sull'impatto). Una
// di progetto o di work package li mette sul progetto, con le celle della matrice sul work package
// (sul progetto: una cella per ogni work package).
func (s *Service) FromReview(ctx context.Context, tx pgx.Tx, actor engine.Actor, reviewID string) ([]string, error) {
	q := reqsql.New(tx)
	scope, err := q.ReviewScope(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	teamID, reviewKey := scope.TeamID, scope.Ref
	polarity, err := q.ReviewPolarity(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	if polarity == "negative" {
		return nil, nil
	}
	sub, found, err := s.reviewSubject(ctx, tx, reader(actor.MemberID), scope.RequestID, scope.ImpactID, scope.ProjectID, scope.WorkPackageID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	list, err := q.AcceptedPrescriptions(ctx, reqsql.AcceptedPrescriptionsParams{ReviewID: reviewID, Polarity: polarity})
	if err != nil {
		return nil, err
	}
	props, err := q.ReviewRequirementProposals(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	lits, err := q.ReviewCatalogProposals(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, p := range list {
		in := NewRequirement{Title: titleOf(p.Text), Text: p.Text, Category: p.Category, Origin: "prescription",
			ReviewID: reviewID, PrescriptionID: p.ID, Method: "manual", VerifierTeamID: teamID, VerifierArea: scope.Area,
			Criterion: "Verifica del team che ha prescritto il requisito (" + reviewKey + ")."}
		el, err := s.create(ctx, tx, actor, sub, in)
		if err != nil {
			return nil, err
		}
		if el != nil {
			keys = append(keys, el.Key)
		}
	}
	for _, p := range props {
		title := strings.TrimSpace(p.Title)
		if title == "" {
			title = titleOf(p.Text)
		}
		in := NewRequirement{Title: title, Text: p.Text, Category: p.Category, Origin: "questionnaire",
			ReviewID: reviewID, RuleKey: p.RuleKey, Method: p.Method, Check: p.CheckKey, VerifierTeamID: teamID, VerifierArea: scope.Area,
			Criterion: "Verifica del team che ha derivato il requisito dal questionario (" + reviewKey + ")."}
		el, err := s.create(ctx, tx, actor, sub, in)
		if err != nil {
			return nil, err
		}
		if el != nil {
			keys = append(keys, el.Key)
		}
	}
	// Le voci del catalogo accese dalle risposte: requisiti con origine catalogo, una volta sola anche
	// se più regole accendono la stessa voce (lo garantisce create).
	for _, l := range lits {
		created, err := s.applyCatalogTo(ctx, tx, actor, sub.target(), l.CatalogKey, l.Baselines, l.Items, reviewID)
		if err != nil {
			return nil, err
		}
		keys = append(keys, created...)
	}
	if len(keys) > 0 {
		if err := engine.AddActivity(ctx, tx, reviewID, actor.MemberID, "requirement", "created",
			requirementsCreatedActivity{Requirements: keys}, nil); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// reviewSubject trova su quale oggetto nascono i requisiti di una valutazione (progetto e work package, oppure richiesta e impatto); found è falso se non ne ha nessuno.
func (s *Service) reviewSubject(ctx context.Context, tx pgx.Tx, sys engine.Actor, requestIDp, impactID, projectID, wpID *string) (subject, bool, error) {
	var sub subject
	var err error
	switch {
	case projectID != nil:
		if sub.proj, err = s.eng.Get(ctx, tx, sys, *projectID); err != nil {
			return sub, false, err
		}
		if wpID != nil {
			if sub.wp, err = s.eng.Get(ctx, tx, sys, *wpID); err != nil {
				return sub, false, err
			}
		}
		// La richiesta d'origine (la prima confluita nel progetto), se c'è: serve a chi guarda le deroghe e i ruoli.
		if sub.req, err = s.originRequest(ctx, tx, sys, *projectID); err != nil {
			return sub, false, err
		}
	case requestIDp != nil:
		if sub.req, err = s.eng.Get(ctx, tx, sys, *requestIDp); err != nil {
			return sub, false, err
		}
		if impactID != nil {
			if sub.imp, err = s.eng.Get(ctx, tx, sys, *impactID); err != nil {
				return sub, false, err
			}
		}
	default:
		return sub, false, nil
	}
	return sub, true, nil
}

// titleOf ricava il titolo dal testo: la prima frase, al massimo 140 caratteri.
func titleOf(text string) string {
	t := strings.TrimSpace(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
	if i := strings.Index(t, ". "); i > 20 {
		t = t[:i]
	}
	r := []rune(t)
	if len(r) > 140 {
		t = strings.TrimSpace(string(r[:137])) + "…"
	}
	return strings.TrimSuffix(t, ".")
}

// ---------------------------------------------------------------------------
// Creazione del requisito

// NewRequirement è un requisito da creare.
type NewRequirement struct {
	Title, Text, Category string
	Origin                string // prescription | catalog | manual | questionnaire
	ReviewID              string
	RuleKey               string // regola del questionario (origine questionnaire)
	PrescriptionID        string
	CatalogKey            string
	CatalogVersion        int
	CatalogItemKey        string
	BaselineKey           string
	Method                string // manual | evidence
	Check                 string
	Criterion             string
	VerifierTeamID        string
	VerifierArea          string // la competenza, finché non ha un'unità
	VerifierRole          string
}

// subject è l'oggetto su cui nasce un requisito: la richiesta, oppure un suo impatto; il progetto,
// oppure un suo work package. Per il progetto req è la richiesta d'origine, se ce n'è una.
type subject struct {
	req, imp *engine.Element
	proj, wp *engine.Element
}

// target è l'elemento più specifico: il work package, l'impatto, il progetto o la richiesta.
func (sb subject) target() *engine.Element {
	switch {
	case sb.wp != nil:
		return sb.wp
	case sb.imp != nil:
		return sb.imp
	case sb.proj != nil:
		return sb.proj
	}
	return sb.req
}

// parent è l'elemento sotto cui sta il requisito: l'impatto, la richiesta, il progetto.
func (sb subject) parent() *engine.Element {
	switch {
	case sb.imp != nil:
		return sb.imp
	case sb.proj != nil:
		return sb.proj
	}
	return sb.req
}

// main è la richiesta o il progetto (l'oggetto principale, senza impatto né work package).
func (sb subject) main() *engine.Element {
	if sb.proj != nil {
		return sb.proj
	}
	return sb.req
}

// create crea il requisito sulla richiesta o sul progetto (ambito di progetto) o sull'impatto o sul
// work package (ambito di applicazione), con le celle della matrice, i ruoli e la storia. Una voce
// di catalogo già presente sullo stesso oggetto o una prescrizione già trasformata non si ripetono
// (nil, nil). Un requisito di work package sta sul progetto, con la cella sul work package; uno di
// progetto ha una cella per ogni work package del progetto.
func (s *Service) create(ctx context.Context, tx pgx.Tx, actor engine.Actor, sub subject, in NewRequirement) (*engine.Element, error) {
	scope := "project"
	if sub.imp != nil || sub.wp != nil {
		scope = "application"
	}
	target := sub.target().ID
	q := reqsql.New(tx)
	// Una sola creazione alla volta per oggetto (le regole possono scattare in parallelo).
	if err := q.LockRequirementTarget(ctx, "req/"+target); err != nil {
		return nil, err
	}
	exists, err := requirementExists(ctx, q, target, in)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, nil
	}
	el, err := s.insertRequirementRow(ctx, tx, actor, q, sub, in, scope)
	if err != nil {
		return nil, err
	}
	if err := addRequirementCells(ctx, tx, q, sub, el.ID); err != nil {
		return nil, err
	}
	subRef, mainRef := "", sub.main().ID
	if sub.imp != nil || sub.wp != nil {
		subRef = target
	}
	ownerMembers, ownerGroups, err := s.assignRequirementRoles(ctx, tx, actor, q, sub, in, el.ID, subRef, mainRef)
	if err != nil {
		return nil, err
	}
	if in.ReviewID != "" {
		if err := q.AddOriginRelation(ctx, reqsql.AddOriginRelationParams{SourceID: el.ID, TargetID: in.ReviewID,
			CreatedBy: sqlval.OptionalString(actor.MemberID), Key: RelOrigin}); err != nil {
			return nil, err
		}
	}
	if el, err = s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := recordRequirementCreated(ctx, tx, actor, el, sub, in, scope, subRef, mainRef, ownerMembers, ownerGroups); err != nil {
		return nil, err
	}
	return el, nil
}

// insertRequirementRow crea l'elemento e la riga del requisito, con il metodo di verifica (di ripiego «manual») e il team verificatore controllato.
func (s *Service) insertRequirementRow(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *reqsql.Queries, sub subject, in NewRequirement, scope string) (*engine.Element, error) {
	parent := sub.parent()
	var impID, wpID, projID, reqID *string
	switch {
	case sub.wp != nil:
		wpID, projID = &sub.wp.ID, &sub.proj.ID
	case sub.proj != nil:
		projID = &sub.proj.ID
	case sub.imp != nil:
		impID = &sub.imp.ID
	}
	if sub.req != nil {
		reqID = &sub.req.ID
	}
	if in.Method == "" {
		in.Method = "manual"
	}
	if in.VerifierTeamID != "" {
		if _, _, err := verifierUnit(ctx, tx, in.VerifierTeamID, false); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, engine.NotFound("verifier", "team", "team verificatore inesistente")
			}
			return nil, err
		}
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeKey, Title: in.Title, BodyText: in.Text,
		ParentID: parent.ID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := q.InsertRequirement(ctx, reqsql.InsertRequirementParams{ElementID: el.ID, RequestID: reqID, ImpactID: impID, ProjectID: projID,
		WorkPackageID: wpID, Scope: scope, Origin: in.Origin, ReviewID: sqlval.OptionalString(in.ReviewID),
		PrescriptionID: sqlval.OptionalString(in.PrescriptionID), CatalogKey: sqlval.OptionalString(in.CatalogKey),
		CatalogVersion: optionalInt32(in.CatalogVersion), CatalogItemKey: sqlval.OptionalString(in.CatalogItemKey),
		BaselineKey: sqlval.OptionalString(in.BaselineKey), Category: strings.TrimSpace(in.Category), VerificationMethod: in.Method,
		VerificationCheck: sqlval.OptionalString(in.Check), VerificationCriterion: strings.TrimSpace(in.Criterion),
		VerifierUnitID: sqlval.OptionalString(in.VerifierTeamID), VerifierRole: sqlval.OptionalString(in.VerifierRole),
		RuleKey: sqlval.OptionalString(in.RuleKey), VerifierArea: sqlval.OptionalString(in.VerifierArea)}); err != nil {
		return nil, err
	}
	return el, nil
}

// addRequirementCells crea le celle: l'impatto o il work package del requisito, oppure ogni impatto attivo della richiesta o ogni work package attivo del progetto.
func addRequirementCells(ctx context.Context, tx pgx.Tx, q *reqsql.Queries, sub subject, elID string) error {
	switch {
	case sub.imp != nil:
		return addCell(ctx, tx, elID, sub.req.ID, "", sub.imp.ID)
	case sub.wp != nil:
		return addCell(ctx, tx, elID, "", sub.proj.ID, sub.wp.ID)
	case sub.proj != nil:
		return q.AddProjectCells(ctx, reqsql.AddProjectCellsParams{RequirementID: elID, ProjectID: sub.proj.ID})
	}
	return q.AddRequestCells(ctx, reqsql.AddRequestCellsParams{RequirementID: elID, RequestID: sub.req.ID})
}

// requirementOwners sceglie chi realizza il requisito: il team del catalogo (se l'impostazione lo chiede), altrimenti i titolari dei ruoli, altrimenti chi lo crea.
func (s *Service) requirementOwners(ctx context.Context, tx pgx.Tx, q *reqsql.Queries, actor engine.Actor, sub subject, in NewRequirement, subRef, mainRef string) ([]holder, string, error) {
	ownerRoles := []string{"project_manager", "demand_manager"}
	if sub.imp != nil || sub.wp != nil {
		ownerRoles = []string{"team_lead", "technical_analyst"}
	}
	var owners []holder
	var ownerUnit string
	// Con l'impostazione «catalog_team» il responsabile segue il team del catalogo, come il verificatore: il
	// responsabile di quel team (o, se non ne ha uno, il suo gruppo). Senza team nella voce vale il solito.
	if in.VerifierTeamID != "" {
		st, err := loadSettings(ctx, tx)
		if err != nil {
			return nil, "", err
		}
		if st.OwnerFrom == OwnerFromCatalogTeam {
			lead, err := q.UnitManager(ctx, in.VerifierTeamID)
			if err != nil {
				return nil, "", err
			}
			if lead != nil {
				owners = []holder{{member: *lead}}
			} else {
				ownerUnit = in.VerifierTeamID
			}
		}
	}
	if len(owners) == 0 && ownerUnit == "" {
		var err error
		if owners, err = holdersOf(ctx, tx, ownerRoles, subRef, mainRef); err != nil {
			return nil, "", err
		}
	}
	if len(owners) == 0 && ownerUnit == "" && actor.MemberID != "" {
		owners = []holder{{member: actor.MemberID}}
	}
	return owners, ownerUnit, nil
}

// assignRequirementRoles assegna chi realizza (referente del team dell'impatto o del work package, altrimenti PM o demand manager) e chi verifica (il gruppo del team valutatore, oppure i titolari del ruolo indicato); restituisce chi avvisare.
func (s *Service) assignRequirementRoles(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *reqsql.Queries, sub subject, in NewRequirement, elID, subRef, mainRef string) ([]string, []string, error) {
	owners, ownerUnit, err := s.requirementOwners(ctx, tx, q, actor, sub, in, subRef, mainRef)
	if err != nil {
		return nil, nil, err
	}
	var ownerMembers, ownerGroups []string
	for _, h := range owners {
		if err := h.assign(ctx, tx, actor, elID, RoleOwner); err != nil {
			return nil, nil, err
		}
		ownerMembers, ownerGroups = append(append(ownerMembers, h.member), h.people...), append(ownerGroups, h.group)
	}
	if ownerUnit != "" {
		if err := setUnitRole(ctx, tx, actor, elID, RoleOwner, ownerUnit); err != nil {
			return nil, nil, err
		}
		people, err := q.UnitPeople(ctx, ownerUnit)
		if err != nil {
			return nil, nil, err
		}
		ownerMembers = append(ownerMembers, people...)
	}
	if in.VerifierTeamID != "" {
		if err := setUnitRole(ctx, tx, actor, elID, RoleVerifier, in.VerifierTeamID); err != nil {
			return nil, nil, err
		}
	} else if in.VerifierRole != "" {
		vs, err := holdersOf(ctx, tx, []string{in.VerifierRole}, subRef, mainRef)
		if err != nil {
			return nil, nil, err
		}
		for _, h := range vs {
			if err := h.assign(ctx, tx, actor, elID, RoleVerifier); err != nil {
				return nil, nil, err
			}
		}
	}
	return ownerMembers, ownerGroups, nil
}

// recordRequirementCreated scrive la creazione nella storia, nel registro e avvisa chi realizza il requisito.
func recordRequirementCreated(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, sub subject, in NewRequirement, scope, subRef, mainRef string, ownerMembers, ownerGroups []string) error {
	payload := requirementCreatedActivity{Requirement: el.Key, Title: el.Title, Origin: in.Origin, Scope: scope}
	for _, id := range []string{mainRef, subRef} {
		if id == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "requirement", "created", payload, nil); err != nil {
			return err
		}
	}
	auditPayload := requirementCreateAudit{Origin: in.Origin, Scope: scope, Request: sub.main().Key}
	if sub.proj != nil {
		auditPayload.Project = sub.proj.Key
	}
	if in.PrescriptionID != "" {
		auditPayload.prescriptionOrigin = &prescriptionOrigin{Prescription: in.PrescriptionID, Review: in.ReviewID}
	}
	if in.CatalogKey != "" {
		auditPayload.catalogOrigin = &catalogOrigin{Catalog: in.CatalogKey, CatalogVersion: in.CatalogVersion, Item: in.CatalogItemKey, Baseline: in.BaselineKey}
	}
	if err := audited(ctx, tx, actor, "requirement.create", TypeKey, el.ID, auditPayload); err != nil {
		return err
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRequirement, ElementID: el.ID, ActorID: actor.MemberID,
		Members: ownerMembers, Groups: ownerGroups}, requirementAssignedNotice{Event: "assigned", Origin: in.Origin})
	return err
}

// optionalInt32 passa NULL al database al posto dello zero.
func optionalInt32(n int) *int32 {
	if n == 0 {
		return nil
	}
	v := int32(n)
	return &v
}

// requirementExists dice se il requisito che nasce da una voce di catalogo, da una prescrizione o dal
// questionario c'è già: non si ripete.
func requirementExists(ctx context.Context, q *reqsql.Queries, target string, in NewRequirement) (bool, error) {
	switch in.Origin {
	case "catalog":
		return q.CatalogRequirementExists(ctx, reqsql.CatalogRequirementExistsParams{Target: target, CatalogKey: in.CatalogKey, ItemKey: in.CatalogItemKey})
	case "prescription":
		return q.PrescriptionRequirementExists(ctx, in.PrescriptionID)
	case "questionnaire":
		return q.QuestionnaireRequirementExists(ctx, reqsql.QuestionnaireRequirementExistsParams{ReviewID: in.ReviewID, RuleKey: in.RuleKey})
	}
	return false, nil
}

// addCell aggiunge la cella del requisito su un impatto (con la richiesta) o su un work package (con il
// progetto): l'oggetto principale è la richiesta oppure il progetto, l'altro resta vuoto.
func addCell(ctx context.Context, tx pgx.Tx, requirementID, requestID, projectID, targetID string) error {
	return reqsql.New(tx).AddCell(ctx, reqsql.AddCellParams{ID: db.NewID(), RequirementID: requirementID, RequestID: sqlval.OptionalString(requestID),
		ProjectID: sqlval.OptionalString(projectID), TargetID: targetID})
}
