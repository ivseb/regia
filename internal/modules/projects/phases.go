package projects

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/platform/audit"
)

// PhaseInput crea o modifica una fase del piano.
type PhaseInput struct {
	Name        *string `json:"name"`
	Ordinal     *int    `json:"ordinal"`
	GateEnabled *bool   `json:"gate_enabled"`
	// Reason: la motivazione per spegnere un cancello voluto dal modello del piano (resta nel registro).
	Reason string `json:"reason,omitempty"`
}

func (s *Service) planProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	p, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, p.ID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	return p, nil
}

func phaseName(n *string) (string, error) {
	if n == nil {
		return "", engine.Required("name", "il nome della fase è obbligatorio")
	}
	v := strings.TrimSpace(*n)
	if v == "" {
		return "", engine.Required("name", "il nome della fase è obbligatorio")
	}
	if len(v) > 200 {
		return "", engine.TooLong("name", 200, "nome troppo lungo (massimo 200 caratteri)")
	}
	return v, nil
}

// CreatePhase aggiunge una fase in fondo al piano (o nella posizione indicata).
func (s *Service) CreatePhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in PhaseInput) (*Phase, error) {
	p, err := s.planProject(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if err = protectStructure(ctx, tx, actor, p.ID, "", in.Ordinal, false); err != nil {
		return nil, err
	}
	name, err := phaseName(in.Name)
	if err != nil {
		return nil, err
	}
	q := itemssql.New(tx)
	var ord int64
	if in.Ordinal != nil {
		ord = int64(*in.Ordinal)
		if err := q.OpenPhaseSlot(ctx, itemssql.OpenPhaseSlotParams{ProjectID: p.ID, Ordinal: ord}); err != nil {
			return nil, err
		}
	} else {
		next, err := q.NextOrdinal(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		ord = int64(next)
	}
	id, err := q.AddPhase(ctx, itemssql.AddPhaseParams{
		ProjectID: p.ID, Name: name, Ordinal: ord, GateEnabled: in.GateEnabled != nil && *in.GateEnabled,
	})
	if err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, p.ID, actor.MemberID, "plan", "phase", phaseActivity{Phase: name}, nil); err != nil {
		return nil, err
	}
	return s.phase(ctx, tx, p, id)
}

func (s *Service) phase(ctx context.Context, tx pgx.Tx, proj *engine.Element, id string) (*Phase, error) {
	pl, err := s.loadPlan(ctx, tx, proj)
	if err != nil {
		return nil, err
	}
	for _, ph := range pl.Phases {
		if ph.ID == id {
			return &ph, nil
		}
	}
	return nil, engine.ErrNotFound
}

func (s *Service) phaseProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID string) (*engine.Element, error) {
	projectID, err := itemssql.New(tx).PhaseProject(ctx, phaseID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	return s.planProject(ctx, tx, actor, projectID)
}

// movePhaseTo porta la fase alla posizione indicata, tenendola dentro il piano; le altre scorrono.
func movePhaseTo(ctx context.Context, q *itemssql.Queries, projectID, phaseID string, ordinal int) error {
	// Spostamento: la fase prende la posizione (dentro il piano), le altre scorrono.
	n, err := q.CountPhases(ctx, projectID)
	if err != nil {
		return err
	}
	ord := int32(min(max(int64(ordinal), 0), max(n-1, 0)))
	if err := q.MovePhase(ctx, itemssql.MovePhaseParams{ProjectID: &projectID, PhaseID: &phaseID, Ordinal: &ord}); err != nil {
		return err
	}
	return nil
}

// cancelPendingGate, spegnendo un cancello in approvazione, annulla l'approvazione aperta e lo registra nelle attività del progetto.
func cancelPendingGate(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, phaseName, gateStatus string, requestID *string) error {
	if gateStatus == "pending" && requestID != nil {
		if err := cancelGate(ctx, tx, *requestID); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "plan", "gate_cancelled",
			gateCancelledActivity{Phase: phaseName, Why: "gate_off"}, nil); err != nil {
			return err
		}
	}
	return nil
}

