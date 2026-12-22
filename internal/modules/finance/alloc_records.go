package finance

import (
	"context"
	"math"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// presentOrNil restituisce nil per un testo assente o vuoto: le colonne facoltative non salvano mai la stringa vuota.
func presentOrNil(s *string) *string {
	if s == nil || *s == "" {
		return nil
	}
	return s
}

// hoursOfMinutes porta i minuti a ore con due decimali, come la colonna calcolata dalla query delle ore.
func hoursOfMinutes(minutes int32) float64 {
	return math.Round(float64(minutes)*100/60) / 100
}

// Il contenuto delle righe di registro (audit) delle voci di costo, delle tariffe e delle ore.
type costAudit struct {
	ElementID       string `json:"element_id"`
	Source          string `json:"source"`
	Kind            string `json:"kind"`
	AmountCents     int64  `json:"amount_cents"`
	Currency        string `json:"currency"`
	AmountBaseCents int64  `json:"amount_base_cents"`
}

type costDeleteAudit struct {
	ElementID       string `json:"element_id"`
	Source          string `json:"source"`
	AmountBaseCents int64  `json:"amount_base_cents"`
}

type rateAudit struct {
	MemberID  *string `json:"member_id"`
	RoleKey   *string `json:"role_key"`
	ValidFrom string  `json:"valid_from"`
	ValidTo   *string `json:"valid_to"`
}

type rateDeleteAudit struct {
	MemberID *string `json:"member_id"`
	RoleKey  *string `json:"role_key"`
}

type workLogAudit struct {
	ElementID string `json:"element_id"`
	MemberID  string `json:"member_id"`
	Minutes   int    `json:"minutes"`
}

type workLogDeleteAudit struct {
	ElementID string `json:"element_id"`
}

type recomputeAudit struct {
	Costed      int64 `json:"costed"`
	WithoutRate int64 `json:"without_rate"`
}

// allocAudit scrive la riga di registro di un'operazione sugli stanziamenti.
func allocAudit(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entity, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP}, payload)
}

// Il contenuto delle righe di registro degli stanziamenti.
type periodsAudit struct {
	Granularity string `json:"granularity"`
	Periods     int    `json:"periods"`
}

type periodIDAudit struct {
	PeriodID string `json:"period_id"`
}

type nodeCreateAudit struct {
	PeriodID    string  `json:"period_id"`
	ParentID    string  `json:"parent_id"`
	OrgUnitID   *string `json:"org_unit_id"`
	ElementID   *string `json:"element_id"`
	AmountCents int64   `json:"amount_cents"`
}

type nodeAmountAudit struct {
	FromCents int64  `json:"from_cents"`
	ToCents   int64  `json:"to_cents"`
	Kind      string `json:"kind"`
}

type nodeFieldsAudit struct {
	Fields int `json:"fields"`
}

type allocationLinkAudit struct {
	AllocationID string `json:"allocation_id"`
}
