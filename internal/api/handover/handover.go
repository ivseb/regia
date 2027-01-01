package handover

import (
	"context"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/grc"
	"regia/internal/modules/handover"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// HandoverItem è una cosa che resta alla persona.
type HandoverItem = handover.Item

// Handover è l'elenco completo.
type Handover = handover.List

// HandoverRoutes richiede una sessione amministrativa sia per l’anteprima sia per l’esecuzione del passaggio di consegne.
func (s *Server) HandoverRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/members/{id}/handover", shared.AdminSession(s.adminHandover))
	mux.HandleFunc("POST /api/v1/admin/members/{id}/handover", shared.AdminSession(s.adminHandoverApply))
}

// adminHandover elenca ciò che resta a una persona: i ruoli sugli elementi aperti e, per ogni altro tipo, le voci che le sono assegnate; è l'anteprima del passaggio di consegne.
// Serve una sessione amministrativa.
func (s *Server) adminHandover(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*Handover, error) {
		return handover.Load(r.Context(), tx, r.PathValue("id"))
	})
}

// HandoverInput: a chi passa (To) e quali tipi (Kinds; vuoto = tutti tranne i ruoli).
type HandoverInput struct {
	To     string   `json:"to"`
	Kinds  []string `json:"kinds"`
	Reason string   `json:"reason"`
}

// HandoverResult: quante voci per tipo sono passate e quali sono rimaste alla persona, con il motivo.
type HandoverResult struct {
	Moved map[string]int `json:"moved"`
	Left  []HandoverLeft `json:"left"`
}

