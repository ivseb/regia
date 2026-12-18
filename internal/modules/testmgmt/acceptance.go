package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Accettazione firmata dal business (migrazione 0331, docs/test-management.md).
//
// Un ciclo di tipo «accettazione» si fa firmare da chi la politica «@test_acceptance» indica (di partenza:
// il responsabile di business del progetto). La richiesta si ancora al progetto del ciclo e si apre solo
// con i criteri di uscita soddisfatti. Se dopo la firma cambia un esito del ciclo, la firma decade.

// Stati dell'accettazione.
const (
	AcceptNone      = "none"
	AcceptRequested = "requested"
	AcceptSigned    = "signed"
	AcceptRejected  = "rejected"

	// SubjectAcceptance è il soggetto delle richieste di approvazione dell'accettazione.
	SubjectAcceptance = "test_acceptance"
	// StageAcceptance è la politica che dice chi firma (Configurazione → Chi approva).
	StageAcceptance = "@test_acceptance"

	acceptanceRole = "business_owner"
)

// SetApprovals collega il motore delle approvazioni: la reazione all'esito e la separazione dei compiti.
func (s *Service) SetApprovals(ap *approval.Service) {
	s.ap = ap
	if ap != nil {
		ap.OnClose(SubjectAcceptance, s.closeAcceptance)
		ap.SeparateRequester(SubjectAcceptance)
	}
}

// defaultAcceptancePolicy: firma il responsabile di business del progetto.
func defaultAcceptancePolicy() approval.Policy {
	return approval.Policy{Rules: []approval.Rule{{Steps: []approval.Step{{Approvers: []approval.Approver{{Role: acceptanceRole}}}}}}}
}

// AcceptanceView è lo stato dell'accettazione nel ciclo.
type AcceptanceView struct {
	Status    string  `json:"status"`
	SignedBy  *string `json:"signed_by"`
	SignedAt  *string `json:"signed_at"`
	Note      string  `json:"note"`
	RequestID *string `json:"request_id"`
	// CanRequest: l'attore può chiedere ora l'accettazione. Why dice perché non (project, kind, status, criteria, permission).
	CanRequest bool   `json:"can_request"`
	Why        string `json:"why,omitempty"`
	// StepID: il passo da firmare, se l'attore può deciderlo (per il pulsante «Firma» nel ciclo).
	StepID *string `json:"step_id,omitempty"`
}

// acceptanceOf compone lo stato dell'accettazione del ciclo per l'attore.
func (s *Service) acceptanceOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *CycleView) (*AcceptanceView, error) {
	var a AcceptanceView
	var by *string
	var at *time.Time
	var req *string
	err := tx.QueryRow(ctx, `select s.acceptance_status, m.display_name, s.acceptance_signed_at, s.acceptance_note, s.acceptance_request_id::text
		from test_sets s left join members m on m.tenant_id = s.tenant_id and m.id = s.acceptance_signed_by where s.id::text = $1`, v.ID).
		Scan(&a.Status, &by, &at, &a.Note, &req)
	if err != nil {
		return nil, err
	}
	a.SignedBy, a.RequestID = by, req
	if at != nil {
		x := at.Format(time.RFC3339)
		a.SignedAt = &x
	}
	a.Why = s.whyNotRequest(ctx, tx, actor, v, a.Status)
	a.CanRequest = a.Why == ""
	if a.Status == AcceptRequested && req != nil && actor.MemberID != "" {
		var step *string
		if err := tx.QueryRow(ctx, `select (select st.id::text from approval_steps st join approval_step_assignees x on x.step_id = st.id
				where st.request_id::text = $1 and st.decision = 'pending' and (x.member_id = $2 or $3)
				order by st.ordinal limit 1)`, *req, actor.MemberID, engine.ActsAsAdmin(actor)).Scan(&step); err != nil {
			return nil, err
		}
		a.StepID = step
	}
	return &a, nil
}

// whyNotRequest: il primo motivo per cui l'accettazione non si può chiedere adesso; vuoto se si può.
func (s *Service) whyNotRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *CycleView, status string) string {
	switch {
	case v.Origin != "native":
		return "imported"
	case sqlval.Deref(v.Kind) != KindAcceptance:
		return "kind"
	case v.Project == nil:
		return "project"
	case status == AcceptRequested:
		return "requested"
	case status == AcceptSigned:
		return "signed"
	case v.Counts.Planned == 0:
		return "empty"
	}
	if !actor.Has(PermWrite) {
		ok, err := engine.HasRole(ctx, tx, v.Project.ID, actor.MemberID, []string{"project_manager"})
		if err != nil || !ok {
			return "permission"
		}
	}
	return ""
}

