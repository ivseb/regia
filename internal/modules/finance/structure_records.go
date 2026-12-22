package finance

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/audit"
)

// audTyped scrive nel registro il payload tipizzato di un'azione sull'organizzazione o sulla struttura
// finanziaria; come aud, ma con una struct al posto della mappa.
func (s *Service) audTyped(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entity, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP}, payload)
}

// Payload del registro: stesse chiavi di prima, con i valori mancanti come null.

type settingsAudit struct {
	LaborCategoryID       *string  `json:"labor_category_id"`
	PortfolioFiscalYearID *string  `json:"portfolio_fiscal_year_id"`
	PortfolioBasis        string   `json:"portfolio_basis"`
	AlertThresholds       []int    `json:"alert_thresholds"`
	Before                Settings `json:"before"`
}

type portfolioSyncAudit struct {
	BudgetCents *int64 `json:"budget_cents"`
	Basis       string `json:"basis"`
}

type fiscalYearAudit struct {
	Start         string `json:"start"`
	End           string `json:"end"`
	Status        string `json:"status"`
	EnvelopeCents *int64 `json:"envelope_cents"`
}

type categoryAudit struct {
	Nature   string `json:"nature"`
	Sourcing string `json:"sourcing"`
	Active   bool   `json:"active"`
}

type fundingSourceAudit struct {
	Name         string `json:"name"`
	Active       bool   `json:"active"`
	PreviousName string `json:"previous_name,omitempty"`
}

type exchangeRateAudit struct {
	Currency   string  `json:"currency"`
	ValidOn    string  `json:"valid_on"`
	RateToBase float64 `json:"rate_to_base"`
}

type orgUnitCreateAudit struct {
	ParentID *string `json:"parent_id"`
	Kind     string  `json:"kind"`
}

type orgUnitUpdateAudit struct {
	Fields int `json:"fields"`
}

type orgUnitMoveAudit struct {
	ParentID *string `json:"parent_id"`
}

type orgMemberSetAudit struct {
	MemberID string `json:"member_id"`
	Role     string `json:"role"`
}

type orgMemberRemoveAudit struct {
	MemberID string `json:"member_id"`
}

type orgImportAudit struct {
	SHA256 string `json:"sha256"`
	Create int    `json:"create"`
	Update int    `json:"update"`
}

type importConfirmAudit struct {
	RowsTotal     int    `json:"rows_total"`
	RowsOK        int64  `json:"rows_ok"`
	RowsDuplicate int    `json:"rows_duplicate"`
	RowsError     int    `json:"rows_error"`
	FileSHA256    string `json:"file_sha256"`
}

type importRollbackAudit struct {
	Deleted int64 `json:"deleted"`
}

// Regole delle politiche di approvazione di partenza, nel formato letto dal motore delle approvazioni.

type policyRules struct {
	Rules []policyRule `json:"rules"`
}

type policyRule struct {
	When  policyWhen   `json:"when"`
	Steps []policyStep `json:"steps"`
}

type policyWhen struct {
	AmountLTE *int64 `json:"amount_lte,omitempty"`
}

type policyStep struct {
	Approvers []policyApprover `json:"approvers"`
}

type policyApprover struct {
	Role string `json:"role,omitempty"`
	Body string `json:"body,omitempty"`
}

func intsFromInt32(in []int32) []int {
	if in == nil {
		return nil
	}
	out := make([]int, len(in))
	for i, v := range in {
		out[i] = int(v)
	}
	return out
}

func int32sFromInts(in []int) []int32 {
	if in == nil {
		return nil
	}
	out := make([]int32, len(in))
	for i, v := range in {
		out[i] = int32(v)
	}
	return out
}

// emptyToNil passa NULL al posto di una stringa assente o vuota (colonne di testo o chiavi che ammettono NULL).
func emptyToNil(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}

// patchedFields conta i campi che l'aggiornamento di un'unità modifica davvero.
func patchedFields(p structuresql.PatchOrgUnitParams) int {
	n := 0
	for _, set := range []bool{p.SetName, p.SetKind, p.SetCode, p.SetManager, p.SetArchived, p.SetExpires, p.SetVisibility, p.SetMemberRole} {
		if set {
			n++
		}
	}
	return n
}