// UpdatePhase rinomina, sposta o accende/spegne il cancello di una fase. Spegnendo un cancello in
// approvazione, l'approvazione aperta si annulla (come il ritiro della change request).
func (s *Service) UpdatePhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID string, in PhaseInput) (*Phase, error) {
	p, err := s.phaseProject(ctx, tx, actor, phaseID)
	if err != nil {
		return nil, err
	}
	if err = protectStructure(ctx, tx, actor, p.ID, phaseID, in.Ordinal, false); err != nil {
		return nil, err
	}
	var name *string
	if in.Name != nil {
		v, err := phaseName(in.Name)
		if err != nil {
			return nil, err
		}
		name = &v
	}
	q := itemssql.New(tx)
	cur, err := q.LockPhase(ctx, phaseID)
	if err != nil {
		return nil, err
	}
	// Un cancello voluto dal modello non si spegne senza dire perché (chi amministra compreso: la motivazione resta nel registro).
	if in.GateEnabled != nil && !*in.GateEnabled && cur.GateEnabled && cur.GateFromModel && strings.TrimSpace(in.Reason) == "" {
		return nil, engine.InvalidCode("validation.reason_required", "reason", "il cancello è previsto dal modello del piano: scrivi perché lo spegni")
	}
	if in.Ordinal != nil {
		if err := movePhaseTo(ctx, q, p.ID, phaseID, *in.Ordinal); err != nil {
			return nil, err
		}
	}
	if in.GateEnabled != nil && !*in.GateEnabled {
		if err := cancelPendingGate(ctx, tx, actor, p.ID, cur.Name, cur.GateStatus, cur.GateRequestID); err != nil {
			return nil, err
		}
	}
	if err := q.EditPhase(ctx, itemssql.EditPhaseParams{PhaseID: phaseID, Name: name, GateEnabled: in.GateEnabled}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.phase.update", EntityType: "plan_phase", EntityID: phaseID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, in); err != nil {
		return nil, err
	}
	return s.phase(ctx, tx, p, phaseID)
}

// cancelGate annulla l'approvazione del cancello ancora aperta: la richiesta passa ad annullata, i passi
// in attesa saltano e nessuno la trova più in «Da approvare» (come WithdrawChangeRequest).
func cancelGate(ctx context.Context, tx pgx.Tx, reqID string) error {
	q := itemssql.New(tx)
	count, err := q.CancelRequest(ctx, reqID)
	if err != nil || count == 0 {
		return err
	}
	if err := q.SkipSteps(ctx, reqID); err != nil {
		return err
	}
	return q.RefreshAssignees(ctx, reqID)
}

// DeletePhase toglie la fase: le sue voci restano nel piano, senza fase. Un'approvazione del cancello
// ancora aperta si annulla.
func (s *Service) DeletePhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID string) error {
	p, err := s.phaseProject(ctx, tx, actor, phaseID)
	if err != nil {
		return err
	}
	if err = protectStructure(ctx, tx, actor, p.ID, phaseID, nil, true); err != nil {
		return err
	}
	q := itemssql.New(tx)
	gate, err := q.LockGate(ctx, phaseID)
	if err != nil {
		return err
	}
	cancelled := gate.GateStatus == "pending" && gate.GateRequestID != nil
	if cancelled {
		if err := cancelGate(ctx, tx, *gate.GateRequestID); err != nil {
			return err
		}
	}
	phase, err := q.RemovePhase(ctx, phaseID)
	if err != nil {
		return err
	}
	// Le fasi dopo scorrono di un posto: la numerazione resta senza buchi.
	if err := q.ClosePhaseSlot(ctx, itemssql.ClosePhaseSlotParams{ProjectID: p.ID, Ordinal: phase.Ordinal}); err != nil {
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.phase.delete", EntityType: "plan_phase", EntityID: phaseID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		phaseDeleted{ProjectID: p.ID, Name: phase.Name, GateCancelled: cancelled}); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, p.ID, actor.MemberID, "plan", "phase_removed", phaseRemovedActivity{Phase: phase.Name, GateCancelled: cancelled}, nil)
}

// RequestGate chiede l'approvazione del cancello della fase nel motore delle approvazioni
// (politica «Cancello di fase» del tipo project, selezionata per fase).
func (s *Service) RequestGate(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID string) (*Phase, error) {
	return s.requestPhase(ctx, tx, actor, phaseID, "")
}

func (s *Service) RequestWaiver(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID, reason string) (*Phase, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > 500 {
		return nil, engine.Invalid("reason", "Indica motivo e impatto della deroga, entro 500 caratteri")
	}
	return s.requestPhase(ctx, tx, actor, phaseID, reason)
}

func (s *Service) requestPhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID, waiver string) (*Phase, error) {
	p, err := s.phaseProject(ctx, tx, actor, phaseID)
	if err != nil {
		return nil, err
	}
	if ok, e := phaseMandate(ctx, tx, actor, p.ID); e != nil || !ok {
		return nil, firstErr(e, engine.ErrForbidden)
	}
	if s.ap == nil {
		return nil, engine.InvalidCode("validation.projects.no_approvals", "gate", "il motore delle approvazioni non è disponibile")
	}
	q := itemssql.New(tx)
	gate, err := q.LockProjectGate(ctx, itemssql.LockProjectGateParams{PhaseID: phaseID, ProjectID: p.ID})
	if err != nil {
		return nil, err
	}
	if !engine.ActsAsAdmin(actor) {
		earlier, err := q.HasEarlierGate(ctx, phaseID)
		if err != nil {
			return nil, err
		}
		if earlier {
			return nil, engine.Invalid("phase", "Completa il cancello precedente prima di richiedere questa decisione")
		}
	}
	if !gate.GateEnabled {
		return nil, engine.InvalidCode("validation.projects.gate_off", "gate", "la fase non ha un cancello di approvazione")
	}
	name, status := gate.Name, gate.GateStatus
	if status == "pending" || status == "approved" {
		return nil, engine.InvalidParam("validation.projects.gate_status", "gate", "status", status, "il cancello è già %s", map[string]string{"pending": "in approvazione", "approved": "approvato"}[status])
	}
	if err := s.checkGateDocuments(ctx, tx, actor, p.ID, phaseID, name); err != nil {
		return nil, err
	}
	label := GatePolicyStage + ": " + name
	if waiver != "" {
		label = "Deroga · " + name + " — " + waiver
	}
	facts, err := phaseFacts(ctx, tx, p.ID, gate.GateContext)
	if err != nil {
		return nil, err
	}
	facts.PhaseID = phaseID
	reqID, err := s.ap.OpenSubjectWith(ctx, tx, actor, p, SubjectPhaseGate, GatePolicyStage, label, facts)
	if err != nil {
		return nil, err
	}
	if reqID == "" {
		return nil, engine.InvalidCode("validation.projects.gate_no_policy", "gate", "nessuna politica di approvazione per i cancelli di fase: configurala in Approvazioni")
	}
	if err := q.StartGate(ctx, itemssql.StartGateParams{PhaseID: phaseID, RequestID: reqID, Waiver: waiver}); err != nil {
		return nil, err
	}
	return s.phase(ctx, tx, p, phaseID)
}

