package architecture

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

func operational(kind string) bool { return kind != "none" && kind != "verify" && kind != "pending" }

func decisionNote(kind string, note *string) error {
	if (kind == "none" || kind == "verify") && (note == nil || strings.TrimSpace(*note) == "") {
		return engine.InvalidValue("technical_note", "indica il motivo dell’esclusione o la verifica richiesta")
	}
	return nil
}

func nonDeliveryInput(in ImpactInput) error {
	if len(in.DependsOn) > 0 || (in.EffortDays != nil && *in.EffortDays > 0) || (in.CostCents != nil && *in.CostCents > 0) {
		return engine.InvalidValue("change_kind", "solo un intervento operativo può avere stime e dipendenze di piano")
	}
	return nil
}

// authorizeImpactUpdate verifica che l'attore possa modificare l'analisi e restituisce la richiesta.
func (s *Service) authorizeImpactUpdate(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID string) (*engine.Element, error) {
	cur, err := s.ImpactView(ctx, tx, impactID)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, engine.ErrNotFound
	}
	req, err := s.request(ctx, tx, actor, cur.RequestID)
	if err != nil {
		return nil, err
	}
	ok, err := s.canAnalyse(ctx, tx, actor, req)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Il referente del team può correggere la stima del suo perimetro.
		if ok, err = engine.HasRole(ctx, tx, impactID, actor.MemberID, []string{"team_lead", "technical_analyst"}); err != nil || !ok {
			return nil, firstErr(err, engine.ErrForbidden)
		}
	}
	return req, nil
}

// makeImpactNonOperational controlla e prepara l'input di un'area che non prevede intervento: niente stime né dipendenze.
func (s *Service) makeImpactNonOperational(ctx context.Context, tx pgx.Tx, impactID, requestID string, cur *Impact, kind string, changed bool, in *ImpactInput) error {
	if changed || in.TechnicalNote != nil {
		if err := decisionNote(kind, in.TechnicalNote); err != nil {
			return err
		}
	}
	if err := nonDeliveryInput(*in); err != nil {
		return err
	}
	if changed && operational(cur.ChangeKind) {
		linked, err := archsql.New(tx).ImpactHasDependents(ctx, archsql.ImpactHasDependentsParams{ImpactID: impactID, RequestID: requestID})
		if err != nil {
			return err
		}
		if linked {
			return engine.InvalidValue("depends_on", "rivedi prima le attività che dipendono da questo impatto")
		}
	}
	in.DependsOn = []string{}
	in.EffortDays = nil
	in.CostCents = nil
	in.Clear = []string{"estimate_effort_days", "estimate_cost_cents"}
	return nil
}

// clearableEstimates tiene le stime da togliere che esistono e che il processo consente di togliere.
// Una stima che il processo dell'impatto chiede per una fase già raggiunta si cambia, non si toglie.
func (s *Service) clearableEstimates(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID string, cur *Impact, names []string) ([]string, error) {
	clear := []string{}
	for _, name := range names {
		had, label, fact := cur.EffortDays != nil, "Stima in giornate", "person_days"
		if name == "estimate_cost_cents" {
			had, label, fact = cur.CostCents != nil, "Stima di costo", "cost"
		}
		if !had {
			continue
		}
		el, err := s.eng.Get(ctx, tx, actor, impactID)
		if err != nil {
			return nil, err
		}
		if err := s.eng.CheckClear(ctx, tx, actor, el, fact, label, fact); err != nil {
			return nil, err
		}
		clear = append(clear, name)
	}
	return clear, nil
}

// changesPlanScope dice se la modifica cambia team o dipendenze rispetto all'analisi attuale.
func (in ImpactInput) changesPlanScope(cur *Impact) bool {
	return in.TeamID != nil || (in.DependsOn != nil && !slices.Equal(in.DependsOn, cur.DependsOn))
}

// writeImpactUpdate scrive la modifica dell'analisi: riga, date, referente del team, dipendenze, versione, attività e traccia.
func (s *Service) writeImpactUpdate(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID string, req *engine.Element, cur *Impact, kind string, clear []string, in ImpactInput) error {
	q := archsql.New(tx)
	if err := q.UpdateImpact(ctx, archsql.UpdateImpactParams{ElementID: impactID, SetTeam: in.TeamID != nil,
		TeamID: optionalNonBlank(sqlval.Deref(in.TeamID)), ChangeKind: in.ChangeKind, TechnicalNote: in.TechnicalNote,
		EffortDays: in.EffortDays, CostCents: in.CostCents, Clear: clear}); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
		}
		return err
	}
	if !operational(kind) {
		if err := clearScheduleOfArea(ctx, q, impactID, req.ID); err != nil {
			return err
		}
	}
	if in.TeamID != nil {
		if err := setTeamLead(ctx, tx, actor, impactID, in.TeamID); err != nil {
			return err
		}
	}
	if in.DependsOn != nil {
		if err := q.DeleteDependsOn(ctx, impactID); err != nil {
			return err
		}
		if err := s.setDependencies(ctx, tx, actor, cur.RequestID, impactID, in.DependsOn); err != nil {
			return err
		}
	}
	if err := q.BumpElementVersion(ctx, archsql.BumpElementVersionParams{ID: impactID, MemberID: optionalNonBlank(actor.MemberID)}); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, impactID, actor.MemberID, "field", "impact", in, nil); err != nil {
		return err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "impact.update", EntityType: ImpactType, EntityID: impactID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return err
	}
	return nil
}

// UpdateImpact modifica i dati dell'analisi tecnica. Le dipendenze indicate sostituiscono le precedenti.
func (s *Service) UpdateImpact(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID string, in ImpactInput) (*Impact, error) {
	req, err := s.authorizeImpactUpdate(ctx, tx, actor, impactID)
	if err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if err := lockRequestAreas(ctx, tx, req.ID); err != nil {
		return nil, err
	}
	cur, err := s.ImpactView(ctx, tx, impactID)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, engine.ErrNotFound
	}
	kind := cur.ChangeKind
	if in.ChangeKind != nil {
		kind = *in.ChangeKind
	}
	changed := kind != cur.ChangeKind
	if changed || in.changesPlanScope(cur) {
		if err := s.eng.CheckContent(ctx, tx, actor, req); err != nil {
			return nil, err
		}
	}
	if !operational(kind) {
		if err := s.makeImpactNonOperational(ctx, tx, impactID, req.ID, cur, kind, changed, &in); err != nil {
			return nil, err
		}
	}
	clear, err := s.clearableEstimates(ctx, tx, actor, impactID, cur, in.Clear)
	if err != nil {
		return nil, err
	}
	if err := s.writeImpactUpdate(ctx, tx, actor, impactID, req, cur, kind, clear, in); err != nil {
		return nil, err
	}
	return s.ImpactView(ctx, tx, impactID)
}
