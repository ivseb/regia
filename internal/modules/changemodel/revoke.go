package changemodel

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/changemodel/internal/changemodelsql"
	"regia/internal/modules/governance"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

func init() {
	i18n.RegisterPhrases([][2]string{
		{"L'incidente {inc} è stato collegato al change {chg}, autorizzato con questo modello.", "Incident {inc} was linked to change {chg}, which was authorized with this model."},
		{"Il CAB ha deciso di revocare il modello.", "The CAB decided to revoke the model."},
		{"Il CAB ha deciso di mantenere il modello.", "The CAB decided to keep the model."},
	})
}

// EnsureRelation crea la relazione «causato dal change» se manca (organizzazioni nate prima del modulo).
func EnsureRelation(ctx context.Context, tx pgx.Tx) error {
	return changemodelsql.New(tx).InsertCausedByRelation(ctx, changemodelsql.InsertCausedByRelationParams{ID: db.NewID(), Key: RelCausedByChange})
}

// ProposeRevocation propone la revoca di un modello approvato: da quel momento non vale per i change nuovi
// finché il CAB non decide (punto «proposta di revoca» alla prossima seduta). Restituisce false se il
// modello non è approvato (non c'è niente da revocare) o la revoca è già proposta.
func (s *Service) ProposeRevocation(ctx context.Context, tx pgx.Tx, actor engine.Actor, modelRef, reason, incidentID string) (bool, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return false, engine.Required("reason", "scrivi perché si propone la revoca")
	}
	if len([]rune(reason)) > 2000 {
		return false, engine.TooLong("reason", 2000, "motivazione troppo lunga")
	}
	id, err := ResolveModel(ctx, tx, modelRef)
	if err != nil {
		return false, err
	}
	q := changemodelsql.New(tx)
	m, err := q.ModelCategory(ctx, id)
	if err != nil {
		return false, err
	}
	if m.Category != approvedCategory {
		return false, nil
	}
	n, err := q.ProposeRevoke(ctx, changemodelsql.ProposeRevokeParams{ElementID: id, RevokeReason: &reason,
		IncidentID: sqlval.OptionalString(incidentID), ProposedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil || n == 0 {
		return false, err
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "change_model", "revoke_proposed", revokeProposedActivity{Reason: reason, Incident: incidentID}, nil); err != nil {
		return false, err
	}
	return true, s.audited(ctx, tx, actor, "change_model.revoke_proposed", id, revokeProposedAudit{Key: m.Key, IncidentID: incidentID})
}

// OnIncidentLinked: un incidente è stato collegato a un change. Se il change era standard, il suo modello
// riceve la proposta di revoca con l'incidente come motivo. Si chiama dal collegamento degli incidenti.
func (s *Service) OnIncidentLinked(ctx context.Context, tx pgx.Tx, actor engine.Actor, incidentID, changeElementID string) error {
	q := changemodelsql.New(tx)
	ref, err := q.StandardAuthorization(ctx, changeElementID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (ref == nil || *ref == "")) {
		return nil
	}
	if err != nil {
		return err
	}
	keys, err := q.ElementKeys(ctx, changemodelsql.ElementKeysParams{IncidentID: incidentID, ChangeID: changeElementID})
	if err != nil {
		return err
	}
	_, err = s.ProposeRevocation(ctx, tx, actor, *ref, fmt.Sprintf("L'incidente %s è stato collegato al change %s, autorizzato con questo modello.", keys.IncidentKey, keys.ChangeKey), incidentID)
	if err != nil && noModel(err) {
		return nil // il numero di riferimento non era un modello (autorizzazione di altro tipo)
	}
	return err
}

// RevokeProposal è l'azione di chi propone a mano la revoca di un modello.
func (s *Service) RevokeProposal(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, reason string) (*ModelView, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	ok, err := s.ProposeRevocation(ctx, tx, actor, ref, reason, "")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.InvalidCode("validation.cab.revocation_not_possible", "model", "si propone la revoca solo di un modello approvato, e una volta sola")
	}
	return s.Get(ctx, tx, actor, ref)
}

// onRevokeDecision: il CAB ha deciso su una proposta di revoca. «Approvata» revoca il modello; «respinta» lo
// mantiene e chiude la proposta, con la nota; «rinviata» lascia tutto com'è.
func (s *Service) onRevokeDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, d governance.ItemDecision) error {
	cat, err := changemodelsql.New(tx).ElementCategory(ctx, d.ElementID)
	if err != nil {
		return err
	}
	switch d.Outcome {
	case "approved":
		if cat != approvedCategory {
			return nil
		}
		sys := engine.Actor{MemberID: actor.MemberID, AccountID: actor.AccountID, Permissions: []string{"*"}}
		reason := "Il CAB ha deciso di revocare il modello."
		if n := strings.TrimSpace(d.Note); n != "" {
			reason += " " + n
		}
		if _, err := s.eng.Transition(ctx, tx, sys, d.ElementID, "Revocato", reason, engine.TransitionOpts{System: true}); err != nil {
			return err
		}
		return s.audited(ctx, tx, actor, "change_model.revoked", d.ElementID, meetingAudit{MeetingID: d.MeetingID})
	case "rejected":
		if err := changemodelsql.New(tx).ClearRevokeProposal(ctx, d.ElementID); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, d.ElementID, actor.MemberID, "change_model", "revoke_dismissed", revokeDismissedActivity{Note: d.Note, MeetingID: d.MeetingID}, nil); err != nil {
			return err
		}
		return s.audited(ctx, tx, actor, "change_model.revoke_dismissed", d.ElementID, meetingAudit{MeetingID: d.MeetingID})
	}
	return nil
}
