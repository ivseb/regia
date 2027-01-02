package plan

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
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
	p, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanPlan(ctx, tx, actor, p.ID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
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
func (s *Service) CreatePhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in PhaseInput) (*core.Phase, error) {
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
	if err := engine.AddActivity(ctx, tx, p.ID, actor.MemberID, "plan", "phase", PhaseActivity{Phase: name}, nil); err != nil {
		return nil, err
	}
	return s.Phase(ctx, tx, p, id)
}

// Phase carica una fase del piano del progetto.
func (s *Service) Phase(ctx context.Context, tx pgx.Tx, proj *engine.Element, id string) (*core.Phase, error) {
	pl, err := s.LoadPlan(ctx, tx, proj)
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

// PhaseProject trova il progetto di una fase e controlla che l'attore lo veda.
func (s *Service) PhaseProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID string) (*engine.Element, error) {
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
			gates.GateCancelledActivity{Phase: phaseName, Why: "gate_off"}, nil); err != nil {
			return err
		}
	}
	return nil
}

// UpdatePhase rinomina, sposta o accende/spegne il cancello di una fase. Spegnendo un cancello in
// approvazione, l'approvazione aperta si annulla (come il ritiro della change request).
func (s *Service) UpdatePhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID string, in PhaseInput) (*core.Phase, error) {
	p, err := s.PhaseProject(ctx, tx, actor, phaseID)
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
	// Un cancello acceso o spostato può essere già pronto, se la sua regola non chiede firme.
	if in.GateEnabled != nil || in.Ordinal != nil {
		if _, err := s.OpenReadyGates(ctx, tx, actor, p.ID); err != nil {
			return nil, err
		}
	}
	return s.Phase(ctx, tx, p, phaseID)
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
	p, err := s.PhaseProject(ctx, tx, actor, phaseID)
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
		PhaseDeleted{ProjectID: p.ID, Name: phase.Name, GateCancelled: cancelled}); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, p.ID, actor.MemberID, "plan", "phase_removed", PhaseRemovedActivity{Phase: phase.Name, GateCancelled: cancelled}, nil); err != nil {
		return err
	}
	_, err = s.OpenReadyGates(ctx, tx, actor, p.ID)
	return err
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
	if ok, err := gates.PhaseMandate(ctx, tx, a, id); err != nil || !ok {
		return core.FirstErr(err, engine.ErrForbidden)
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

// PhaseActivity è il contenuto dell'evento di storia che nomina una fase.
type PhaseActivity struct {
	Phase string `json:"phase"`
}

// PhaseDeleted è il contenuto della riga di registro scritta quando una fase è eliminata.
type PhaseDeleted struct {
	ProjectID     string `json:"project_id"`
	Name          string `json:"name"`
	GateCancelled bool   `json:"gate_cancelled"`
}

// PhaseRemovedActivity è il contenuto dell'evento di storia scritto quando una fase è tolta.
type PhaseRemovedActivity struct {
	Phase         string `json:"phase"`
	GateCancelled bool   `json:"gate_cancelled"`
}