// gateClosed applica l'esito dell'approvazione del cancello: approvato apre la fase
// successiva, respinto la blocca, rimandato torna da chiedere.
func (s *Service) gateClosed(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	status := map[string]string{"approved": "approved", "approved_with_conditions": "approved", "rejected": "rejected", "deferred": "open"}[outcome]
	if status == "" {
		status = "open"
	}
	phase, err := itemssql.New(tx).CloseGate(ctx, itemssql.CloseGateParams{RequestID: requestID, GateStatus: status})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, phase.ProjectID, actor.MemberID, "plan", "gate", gateOutcomeActivity{Phase: phase.Name, Outcome: outcome, Comment: comment}, nil)
}

// gateDetails completa le fasi con chi decide il cancello: in approvazione, gli assegnatari del passo
// attivo; deciso, chi ha deciso e con quale commento; da chiedere, il percorso viene risolto da openGateBody.
func gateDetails(ctx context.Context, tx pgx.Tx, projectID string, phases []Phase) error {

	for i := range phases {
		ph := &phases[i]
		ph.GateDeciders = []string{}
		if !ph.GateEnabled {
			continue
		}
		if ph.GateRequestID != nil && ph.GateStatus == "pending" {
			names, err := itemssql.New(tx).GateDeciders(ctx, *ph.GateRequestID)
			if err != nil {
				return err
			}
			for _, n := range names {
				if n != "" {
					ph.GateDeciders = append(ph.GateDeciders, n)
				}
			}
			if err := gateWaiting(ctx, tx, projectID, ph); err != nil {
				return err
			}
			continue
		}
		if ph.GateRequestID != nil && (ph.GateStatus == "approved" || ph.GateStatus == "rejected") {
			decision, err := itemssql.New(tx).GateDecision(ctx, *ph.GateRequestID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			ph.GateDecidedBy, ph.GateDecidedAt = decision.DisplayName, decision.DecidedAt
			if decision.Comment != nil {
				ph.GateComment = strings.TrimSpace(*decision.Comment)
			}
		}
	}
	return nil
}

// markPhaseLocks segna su ogni fase se chi guarda amministra, se manca il mandato e se la struttura è bloccata o congelata.
func markPhaseLocks(actor engine.Actor, p *Plan, mandate bool) {
	phases := p.Phases
	for i := range phases {
		ph := &phases[i]
		ph.Administrative = engine.ActsAsAdmin(actor)
		ph.NoMandate = !mandate
		ph.Frozen = !ph.Administrative && (p.Baseline != nil || !mandate)
		ph.StructureLocked = ph.Frozen || (!ph.Administrative && (ph.GateFromModel || ph.GateStatus == "pending" || ph.GateStatus == "approved"))
	}
}

// gateAsked dice se per la fase si deve chiedere il cancello (acceso, aperto o respinto).
func gateAsked(ph Phase) bool {
	return ph.GateEnabled && (ph.GateStatus == "open" || ph.GateStatus == "rejected")
}

// gateCases prepara i dati con cui il motore delle approvazioni sceglie la regola di ogni cancello da chiedere; i dati di un contesto si leggono una volta sola.
func gateCases(ctx context.Context, tx pgx.Tx, el *engine.Element, phases []Phase) (map[string]approval.Facts, error) {
	var e error
	ask := gateAsked
	contexts := map[string]approval.Facts{}
	cases := map[string]approval.Facts{}
	for _, ph := range phases {
		if !ask(ph) {
			continue
		}
		facts, ok := contexts[ph.GateContext]
		if !ok {
			facts, e = phaseFacts(ctx, tx, el.ID, ph.GateContext)
			if e != nil {
				return nil, e
			}
			contexts[ph.GateContext] = facts
		}
		facts.PhaseID = ph.ID
		cases[ph.ID] = facts
	}
	return cases, nil
}

// fillGateRoutes completa ogni cancello da chiedere con il percorso di approvazione, chi lo decide e, per un organo, i membri e la prossima seduta.
func fillGateRoutes(ctx context.Context, tx pgx.Tx, phases []Phase, cases map[string]approval.Facts, paths map[string]*approval.Route) error {
	var err error
	ask := gateAsked
	type agenda struct {
		members []string
		meeting *time.Time
	}
	bodies := map[string]agenda{}
	for i := range phases {
		ph := &phases[i]
		if !ask(*ph) {
			continue
		}
		ph.ChangeAuthorized, _ = cases[ph.ID].Extra["change_authorized"].(bool)
		ph.Route = paths[ph.ID]
		if ph.Route == nil || len(ph.Route.Entries) == 0 {
			continue
		}
		first := ph.Route.Entries[0]
		ph.GateSponsors = append(slices.Clone(first.Names), first.Substitutes...)
		if first.BodyID == "" {
			continue
		}
		a, ok := bodies[first.BodyID]
		if !ok {
			a.members, err = itemssql.New(tx).BodyMembers(ctx, first.BodyID)
			if err != nil {
				return err
			}
			if a.meeting, err = itemssql.New(tx).NextMeeting(ctx, first.BodyID); err != nil {
				return err
			}
			bodies[first.BodyID] = a
		}
		ph.GateBody, ph.GateBodyMembers, ph.GateMeetingAt = first.Label, a.members, a.meeting
	}
	return nil
}

// openGateBody completa i cancelli da chiedere con l'organo che li deciderebbe, chi ne fa parte e la sua prossima seduta.
// Non sta in loadPlan: per scegliere la regola il motore delle approvazioni legge i dati del progetto
// (projectFacts), che a loro volta leggono il piano.
func (s *Service) openGateBody(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, p *Plan) error {
	phases := p.Phases
	mandate, e := phaseMandate(ctx, tx, actor, el.ID)
	if e != nil {
		return e
	}
	markPhaseLocks(actor, p, mandate)
	ask := gateAsked
	if s.ap == nil || !slices.ContainsFunc(phases, ask) {
		return nil
	}
	cases, e := gateCases(ctx, tx, el, phases)
	if e != nil {
		return e
	}
	paths, err := s.ap.PreviewCases(ctx, tx, actor, el, GatePolicyStage, cases)
	if err != nil {
		return err
	}
	return fillGateRoutes(ctx, tx, phases, cases, paths)
}

// La presenza di un change autorizzato è un fatto per l'iter del Deployment.
// Si richiede una corrispondenza univoca progetto → domanda → change → rilascio
// di produzione pianificato. Non equivale alla firma del cancello di progetto.
func phaseFacts(ctx context.Context, tx pgx.Tx, projectID, phase string) (approval.Facts, error) {
	authorized := false
	if strings.EqualFold(strings.TrimSpace(phase), "Deployment") {
		var err error
		authorized, err = itemssql.New(tx).AuthorizedChange(ctx, projectID)
		if err != nil {
			return approval.Facts{}, err
		}
	}
	// Il motore valuta fatti eterogenei indicizzati dalle chiavi delle condizioni configurate.
	return approval.Facts{Extra: map[string]any{"plan_phase": phase, "change_authorized": authorized}}, nil
}

// gateWaiting dice da quando aspetta il cancello in approvazione e, se decide un organo, quale, chi ne fa
// parte e la prossima seduta in cui il progetto è all'ordine del giorno.
func gateWaiting(ctx context.Context, tx pgx.Tx, projectID string, ph *Phase) error {
	q := itemssql.New(tx)
	steps, err := q.GateSteps(ctx, *ph.GateRequestID)
	if err == nil {
		ph.GateSince, ph.GateStep, ph.GateSteps = &steps.RequestedAt, int(steps.CurrentStep), int(steps.TotalSteps)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	body, err := q.GateBody(ctx, *ph.GateRequestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	ph.GateBody = body.Name
	if ph.GateBodyMembers, err = q.BodyMembers(ctx, body.ID); err != nil {
		return err
	}
	ph.GateMeetingAt, err = q.ProjectMeeting(ctx, itemssql.ProjectMeetingParams{BodyID: body.ID, ElementID: projectID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return nil
}

// Un incarico consultivo non autorizza modifiche alla struttura.
func phaseMandate(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (bool, error) {
	if engine.ActsAsAdmin(a) {
		return true, nil
	}
	if ok, err := canDecide(ctx, tx, a, id); ok || err != nil {
		return ok, err
	}
	return canConfigureProcess(ctx, tx, a, id)
}

// Il blocco vale anche quando inserire, eliminare o spostare una fase locale
// rinumererebbe una fase vincolata.
func protectStructure(ctx context.Context, tx pgx.Tx, a engine.Actor, id, phase string, to *int, remove bool) error {
	q := itemssql.New(tx)
	if err := q.LockProject(ctx, id); err != nil {
		return err
	}
	if engine.ActsAsAdmin(a) {
		return nil
	}
	if ok, err := phaseMandate(ctx, tx, a, id); err != nil || !ok {
		return firstErr(err, engine.ErrForbidden)
	}
	var position *int64
	if to != nil {
		position = new(int64(*to))
	}
	locked, err := q.ProtectedStructure(ctx, itemssql.ProtectedStructureParams{ProjectID: &id, PhaseID: &phase, Position: position, RemovePhase: &remove})
	if err != nil {
		return err
	}
	if locked {
		return engine.Invalid("phase", "Fase protetta dal modello, dalla baseline, da una decisione o dal lavoro collegato. Richiedi una variazione del piano.")
	}
	return nil
}

func (s *Service) checkGateDocuments(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, phaseID, name string) error {
	if s.DocsGate == nil {
		return nil
	}
	missing, block, err := s.DocsGate(ctx, tx, projectID, phaseID)
	if err != nil || len(missing) == 0 {
		return err
	}
	names := make([]string, 0, len(missing))
	keys := make([]string, 0, len(missing))
	for _, m := range missing {
		names = append(names, m.Name)
		keys = append(keys, m.PageKey)
	}
	if block {
		list := strings.Join(names, ", ")
		// I parametri del catalogo includono i nomi e le pagine usati dal client per i collegamenti.
		return engine.InvalidParams("validation.projects.gate_docs_missing", "gate",
			map[string]any{"phase": name, "count": len(missing), "documents": list,
				"doc_names": strings.Join(names, "\n"), "doc_pages": strings.Join(keys, "\n")},
			"la fase «%s» ha ancora %d documenti richiesti da approvare: %s", name, len(missing), list)
	}
	return engine.AddActivity(ctx, tx, projectID, actor.MemberID, "plan", "gate_docs_warning", gateDocsActivity{Phase: name, Documents: names}, nil)
}

type gateDocsActivity struct {
	Phase     string   `json:"phase"`
	Documents []string `json:"documents"`
}

type phaseActivity struct {
	Phase string `json:"phase"`
}

type gateCancelledActivity struct {
	Phase string `json:"phase"`
	Why   string `json:"why"`
}

type phaseDeleted struct {
	ProjectID     string `json:"project_id"`
	Name          string `json:"name"`
	GateCancelled bool   `json:"gate_cancelled"`
}

type phaseRemovedActivity struct {
	Phase         string `json:"phase"`
	GateCancelled bool   `json:"gate_cancelled"`
}

type gateOutcomeActivity struct {
	Phase   string `json:"phase"`
	Outcome string `json:"outcome"`
	Comment string `json:"comment"`
}
