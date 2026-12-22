package identityrules

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// adminReason porta nel registro la motivazione d'ufficio di chi amministra; si incorpora nei
// contenuti degli eventi.
type adminReason struct {
	ByAdminReason string `json:"by_admin_reason,omitempty"`
}

func (r *adminReason) setReason(s string) { r.ByAdminReason = s }

// reasoned è il contenuto di un evento che può ricevere la motivazione d'ufficio.
type reasoned interface{ setReason(string) }

// Contenuti del registro: stesse chiavi di sempre, tipi fissi.

type moveAudit struct {
	adminReason
	MemberID string `json:"member_id"`
	From     string `json:"from"`
	To       string `json:"to"`
}

type unitMemberAudit struct {
	adminReason
	UnitID   string `json:"unit_id"`
	MemberID string `json:"member_id"`
}

type placeAudit struct {
	adminReason
	From string `json:"from"`
	To   string `json:"to"`
}

type locateAudit struct {
	adminReason
	People int `json:"people"`
}

type ruleAudit struct {
	adminReason
	Rule   string `json:"rule"`
	RoleID string `json:"role_id"`
	Scope  string `json:"scope"`
}

type grantAudit struct {
	adminReason
	MemberID string `json:"member_id"`
	RoleID   string `json:"role_id"`
	UnitID   string `json:"unit_id"`
}

type revokeAudit struct {
	adminReason
	UnitID string `json:"unit_id"`
	Reason string `json:"reason"`
}

// Contenuti delle notifiche.

type confirmNotice struct {
	Event    string `json:"event"`
	Member   string `json:"member"`
	MemberID string `json:"member_id"`
	FromUnit string `json:"from_unit"`
	ToUnit   string `json:"to_unit"`
	Count    int    `json:"count"`
	At       string `json:"at"`
}

type lapsedNotice struct {
	Event    string `json:"event"`
	Member   string `json:"member"`
	MemberID string `json:"member_id"`
	Role     string `json:"role"`
	Unit     string `json:"unit"`
}

// record scrive nel registro; chi amministra può aggiungere la motivazione d'ufficio.
func record(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entityType, id string, payload reasoned) error {
	if engine.ActsAsAdmin(a) {
		if r := strings.TrimSpace(engine.ByAdminReasonOf(ctx)); r != "" {
			payload.setReason(r)
		}
	}
	return audit.AppendPayload(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP,
		Action: action, EntityType: entityType, EntityID: id}, payload)
}