// HandoverLeft è una voce che non si può passare alla persona scelta.
type HandoverLeft struct {
	ID     string `json:"id"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// adminHandoverApply passa a un'altra persona attiva (to) ciò che resta a una persona, per i tipi indicati in kinds (vuoto = tutti tranne i ruoli, che si cambiano uno per uno).
// Risponde con quante voci per tipo sono passate e quali sono rimaste (left), con il motivo; senza motivazione ne usa una standard (massimo 500 caratteri) e registra il passaggio nel registro di audit.
func (s *Server) adminHandoverApply(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in HandoverInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*HandoverResult, error) {
		return s.applyHandover(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) applyHandover(ctx context.Context, tx pgx.Tx, actor engine.Actor, from string, in HandoverInput) (*HandoverResult, error) {
	h, err := handover.Load(ctx, tx, from)
	if err != nil {
		return nil, err
	}
	plan, err := planHandover(ctx, tx, h, from, in)
	if err != nil {
		return nil, err
	}
	res := &HandoverResult{Moved: map[string]int{}, Left: []HandoverLeft{}}
	for _, k := range plan.kinds {
		if err := s.moveHandoverKind(ctx, tx, actor, h, plan, k, res); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "member.handover", EntityType: "member", EntityID: from,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		handoverAudit{To: plan.to, ToName: plan.toName, Moved: res.Moved, Reason: plan.reason}); err != nil {
		return nil, err
	}
	return res, nil
}

// handoverPlan raccoglie i dati validati del passaggio, pronti per essere eseguiti.
type handoverPlan struct {
	from, to, toName, reason string
	kinds                    []string
}

// planHandover valida tipi, destinatario e motivazione nello stesso ordine in cui escono gli errori.
func planHandover(ctx context.Context, tx pgx.Tx, h *handover.List, from string, in HandoverInput) (*handoverPlan, error) {
	kinds := in.Kinds
	if len(kinds) == 0 {
		kinds = handover.Kinds[1:]
	}
	for _, k := range kinds {
		if k == handover.KindRole || !slices.Contains(handover.Kinds, k) {
			return nil, engine.InvalidValue("kinds", "tipo non ammesso: %s (i ruoli si cambiano uno per uno)", k)
		}
	}
	to := strings.ToLower(strings.TrimSpace(in.To))
	needsTo := slices.ContainsFunc(kinds, func(k string) bool { return k != handover.KindDelegation })
	var toName string
	if needsTo {
		if !engine.IsUUID(to) || to == from {
			return nil, engine.InvalidCode("validation.handover.to", "to", "scegli un'altra persona attiva a cui passare le consegne")
		}
		var err error
		toName, err = handover.ActiveMemberName(ctx, tx, to)
		if err == pgx.ErrNoRows {
			return nil, engine.InvalidCode("validation.handover.to", "to", "scegli un'altra persona attiva a cui passare le consegne")
		}
		if err != nil {
			return nil, err
		}
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		reason = "Passaggio di consegne da " + h.Member
	}
	if len(reason) > 500 {
		return nil, engine.TooLong("reason", 500, "motivazione troppo lunga")
	}
	return &handoverPlan{from: from, to: to, toName: toName, reason: reason, kinds: kinds}, nil
}

// moveHandoverKind esegue il passaggio di un solo tipo di voce e ne somma il conteggio.
func (s *Server) moveHandoverKind(ctx context.Context, tx pgx.Tx, actor engine.Actor, h *handover.List, plan *handoverPlan, k string, res *HandoverResult) error {
	from, to, reason := plan.from, plan.to, plan.reason
	exec := func(kind string) error {
		n, err := handover.Reassign(ctx, tx, kind, from, to)
		if err != nil {
			return err
		}
		if n > 0 {
			res.Moved[kind] += n
		}
		return nil
	}
	var err error
	switch k {
	case handover.KindControl:
		err = s.moveControls(ctx, tx, actor, h, to, res, exec)
	case handover.KindBody:
		// Presidente e segretario passano alla persona nuova; il membro passa con lo stesso diritto di voto
		// (se la persona nuova già siede nell'organo il voto resta quello più ampio). Il presidente è sempre
		// membro votante dell'organo.
		err = handover.MoveBodies(ctx, tx, from, to)
		for _, it := range h.Items {
			if it.Kind == handover.KindBody {
				res.Moved[k]++
			}
		}
	case handover.KindTeam, handover.KindSpace, handover.KindUnit, handover.KindTest, handover.KindAuditRequest:
		err = exec(k)
	case handover.KindAssignment:
		var n int
		if n, err = handover.MoveAssignments(ctx, tx, from, to, actor.MemberID, reason); err == nil && n > 0 {
			res.Moved[k] += n
		}
	case handover.KindConfig:
		var n int
		if n, err = handover.MoveConfigOwners(ctx, tx, from, to, actor.MemberID, reason); err == nil {
			res.Moved[k] += n
		}
	case handover.KindApproval, handover.KindDelegation:
		err = s.moveApprovals(ctx, tx, actor, h, plan, k, res)
	case handover.KindWork, handover.KindCondition:
		err = s.moveOneByOne(ctx, tx, actor, h, plan, k, res)
	case handover.KindFinding:
		err = s.moveFindings(ctx, tx, actor, h, plan, res)
	}
	return err
}

// moveApprovals passa le approvazioni alla persona nuova, o revoca le deleghe, una voce alla volta.
func (s *Server) moveApprovals(ctx context.Context, tx pgx.Tx, actor engine.Actor, h *handover.List, plan *handoverPlan, k string, res *HandoverResult) error {
	for _, it := range h.Items {
		if it.Kind != k {
			continue
		}
		var err error
		if k == handover.KindApproval {
			err = s.Approvals.Reassign(ctx, tx, actor, it.ID, plan.to, plan.reason)
		} else {
			err = s.Approvals.RevokeDelegation(ctx, tx, actor, "", it.ID)
		}
		if err != nil {
			return err
		}
		res.Moved[k]++
	}
	return nil
}

// moveControls passa i controlli dal modulo, così responsabile e ruolo «control_owner» restano allineati.
func (s *Server) moveControls(ctx context.Context, tx pgx.Tx, actor engine.Actor, h *handover.List, to string, res *HandoverResult, exec func(string) error) error {
	var err error
	for _, it := range h.Items {
		if it.Kind != handover.KindControl {
			continue
		}
		if s.GRC == nil {
			err = exec(handover.KindControl)
			break
		}
		if _, err = s.GRC.UpdateControl(ctx, tx, actor, it.ID, grc.ControlUpdate{OwnerID: &to}); err != nil {
			break
		}
		res.Moved[handover.KindControl]++
	}
	return err
}

// handoverAudit è il contenuto del registro per il passaggio di consegne.
type handoverAudit struct {
	To     string         `json:"to"`
	ToName string         `json:"to_name"`
	Moved  map[string]int `json:"moved"`
	Reason string         `json:"reason"`
}
