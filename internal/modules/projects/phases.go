package projects

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	name, err := phaseName(in.Name)
	if err != nil {
		return nil, err
	}
	var ord int
	if in.Ordinal != nil {
		ord = *in.Ordinal
		if _, err := tx.Exec(ctx, "update plan_phases set ordinal = ordinal + 1 where project_id = $1 and ordinal >= $2", p.ID, ord); err != nil {
			return nil, err
		}
	} else if err := tx.QueryRow(ctx, "select coalesce(max(ordinal) + 1, 0) from plan_phases where project_id = $1", p.ID).Scan(&ord); err != nil {
		return nil, err
	}
	var id string
	if err := tx.QueryRow(ctx, `insert into plan_phases (tenant_id, project_id, name, ordinal, gate_enabled) values (app_tenant(), $1, $2, $3, $4) returning id::text`,
		p.ID, name, ord, in.GateEnabled != nil && *in.GateEnabled).Scan(&id); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, p.ID, actor.MemberID, "plan", "phase", map[string]any{"phase": name}, nil); err != nil {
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
	var projectID string
	if err := tx.QueryRow(ctx, "select project_id::text from plan_phases where id::text = $1", phaseID).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	return s.planProject(ctx, tx, actor, projectID)
}

// UpdatePhase rinomina, sposta o accende/spegne il cancello di una fase. Spegnendo un cancello in
// approvazione, l'approvazione aperta si annulla (come il ritiro della change request).
func (s *Service) UpdatePhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID string, in PhaseInput) (*Phase, error) {
	p, err := s.phaseProject(ctx, tx, actor, phaseID)
	if err != nil {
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
	var cur, status string
	var reqID *string
	var fromModel, wasOn bool
	if err := tx.QueryRow(ctx, "select name, gate_status, gate_request_id::text, gate_from_model, gate_enabled from plan_phases where id::text = $1 for update", phaseID).
		Scan(&cur, &status, &reqID, &fromModel, &wasOn); err != nil {
		return nil, err
	}
	// Un cancello voluto dal modello non si spegne senza dire perché (chi amministra compreso: la motivazione resta nel registro).
	if in.GateEnabled != nil && !*in.GateEnabled && wasOn && fromModel && strings.TrimSpace(in.Reason) == "" {
		return nil, engine.InvalidCode("validation.reason_required", "reason", "il cancello è previsto dal modello del piano: scrivi perché lo spegni")
	}
	if in.Ordinal != nil {
		// Spostamento: la fase prende la posizione (dentro il piano), le altre scorrono.
		var n int
		if err := tx.QueryRow(ctx, "select count(*) from plan_phases where project_id = $1", p.ID).Scan(&n); err != nil {
			return nil, err
		}
		ord := min(max(*in.Ordinal, 0), max(n-1, 0))
		if _, err := tx.Exec(ctx, `with cur as (select ordinal o from plan_phases where id::text = $1)
			update plan_phases set ordinal = case
			  when id::text = $1 then $3
			  when ordinal > (select o from cur) and ordinal <= $3 then ordinal - 1
			  when ordinal < (select o from cur) and ordinal >= $3 then ordinal + 1
			  else ordinal end
			where project_id = $2`, phaseID, p.ID, ord); err != nil {
			return nil, err
		}
	}
	off := in.GateEnabled != nil && !*in.GateEnabled
	if off && status == "pending" && reqID != nil {
		if err := cancelGate(ctx, tx, *reqID); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, p.ID, actor.MemberID, "plan", "gate_cancelled",
			map[string]any{"phase": cur, "why": "gate_off"}, nil); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `update plan_phases set name = coalesce($2, name), gate_enabled = coalesce($3, gate_enabled),
		gate_request_id = case when $3 = false and gate_status = 'pending' then null else gate_request_id end,
		gate_status = case when $3 = false and gate_status = 'pending' then 'open' else gate_status end
		where id::text = $1`, phaseID, name, in.GateEnabled); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "plan.phase.update", EntityType: "plan_phase", EntityID: phaseID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: toMap(in)}); err != nil {
		return nil, err
	}
	return s.phase(ctx, tx, p, phaseID)
}

