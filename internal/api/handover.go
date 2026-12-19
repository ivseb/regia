package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc"
	"regia/internal/modules/handover"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// Passaggio di consegne prima della sospensione.
//
// Quando una persona lascia l'azienda l'amministratore la sospende. Prima Regia mostra cosa
// resterebbe senza responsabile: i ruoli sugli elementi aperti (sponsor, PM, titolare del
// rischio...), i controlli di cui è responsabile, i passi di approvazione che aspettano lei, i
// team, gli spazi, le unità organizzative e i team valutatori che guida, le deleghe della
// configurazione e le sostituzioni in cui è il sostituto. Nello stesso passo si passa tutto a
// un'altra persona.
//
//	GET  /api/v1/admin/members/{id}/handover   l'elenco
//	POST /api/v1/admin/members/{id}/handover   {to, kinds, reason}: riassegna (tranne i ruoli)
//
// I ruoli sugli elementi li cambia l'interfaccia con l'editor dei ruoli, una riga per volta
// (PUT /api/v1/elements/{ref}/stakeholders/{role}): valgono le sue regole (PM, richieste
// riservate). I passi di approvazione passano da approval.Service.Reassign, le sostituzioni da
// RevokeDelegation: storia, avvisi e audit restano quelli di sempre.

// HandoverItem è una cosa che resta alla persona.
type HandoverItem = handover.Item

// Handover è l'elenco completo.
type Handover = handover.List

func (s *Server) handoverRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/members/{id}/handover", adminSession(s.adminHandover))
	mux.HandleFunc("POST /api/v1/admin/members/{id}/handover", adminSession(s.adminHandoverApply))
}

func (s *Server) adminHandover(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*Handover, error) {
		return handover.Load(r.Context(), tx, r.PathValue("id"))
	})
}

// HandoverInput: a chi passa (To) e quali tipi (Kinds; vuoto = tutti tranne i ruoli).
type HandoverInput struct {
	To     string   `json:"to"`
	Kinds  []string `json:"kinds"`
	Reason string   `json:"reason"`
}

// HandoverResult: quante voci per tipo sono passate.
type HandoverResult struct {
	Moved map[string]int `json:"moved"`
}

func (s *Server) adminHandoverApply(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in HandoverInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*HandoverResult, error) {
		return s.applyHandover(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) applyHandover(ctx context.Context, tx pgx.Tx, actor engine.Actor, from string, in HandoverInput) (*HandoverResult, error) {
	h, err := handover.Load(ctx, tx, from)
	if err != nil {
		return nil, err
	}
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
	res := &HandoverResult{Moved: map[string]int{}}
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
	for _, k := range kinds {
		switch k {
		case handover.KindControl:
			// Dal modulo: responsabile del controllo e ruolo «control_owner» restano allineati.
			for _, it := range h.Items {
				if it.Kind != handover.KindControl {
					continue
				}
				if s.grc == nil {
					err = exec(k)
					break
				}
				if _, err = s.grc.UpdateControl(ctx, tx, actor, it.ID, grc.ControlUpdate{OwnerID: &to}); err != nil {
					break
				}
				res.Moved[k]++
			}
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
		case handover.KindTeam:
			err = exec(k)
		case handover.KindSpace:
			err = exec(k)
		case handover.KindUnit:
			err = exec(k)
		case handover.KindAssignment:
			var n int
			if n, err = handover.MoveAssignments(ctx, tx, from, to, actor.MemberID, reason); err == nil && n > 0 {
				res.Moved[k] += n
			}
		case handover.KindReviewTeam:
			err = exec(k)
		case handover.KindConfig:
			var n int
			if n, err = handover.MoveConfigOwners(ctx, tx, from, to, actor.MemberID, reason); err == nil {
				res.Moved[k] += n
			}
		case handover.KindApproval:
			for _, it := range h.Items {
				if it.Kind != handover.KindApproval {
					continue
				}
				if err = s.approvals.Reassign(ctx, tx, actor, it.ID, to, reason); err != nil {
					break
				}
				res.Moved[k]++
			}
		case handover.KindDelegation:
			for _, it := range h.Items {
				if it.Kind != handover.KindDelegation {
					continue
				}
				if err = s.approvals.RevokeDelegation(ctx, tx, actor, "", it.ID); err != nil {
					break
				}
				res.Moved[k]++
			}
		}
		if err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "member.handover", EntityType: "member", EntityID: from,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"to": to, "to_name": toName, "moved": res.Moved, "reason": reason}}); err != nil {
		return nil, err
	}
	return res, nil
}