// RequestAcceptance chiede la firma del business sul ciclo di accettazione (testing.write o PM del progetto).
func (s *Service) RequestAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string) (*CycleView, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	if s.ap == nil {
		return nil, engine.InvalidCode("validation.testing.acceptance_off", "approval", "le approvazioni non sono attive in questa organizzazione")
	}
	var locked string
	if err := tx.QueryRow(ctx, `select id::text from test_sets where id::text = $1 for update`, cycleID).Scan(&locked); errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("cycle", "", "ciclo inesistente")
	} else if err != nil {
		return nil, err
	}
	v, err := s.cycleRow(ctx, tx, cycleID)
	if err != nil {
		return nil, err
	}
	var status string
	if err := tx.QueryRow(ctx, `select acceptance_status from test_sets where id = $1`, v.ID).Scan(&status); err != nil {
		return nil, err
	}
	switch why := s.whyNotRequest(ctx, tx, actor, v, status); why {
	case "":
	case "permission":
		return nil, engine.ErrForbidden
	case "project":
		return nil, engine.InvalidCode("validation.testing.acceptance_project", "project", "per chiedere l'accettazione il ciclo deve appartenere a un progetto")
	case "kind":
		return nil, engine.InvalidCode("validation.testing.acceptance_kind", "kind", "l'accettazione si chiede solo per i cicli di tipo accettazione")
	case "requested":
		return nil, engine.Duplicate("acceptance", "l'accettazione è già stata chiesta: aspetta la decisione")
	case "signed":
		return nil, engine.InvalidCode("validation.testing.acceptance_signed", "acceptance", "il ciclo è già firmato")
	case "empty":
		return nil, engine.InvalidCode("validation.testing.acceptance_empty", "cycle", "il ciclo non ha nessun caso pianificato")
	default:
		return nil, engine.InvalidCode("validation.testing.acceptance_kind", "cycle", "l'accettazione non si può chiedere per questo ciclo")
	}
	exit, err := s.CycleExit(ctx, tx, v.ID)
	if err != nil {
		return nil, err
	}
	ready, err := conditionReady(ctx, tx, v.ID, exit)
	if err != nil {
		return nil, err
	}
	if !ready {
		if exit.Met {
			return nil, planError(ctx)
		}
		return nil, engine.InvalidParams("validation.testing.exit_not_met", "criteria", map[string]any{"lines": exit.UnmetText()},
			"i criteri di uscita non sono soddisfatti: %s", exit.UnmetText())
	}
	project, err := s.eng.Get(ctx, tx, actor, v.Project.ID)
	if err != nil {
		return nil, err
	}
	if _, err := approval.EnsureStagePolicy(ctx, tx, StageAcceptance, defaultAcceptancePolicy()); err != nil {
		return nil, err
	}
	label := i18n.Tc(ctx, "testing.acceptance.label", i18n.P{"cycle": v.Name})
	rq, err := s.openAcceptance(ctx, tx, actor, project, v.ID, label)
	if err != nil {
		return nil, err
	}
	if rq == "" {
		return nil, engine.InvalidCode("validation.testing.acceptance_no_approvers", "approval", "nessuno è indicato per firmare l'accettazione: configuralo in Chi approva")
	}
	if _, err := tx.Exec(ctx, `update test_sets set acceptance_status = 'requested', acceptance_request_id = $2, acceptance_signed_by = null, acceptance_snapshot=null, acceptance_snapshot_at=null,
			acceptance_signed_at = null, acceptance_note = '', updated_at = now() where id = $1`, v.ID, rq); err != nil {
		return nil, err
	}
	if err := s.SnapshotAcceptance(ctx, tx, v.ID, rq); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, project.ID, actor.MemberID, "test", "acceptance_requested", map[string]any{"cycle": v.Name, "cycle_id": v.ID}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.acceptance.request", EntityType: "test_cycle", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"project": project.Key, "approval": rq}}); err != nil {
		return nil, err
	}
	return s.Cycle(ctx, tx, actor, v.ID)
}

// closeAcceptance applica l'esito dell'approvazione al ciclo.
func (s *Service) closeAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	var id, name string
	var projectID *string
	err := tx.QueryRow(ctx, `select id::text, name, project_element_id::text from test_sets where acceptance_request_id::text = $1 for update`, requestID).Scan(&id, &name, &projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Quello che c'era quando si è deciso: se la richiesta non aveva una fotografia (richieste di prima), la si prende ora,
	// prima di cambiare lo stato, così la pagina di firma dice poi «al momento della firma».
	if outcome != "cancelled" {
		var has bool
		if err := tx.QueryRow(ctx, `select acceptance_snapshot is not null from test_sets where id = $1`, id).Scan(&has); err != nil {
			return err
		}
		if !has {
			if err := s.SnapshotAcceptance(ctx, tx, id, requestID); err != nil {
				return err
			}
		}
	}
	status, field := AcceptRejected, "acceptance_rejected"
	switch outcome {
	case "approved", "approved_with_conditions":
		status, field = AcceptSigned, "acceptance_signed"
	case "cancelled":
		status, field = AcceptNone, "acceptance_withdrawn"
	}
	if status == AcceptSigned {
		if err := s.verifyDecision(ctx, tx, id, requestID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `update test_sets set acceptance_status = 'signed', acceptance_signed_by = $2, acceptance_signed_at = now(),
			acceptance_note = left($3, 4000), updated_at = now() where id = $1`, id, sqlval.Nullable(actor.MemberID), comment)
	} else {
		_, err = tx.Exec(ctx, `update test_sets set acceptance_status = $2, acceptance_signed_by = null, acceptance_signed_at = null,
			acceptance_note = left($3, 4000), updated_at = now() where id = $1`, id, status, comment)
	}
	if err != nil {
		return err
	}
	if projectID != nil {
		if err := engine.AddActivity(ctx, tx, *projectID, actor.MemberID, "test", field, map[string]any{"cycle": name, "cycle_id": id, "comment": comment}, nil); err != nil {
			return err
		}
	}
	action := "testing.acceptance." + map[string]string{AcceptSigned: "signed", AcceptRejected: "rejected", AcceptNone: "withdrawn"}[status]
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "test_cycle", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"outcome": outcome}})
}