// cancelGate annulla l'approvazione del cancello ancora aperta: la richiesta passa ad annullata, i passi
// in attesa saltano e nessuno la trova più in «Da approvare» (come WithdrawChangeRequest).
func cancelGate(ctx context.Context, tx pgx.Tx, reqID string) error {
	tag, err := tx.Exec(ctx, "update approval_requests set status = 'cancelled', closed_at = now() where id::text = $1 and status = 'pending'", reqID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	if _, err := tx.Exec(ctx, "update approval_steps set decision = 'skipped' where request_id::text = $1 and decision = 'pending'", reqID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "select approval_refresh_assignees($1::uuid)", reqID)
	return err
}

// DeletePhase toglie la fase: le sue voci restano nel piano, senza fase. Un'approvazione del cancello
// ancora aperta si annulla.
func (s *Service) DeletePhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID string) error {
	p, err := s.phaseProject(ctx, tx, actor, phaseID)
	if err != nil {
		return err
	}
	var status string
	var reqID *string
	if err := tx.QueryRow(ctx, "select gate_status, gate_request_id::text from plan_phases where id::text = $1 for update", phaseID).Scan(&status, &reqID); err != nil {
		return err
	}
	cancelled := status == "pending" && reqID != nil
	if cancelled {
		if err := cancelGate(ctx, tx, *reqID); err != nil {
			return err
		}
	}
	var name string
	var ord int
	if err := tx.QueryRow(ctx, "delete from plan_phases where id::text = $1 returning name, ordinal", phaseID).Scan(&name, &ord); err != nil {
		return err
	}
	// Le fasi dopo scorrono di un posto: la numerazione resta senza buchi.
	if _, err := tx.Exec(ctx, "update plan_phases set ordinal = ordinal - 1 where project_id = $1 and ordinal > $2", p.ID, ord); err != nil {
		return err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "plan.phase.delete", EntityType: "plan_phase", EntityID: phaseID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"project_id": p.ID, "name": name, "gate_cancelled": cancelled}}); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, p.ID, actor.MemberID, "plan", "phase_removed", map[string]any{"phase": name, "gate_cancelled": cancelled}, nil)
}

// RequestGate chiede l'approvazione del cancello della fase nel motore delle approvazioni
// (politica «Cancello di fase» del tipo project; senza politica decide lo sponsor del progetto).
func (s *Service) RequestGate(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID string) (*Phase, error) {
	p, err := s.phaseProject(ctx, tx, actor, phaseID)
	if err != nil {
		return nil, err
	}
	if s.ap == nil {
		return nil, engine.InvalidCode("validation.projects.no_approvals", "gate", "il motore delle approvazioni non è disponibile")
	}
	var name, status string
	var enabled bool
	if err := tx.QueryRow(ctx, "select name, gate_status, gate_enabled from plan_phases where id::text = $1 for update", phaseID).Scan(&name, &status, &enabled); err != nil {
		return nil, err
	}
	if !enabled {
		return nil, engine.InvalidCode("validation.projects.gate_off", "gate", "la fase non ha un cancello di approvazione")
	}
	if status == "pending" || status == "approved" {
		return nil, engine.InvalidParams("validation.projects.gate_status", "gate", map[string]any{"status": status}, "il cancello è già %s", map[string]string{"pending": "in approvazione", "approved": "approvato"}[status])
	}
	// Piano documentale: i documenti richiesti entro la fase e non approvati fermano il cancello (modalità «blocco») o
	// si annotano nella storia (modalità «avviso»).
	if s.DocsGate != nil {
		missing, block, err := s.DocsGate(ctx, tx, p.ID, phaseID)
		if err != nil {
			return nil, err
		}
		if len(missing) > 0 {
			names := make([]string, 0, len(missing))
			keys := make([]string, 0, len(missing))
			for _, m := range missing {
				names = append(names, m.Name)
				keys = append(keys, m.PageKey)
			}
			list := strings.Join(names, ", ")
			if block {
				// doc_names e doc_pages (una riga per documento) servono al client per i collegamenti (L4).
				return nil, engine.InvalidParams("validation.projects.gate_docs_missing", "gate",
					map[string]any{"phase": name, "count": len(missing), "documents": list,
						"doc_names": strings.Join(names, "\n"), "doc_pages": strings.Join(keys, "\n")},
					"la fase «%s» ha ancora %d documenti richiesti da approvare: %s", name, len(missing), list)
			}
			if err := engine.AddActivity(ctx, tx, p.ID, actor.MemberID, "plan", "gate_docs_warning",
				map[string]any{"phase": name, "documents": names}, nil); err != nil {
				return nil, err
			}
		}
	}
	label := GatePolicyStage + ": " + name
	reqID, err := s.ap.OpenSubject(ctx, tx, actor, p, SubjectPhaseGate, GatePolicyStage, label, 0)
	if err != nil {
		return nil, err
	}
	if reqID == "" {
		return nil, engine.InvalidCode("validation.projects.gate_no_policy", "gate", "nessuna politica di approvazione per i cancelli di fase: configurala in Approvazioni")
	}
	if _, err := tx.Exec(ctx, "update plan_phases set gate_status = 'pending', gate_request_id = $2 where id::text = $1", phaseID, reqID); err != nil {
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
	var projectID, name string
	err := tx.QueryRow(ctx, `update plan_phases set gate_status = $2, closed_at = case when $2 = 'approved' then now() end
		where gate_request_id = $1 returning project_id::text, name`, requestID, status).Scan(&projectID, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, projectID, actor.MemberID, "plan", "gate", map[string]any{"phase": name, "outcome": outcome, "comment": comment}, nil)
}

// gateDetails completa le fasi con chi decide il cancello: in approvazione, gli assegnatari del passo
// attivo; deciso, chi ha deciso e con quale commento; da chiedere, lo sponsor del progetto (la politica
// «Cancello di fase» di partenza fa decidere lui).
func gateDetails(ctx context.Context, tx pgx.Tx, projectID string, phases []Phase) error {
	var sponsors []string
	for i := range phases {
		ph := &phases[i]
		ph.GateDeciders = []string{}
		if !ph.GateEnabled {
			continue
		}
		if ph.GateRequestID != nil && ph.GateStatus == "pending" {
			rows, err := tx.Query(ctx, `select distinct coalesce(m.display_name, g.name, b.name, '') from approval_step_assignees a
				join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id
				left join members m on m.tenant_id = a.tenant_id and m.id = a.member_id
				left join groups g on g.tenant_id = a.tenant_id and g.id = a.group_id
				left join governance_bodies b on b.tenant_id = a.tenant_id and b.id = a.body_id
				where st.request_id::text = $1 and st.decision = 'pending' order by 1`, *ph.GateRequestID)
			if err != nil {
				return err
			}
			names, err := pgx.CollectRows(rows, pgx.RowTo[string])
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
			var by, comment *string
			var at *time.Time
			err := tx.QueryRow(ctx, `select m.display_name, st.comment, st.decided_at from approval_steps st
				left join members m on m.tenant_id = st.tenant_id and m.id = st.decided_by
				where st.request_id::text = $1 and st.decision not in ('pending', 'skipped')
				order by st.decided_at desc nulls last limit 1`, *ph.GateRequestID).Scan(&by, &comment, &at)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			ph.GateDecidedBy, ph.GateDecidedAt = by, at
			if comment != nil {
				ph.GateComment = strings.TrimSpace(*comment)
			}
			if ph.GateStatus == "approved" {
				continue
			}
		}
		if sponsors == nil {
			rows, err := tx.Query(ctx, `select coalesce(m.display_name, g.name, '') from stakeholders sh
				join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'sponsor'
				left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
				left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
				where sh.element_id = $1 order by 1`, projectID)
			if err != nil {
				return err
			}
			if sponsors, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
				return err
			}
			sponsors = slices.DeleteFunc(sponsors, func(n string) bool { return n == "" })
		}
		ph.GateSponsors = sponsors
	}
	return nil
}

