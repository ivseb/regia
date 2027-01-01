package responsibilities

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/responsibilities"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

type mandateInput struct {
	Action   string     `json:"action"`
	Rules    rbac.Rules `json:"rules"`
	Revision int        `json:"revision"`
	ID       string     `json:"id"`
	Note     string     `json:"note"`
}

// I dati riguardano il solo tenant selezionato. Nessun potere di piattaforma è implicito.
func (s *Server) responsibilities(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	a := shared.ActorOf(r, p)
	write := r.Method == http.MethodPost
	var in mandateInput
	if write && !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantRawJSON[responsibilities.OrganizationView](s.State, w, r, p, !write, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
		if !engine.ActsAsAdmin(a) {
			return nil, engine.ErrForbidden
		}
		if write {
			if err := setMandates(ctx, tx, a, in); err != nil {
				return nil, err
			}
		}
		return responsibilities.Organization(ctx, tx, a.MemberID)
	})
}

func setMandates(ctx context.Context, tx pgx.Tx, a engine.Actor, in mandateInput) error {
	in.Note = strings.TrimSpace(in.Note)
	if in.Note == "" || len([]rune(in.Note)) > 1000 {
		return engine.Invalid("note", "Indica la motivazione entro 1.000 caratteri")
	}
	ev := audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, EntityType: "responsibilities"}
	payload := mandateAudit{Note: in.Note}
	switch in.Action {
	case "rules":
		ev.Action = "responsibilities.rules"
		old, err := rbac.Governance(ctx, tx)
		if err != nil {
			return err
		}
		payload.Before, payload.After = &old, &in.Rules
		changed, err := responsibilities.SaveRules(ctx, tx, in.Rules, in.Revision)
		if err != nil {
			return err
		}
		if changed != 1 {
			return engine.Invalid("revision", "Le regole sono cambiate. Aggiorna la scheda prima di confermare.")
		}
		if err = engine.QueueAdminReview(ctx, tx, a, ev.Action, "", in.Note); err != nil {
			return err
		}
	case "review":
		ev.Action = "responsibilities.review"
		reviewed, err := responsibilities.ReviewDone(ctx, tx, a.MemberID, in.Note, in.ID)
		if err != nil {
			return err
		}
		if reviewed != 1 {
			return engine.Invalid("review", "Il riesame richiede un’altra persona e una voce ancora aperta")
		}
		ev.EntityID = in.ID
	case "tom":
		ev.Action = "responsibilities.tom"
		if err := responsibilities.ApplyOperatingModelRoles(ctx, tx); err != nil {
			return err
		}
		if err := engine.QueueAdminReview(ctx, tx, a, ev.Action, "", in.Note); err != nil {
			return err
		}
	default:
		return engine.Invalid("action", "Operazione non prevista")
	}
	return audit.AppendPayload(ctx, tx, ev, payload)
}

// mandateAudit è il contenuto del registro: prima e dopo ci sono solo per le regole.
type mandateAudit struct {
	Note   string      `json:"note"`
	Before *rbac.Rules `json:"before,omitempty"`
	After  *rbac.Rules `json:"after,omitempty"`
}
