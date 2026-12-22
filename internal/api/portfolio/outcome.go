package portfolio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// CloseValue chiude la verifica del beneficio quando l'approvazione si conclude (registrata in server.go).
var CloseValue = portfolio.CloseValue

type outcomeInput struct {
	Action     string   `json:"action"`
	Metric     string   `json:"metric"`
	Unit       string   `json:"unit"`
	Owner      string   `json:"owner"`
	Source     string   `json:"source"`
	Baseline   *float64 `json:"baseline"`
	Target     *float64 `json:"target"`
	Start      string   `json:"start"`
	Revision   int      `json:"revision"`
	Checkpoint int      `json:"checkpoint"`
	Actual     *float64 `json:"actual"`
	Evidence   string   `json:"evidence"`
	Decision   string   `json:"decision"`
}

// outcome legge (GET) o aggiorna (POST) il piano e la verifica del beneficio di una richiesta.
// Con POST il campo action sceglie tra plan (piano del beneficio, solo amministratore o sponsor), measure (misurazione) e decide (decisione dello sponsor).
func (s *Server) outcome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	a := shared.ActorOf(r, p)
	write := r.Method == http.MethodPost
	var in outcomeInput
	if write && !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, !write, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !a.Has(rbac.ElementRead) {
			return nil, engine.ErrForbidden
		}
		el, err := s.Engine.Get(ctx, tx, a, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if el.TypeKey != "business_request" || el.Key == "" {
			return nil, engine.ErrNotFound
		}
		if write {
			if err = portfolio.LockRequest(ctx, tx, el.ID); err != nil {
				return nil, err
			}
		}
		sponsor, production, err := portfolio.SponsorAndProduction(ctx, tx, a.MemberID, el.ID)
		if err != nil {
			return nil, err
		}
		admin := a.Has(rbac.PortfolioAdmin) || engine.ActsAsAdmin(a)
		rules, e := rbac.Governance(ctx, tx)
		if e != nil {
			return nil, e
		}
		if write {
			if err = s.saveOutcome(ctx, tx, a, el, in, admin, sponsor, production, rules.Benefits); err != nil {
				return nil, err
			}
		}
		plan, err := portfolio.ValuePlanJSON(ctx, tx, el.ID, production, a.MemberID)
		if err != nil {
			return nil, err
		}
		var obj any
		if len(plan) > 0 {
			if err = json.Unmarshal(plan, &obj); err != nil {
				return nil, err
			}
		}
		return outcomeView{Plan: obj, Production: production, Created: el.CreatedAt, CanPlan: admin || sponsor, Formal: rules.Benefits, Office: engine.ActsAsAdmin(a), CanDecide: sponsor || engine.ActsAsAdmin(a), Admin: admin}, nil
	})
}

// planOutcome fissa il piano del beneficio (indicatore, fonte, responsabile, valore iniziale e obiettivo) e la data di esercizio da cui si misura; solo amministratore o sponsor.
func planOutcome(ctx context.Context, tx pgx.Tx, id string, in outcomeInput, admin, sponsor bool, prod *string) error {
	if !admin && !sponsor {
		return engine.ErrForbidden
	}
	if strings.TrimSpace(in.Metric) == "" || strings.TrimSpace(in.Unit) == "" || strings.TrimSpace(in.Source) == "" || !engine.IsUUID(in.Owner) || in.Baseline == nil || in.Target == nil || *in.Target == *in.Baseline {
		return engine.Invalid("value", "specifica indicatore, fonte, responsabile e obiettivo diverso dal valore iniziale")
	}
	start := prod
	origin := "production"
	if in.Start != "" && (prod == nil || *prod != in.Start) {
		day, err := time.Parse(time.DateOnly, in.Start)
		if err != nil || day.After(time.Now()) {
			return engine.Invalid("start", "indica una data di esercizio effettiva")
		}
		start = &in.Start
		origin = "manual"
	}
	changed, err := portfolio.SaveValuePlan(ctx, tx, id, portfolio.ValuePlan{Metric: in.Metric, Unit: in.Unit, Source: in.Source,
		Baseline: in.Baseline, Target: in.Target, Owner: in.Owner, Start: start, Origin: origin, Revision: in.Revision})
	if err != nil {
		return err
	}
	if changed != 1 {
		return engine.Invalid("revision", "piano aggiornato o già misurato, verifica anche il responsabile")
	}
	return nil
}