// openGateBody completa i cancelli da chiedere con l'organo che li deciderebbe, chi ne fa parte e la sua prossima seduta
// (L3). Non sta in loadPlan: per scegliere la regola il motore delle approvazioni legge i dati del progetto
// (projectFacts), che a loro volta leggono il piano.
func (s *Service) openGateBody(ctx context.Context, tx pgx.Tx, el *engine.Element, phases []Phase) error {
	ask := func(ph Phase) bool { return ph.GateEnabled && (ph.GateStatus == "open" || ph.GateStatus == "rejected") }
	if s.ap == nil || !slices.ContainsFunc(phases, ask) {
		return nil
	}
	id, body, err := s.ap.FirstBody(ctx, tx, el, GatePolicyStage)
	if err != nil || id == "" {
		return err
	}
	members, err := bodyMembers(ctx, tx, id)
	if err != nil {
		return err
	}
	var meeting *time.Time
	if err := tx.QueryRow(ctx, `select min(scheduled_at) from meetings where body_id::text = $1 and status = 'planned' and scheduled_at >= now()`, id).Scan(&meeting); err != nil {
		return err
	}
	for i := range phases {
		if ask(phases[i]) {
			phases[i].GateBody, phases[i].GateBodyMembers, phases[i].GateMeetingAt = body, members, meeting
		}
	}
	return nil
}

// bodyMembers: chi fa parte dell'organo, chi vota prima.
func bodyMembers(ctx context.Context, tx pgx.Tx, bodyID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select m.display_name from governance_body_members bm
		join members m on m.tenant_id = bm.tenant_id and m.id = bm.member_id
		where bm.body_id::text = $1 order by bm.voting desc, m.display_name limit 12`, bodyID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// gateWaiting dice da quando aspetta il cancello in approvazione e, se decide un organo, quale, chi ne fa
// parte e la prossima seduta in cui il progetto è all'ordine del giorno (verifica di usabilità, L3).
func gateWaiting(ctx context.Context, tx pgx.Tx, projectID string, ph *Phase) error {
	if err := tx.QueryRow(ctx, "select requested_at from approval_requests where id::text = $1", *ph.GateRequestID).Scan(&ph.GateSince); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var bodyID string
	err := tx.QueryRow(ctx, `select b.id::text, b.name from approval_step_assignees a
		join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id
		join governance_bodies b on b.tenant_id = a.tenant_id and b.id = a.body_id
		where st.request_id::text = $1 and st.decision = 'pending' order by b.name limit 1`, *ph.GateRequestID).Scan(&bodyID, &ph.GateBody)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if ph.GateBodyMembers, err = bodyMembers(ctx, tx, bodyID); err != nil {
		return err
	}
	err = tx.QueryRow(ctx, `select min(mt.scheduled_at) from meetings mt
		join meeting_items mi on mi.tenant_id = mt.tenant_id and mi.meeting_id = mt.id
		where mt.body_id::text = $1 and mi.element_id::text = $2 and mt.status = 'planned' and mt.scheduled_at >= now()`, bodyID, projectID).Scan(&ph.GateMeetingAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return nil
}
