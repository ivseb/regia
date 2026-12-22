package assignments

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/separation"
)

// adminReason porta nel registro la motivazione d'ufficio di chi amministra.
type adminReason struct {
	ByAdminReason string `json:"by_admin_reason,omitempty"`
}

func (r *adminReason) setReason(s string) { r.ByAdminReason = s }

// reasoned è il contenuto di un evento che può ricevere la motivazione d'ufficio.
type reasoned interface{ setReason(string) }

// Contenuti del registro: stesse chiavi di sempre, tipi fissi.

type assignAudit struct {
	adminReason
	UnitID             string               `json:"unit_id"`
	RoleID             string               `json:"role_id"`
	MemberID           string               `json:"member_id"`
	GroupID            string               `json:"group_id"`
	HolderUnitID       string               `json:"holder_unit_id"`
	Origin             string               `json:"origin"`
	Reason             string               `json:"reason"`
	SeparationWarnings []separation.Warning `json:"separation_warnings,omitempty"`
	SeparationOverride string               `json:"separation_override,omitempty"`
}

type revokeAudit struct {
	adminReason
	UnitID string `json:"unit_id"`
	Reason string `json:"reason"`
}

type shareAudit struct {
	adminReason
	UnitID string `json:"unit_id"`
	Level  string `json:"level"`
	Reason string `json:"reason"`
}

type unshareAudit struct {
	adminReason
	UnitID string `json:"unit_id"`
}

type moveUnitAudit struct {
	adminReason
	From   *string `json:"from"`
	To     string  `json:"to"`
	Reason string  `json:"reason"`
}

// record scrive nel registro; chi amministra può aggiungere la motivazione d'ufficio.
func record(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entityType, id string, payload reasoned) error {
	if engine.ActsAsAdmin(a) {
		if r := engine.ByAdminReasonOf(ctx); r != "" {
			payload.setReason(r)
		}
	}
	return audit.AppendPayload(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP,
		Action: action, EntityType: entityType, EntityID: id}, payload)
}