// measureOutcome registra la misura a 30, 60 o 90 giorni e, se la verifica è formale, apre l'approvazione dello sponsor.
func (s *Server) measureOutcome(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, in outcomeInput, admin bool, prod *string, formal bool) error {
	id := el.ID
	if in.Checkpoint != 30 && in.Checkpoint != 60 && in.Checkpoint != 90 || in.Actual == nil || strings.TrimSpace(in.Evidence) == "" {
		return engine.Invalid("actual", "indica risultato e riscontro")
	}
	recorded, err := portfolio.RecordObservation(ctx, tx, id, in.Checkpoint, in.Actual, in.Evidence, a.MemberID, admin, in.Revision, prod)
	if err != nil {
		return err
	}
	if recorded != 1 {
		return engine.Invalid("actual", "verifica non disponibile per questo responsabile, data o revisione")
	}
	if err = portfolio.StartValuePlanAt(ctx, tx, id, prod); err != nil {
		return err
	}
	if formal {
		if s.Approvals == nil {
			return engine.Invalid("approval", "Motore di approvazione non disponibile")
		}
		ids, _, err := engine.RoleHolders(ctx, tx, id, []string{"sponsor"})
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			rule := approval.Rule{Steps: []approval.Step{{Mode: approval.ModeAny, Approvers: []approval.Approver{{Role: "sponsor"}}}}}
			req, e := s.Approvals.OpenSubjectRule(ctx, tx, a, el, "value_review", fmt.Sprintf("Verifica del beneficio · %d giorni", in.Checkpoint), 0, rule)
			if e != nil {
				return e
			}
			if e = portfolio.LinkObservationApproval(ctx, tx, id, in.Checkpoint, req); e != nil {
				return e
			}
		} else if !engine.ActsAsAdmin(a) {
			return engine.Invalid("sponsor", "Serve uno sponsor attivo per la verifica del beneficio")
		}
	}
	return nil
}

// decideOutcome registra la decisione dello sponsor su una misura; l'amministratore decide in sua vece, con motivazione nel registro.
func decideOutcome(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in outcomeInput, sponsor bool) error {
	if !sponsor && !engine.ActsAsAdmin(a) {
		return engine.ErrForbidden
	}
	if strings.TrimSpace(in.Decision) == "" {
		return engine.Required("decision", "indica la decisione")
	}
	personal, managed, err := portfolio.ObservationState(ctx, tx, id, in.Checkpoint, a.MemberID)
	if err != nil {
		return err
	}
	if managed {
		return engine.Invalid("approval", "Completa la verifica in Approvazioni")
	}
	if personal || !sponsor {
		if !engine.ActsAsAdmin(a) {
			return engine.ErrForbidden
		}
		if e := engine.RecordByAdmin(ctx, tx, a, engine.ByAdmin{Action: "portfolio.value.decide", ElementID: id, NeedReason: true, Reason: in.Decision}); e != nil {
			return e
		}
	}
	decided, err := portfolio.DecideObservation(ctx, tx, id, in.Checkpoint, in.Decision, a.MemberID)
	if err != nil {
		return err
	}
	if decided != 1 {
		return engine.Invalid("decision", "misurazione non trovata o già valutata")
	}
	return nil
}

func (s *Server) saveOutcome(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, in outcomeInput, admin, sponsor bool, prod *string, formal bool) error {
	id := el.ID
	for _, v := range []string{in.Metric, in.Unit, in.Source, in.Evidence, in.Decision} {
		if len([]rune(v)) > 500 {
			return engine.Invalid("value", "massimo 500 caratteri per campo")
		}
	}
	if a.MemberID == "" {
		return engine.ErrForbidden
	}
	switch in.Action {
	case "plan":
		if err := planOutcome(ctx, tx, id, in, admin, sponsor, prod); err != nil {
			return err
		}
	case "measure":
		if err := s.measureOutcome(ctx, tx, a, el, in, admin, prod, formal); err != nil {
			return err
		}
	case "decide":
		if err := decideOutcome(ctx, tx, a, id, in, sponsor); err != nil {
			return err
		}
	default:
		return engine.Invalid("action", "azione non prevista")
	}
	return appendOutcomeAudit(ctx, tx, a, id, in)
}

// myCheckpoints elenca le verifiche del beneficio in scadenza per la persona che chiama, limitate alle richieste che può leggere.
func (s *Server) myCheckpoints(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	a := shared.ActorOf(r, p)
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		// Le verifiche sono della persona, e le richieste passano dal perimetro di lettura (RLS).
		if !a.HasSomewhere(rbac.ElementRead) {
			return nil, engine.ErrForbidden
		}
		items, err := portfolio.MyCheckpoints(ctx, tx, a.MemberID)
		if err != nil {
			return nil, err
		}
		out := []portfolio.CheckpointReminder{}
		for _, it := range items {
			ok, err := s.Engine.CanRead(ctx, tx, a, it.ID)
			if err != nil {
				return nil, err
			}
			if ok {
				out = append(out, it)
			}
		}
		return checkpointList{Items: out}, nil
	})
}
