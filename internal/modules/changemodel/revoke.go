package changemodel

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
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
	_, err := tx.Exec(ctx, `insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
		values (app_tenant(), $1, $2, 'causato dal change', 'ha causato l''incidente', true) on conflict do nothing`, db.NewID(), RelCausedByChange)
	return err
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
	var cat string
	var key string
	if err := tx.QueryRow(ctx, `select coalesce(o.category, ''), coalesce(e.ref, '') from elements e left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.id::text = $1`, id).Scan(&cat, &key); err != nil {
		return false, err
	}
	if cat != approvedCategory {
		return false, nil
	}
	var incident any
	if incidentID != "" {
		incident = incidentID
	}
	var proposer any
	if actor.MemberID != "" {
		proposer = actor.MemberID
	}
	tag, err := tx.Exec(ctx, `update ext_change_model set revoke_proposed_at = now(), revoke_reason = $2, revoke_incident_id = $3, revoke_proposed_by = $4
		where element_id::text = $1 and revoke_proposed_at is null`, id, reason, incident, proposer)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "change_model", "revoke_proposed", map[string]any{"reason": reason, "incident": incidentID}, nil); err != nil {
		return false, err
	}
	return true, s.audited(ctx, tx, actor, "change_model.revoke_proposed", id, map[string]any{"key": key, "incident_id": incidentID})
}

// OnIncidentLinked: un incidente è stato collegato a un change. Se il change era standard, il suo modello
// riceve la proposta di revoca con l'incidente come motivo. Si chiama dal collegamento degli incidenti.
func (s *Service) OnIncidentLinked(ctx context.Context, tx pgx.Tx, actor engine.Actor, incidentID, changeElementID string) error {
	var ref *string
	err := tx.QueryRow(ctx, `select authorization_ref from changes where element_id::text = $1 and authorized_via = 'standard'`, changeElementID).Scan(&ref)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (ref == nil || *ref == "")) {
		return nil
	}
	if err != nil {
		return err
	}
	var incKey, chgKey string
	if err := tx.QueryRow(ctx, `select coalesce((select ref from elements where id::text = $1), ''), coalesce((select ref from elements where id::text = $2), '')`,
		incidentID, changeElementID).Scan(&incKey, &chgKey); err != nil {
		return err
	}
	_, err = s.ProposeRevocation(ctx, tx, actor, *ref, fmt.Sprintf("L'incidente %s è stato collegato al change %s, autorizzato con questo modello.", incKey, chgKey), incidentID)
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
	var cat string
	if err := tx.QueryRow(ctx, `select coalesce(o.category, '') from elements e left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.id::text = $1`, d.ElementID).Scan(&cat); err != nil {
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
		return s.audited(ctx, tx, actor, "change_model.revoked", d.ElementID, map[string]any{"meeting_id": d.MeetingID})
	case "rejected":
		if _, err := tx.Exec(ctx, `update ext_change_model set revoke_proposed_at = null, revoke_reason = null, revoke_incident_id = null, revoke_proposed_by = null
			where element_id::text = $1`, d.ElementID); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, d.ElementID, actor.MemberID, "change_model", "revoke_dismissed", map[string]any{"note": d.Note, "meeting_id": d.MeetingID}, nil); err != nil {
			return err
		}
		return s.audited(ctx, tx, actor, "change_model.revoke_dismissed", d.ElementID, map[string]any{"meeting_id": d.MeetingID})
	}
	return nil
}