// decayAcceptance: dopo la firma (o la richiesta) cambia un esito del ciclo, e la firma non vale più.
// La richiesta ancora in attesa si annulla; il ciclo torna senza accettazione.
func (s *Service) decayAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID, caseKey string) error {
	var status, name string
	var rq, projectID *string
	err := tx.QueryRow(ctx, `select acceptance_status, name, acceptance_request_id::text, project_element_id::text from test_sets where id::text = $1 for update`, cycleID).
		Scan(&status, &name, &rq, &projectID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != AcceptRequested && status != AcceptSigned) {
		return nil
	}
	if err != nil {
		return err
	}
	if status == AcceptRequested && rq != nil {
		if _, err := tx.Exec(ctx, `update approval_requests set status = 'cancelled', closed_at = now() where id::text = $1 and status = 'pending'`, *rq); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update approval_steps set decision = 'skipped' where request_id::text = $1 and decision = 'pending'`, *rq); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `select approval_refresh_assignees($1::uuid)`, *rq); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update test_sets set acceptance_status = 'none', acceptance_signed_by = null, acceptance_signed_at = null,
		acceptance_note = '', updated_at = now() where id::text = $1`, cycleID); err != nil {
		return err
	}
	var anchor string
	err = tx.QueryRow(ctx, `select p.anchor_id::text from acceptance_targets t join acceptance_plans p on p.anchor_id=t.anchor_id
 where t.mandatory and t.cycle_id=$1 and p.anchor_id<>t.cycle_id and num_nonnulls(p.final_body_id,p.final_member_id)>0 limit 1`, cycleID).Scan(&anchor)
	if err == nil {
		if err = s.decayAcceptance(ctx, tx, actor, anchor, caseKey); err != nil {
			return err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if projectID != nil {
		if err := engine.AddActivity(ctx, tx, *projectID, actor.MemberID, "test", "acceptance_decayed",
			map[string]any{"cycle": name, "cycle_id": cycleID, "case": caseKey, "was": status}, nil); err != nil {
			return err
		}
	}
	return audit.Append(ctx, tx, audit.Event{Action: "testing.acceptance.decayed", EntityType: "test_cycle", EntityID: cycleID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"case": caseKey, "was": status}})
}

// decayItemCycle fa decadere la firma del ciclo del caso pianificato, dopo un nuovo esito.
func (s *Service) decayItemCycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemID string) error {
	var cycleID, key string
	if err := tx.QueryRow(ctx, `select i.test_set_id::text, coalesce(c.ref, i.test_key) from test_set_items i
		left join elements c on c.tenant_id = i.tenant_id and c.id = i.test_case_id where i.id = $1`, itemID).Scan(&cycleID, &key); err != nil {
		return err
	}
	return s.decayAcceptance(ctx, tx, actor, cycleID, key)
}

// fillAcceptance aggiunge al ciclo i criteri di uscita, l'accettazione e il progetto suggerito.
func (s *Service) fillAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *CycleView) error {
	var err error
	if v.Exit, err = s.CycleExit(ctx, tx, v.ID); err != nil {
		return err
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `select exit_criteria from test_sets where id::text = $1`, v.ID).Scan(&raw); err != nil {
		return err
	}
	if len(raw) > 0 {
		v.ExitCriteria = &ExitCriteria{}
		if err := json.Unmarshal(raw, v.ExitCriteria); err != nil {
			return err
		}
	}
	if v.Acceptance, err = s.acceptanceOf(ctx, tx, actor, v); err != nil {
		return err
	}
	if v.Project == nil && v.Application != nil {
		// Se un solo progetto ha work package su quell'applicazione, lo si propone.
		rows, err := tx.Query(ctx, `select distinct p.id::text, p.ref, p.title from ext_work_package w
			join elements p on p.tenant_id = w.tenant_id and p.id = w.project_id and p.deleted_at is null
				and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
			where w.application_id::text = $1 limit 2`, v.Application.ID)
		if err != nil {
			return err
		}
		found, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Ref, error) {
			var x Ref
			err := r.Scan(&x.ID, &x.Key, &x.Title)
			return x, err
		})
		if err != nil {
			return err
		}
		if len(found) == 1 {
			v.SuggestedProject = &found[0]
		}
	}
	return nil
}
