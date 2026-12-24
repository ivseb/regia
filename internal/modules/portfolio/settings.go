package portfolio

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/portfolio/internal/portfoliosql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Settings sono le impostazioni della graduatoria del tenant.
type Settings struct {
	MandatoryFirst bool       `json:"mandatory_first"` // obblighi normativi in testa
	BudgetCents    *int64     `json:"budget_cents"`    // budget disponibile: traccia la linea di taglio
	EstimateBasis  string     `json:"estimate_basis"`  // low | mid | high: quale stima si somma
	ExcludedPhases []string   `json:"excluded_phases"` // fasi aperte che non entrano in graduatoria
	RankRoles      []string   `json:"rank_roles"`      // ruoli sulla richiesta che possono forzare l'ordine
	UpdatedAt      *time.Time `json:"updated_at"`
	UpdatedBy      *string    `json:"updated_by"`
}

// defaultSettings: la graduatoria esclude per impostazione predefinita la fase con significato «bozza».
func defaultSettings(ctx context.Context, tx pgx.Tx) Settings {
	return Settings{MandatoryFirst: true, EstimateBasis: "high", RankRoles: []string{"pmo"},
		ExcludedPhases: []string{engine.PhaseNameByMeaning(ctx, tx, "business_request", engine.MeaningDraft, "Bozza")}}
}

// GetSettings legge le impostazioni (i default se il tenant non le ha ancora salvate).
func GetSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	st := defaultSettings(ctx, tx)
	r, err := portfoliosql.New(tx).PortfolioSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultSettings(ctx, tx), nil
	}
	if err != nil {
		return st, err
	}
	st.MandatoryFirst, st.BudgetCents, st.EstimateBasis = r.MandatoryFirst, r.BudgetCents, r.EstimateBasis
	st.ExcludedPhases, st.RankRoles, st.UpdatedAt, st.UpdatedBy = r.ExcludedPhases, r.RankRoles, &r.UpdatedAt, r.DisplayName
	return st, nil
}

// SettingsInput modifica le impostazioni; i campi assenti restano come sono.
type SettingsInput struct {
	MandatoryFirst *bool     `json:"mandatory_first"`
	BudgetCents    *int64    `json:"budget_cents"`
	ClearBudget    bool      `json:"clear_budget"`
	EstimateBasis  *string   `json:"estimate_basis"`
	ExcludedPhases *[]string `json:"excluded_phases"`
	RankRoles      *[]string `json:"rank_roles"`
}

// knownPhases controlla che le fasi escluse esistano per le richieste e le riporta al nome esatto, quello che la
// graduatoria confronta: una fase scritta male non escluderebbe niente. Una fase già salvata (saved) che non c'è più
// si può tenere, così cambiare un'altra impostazione non si ferma lì.
func knownPhases(ctx context.Context, tx pgx.Tx, in, saved []string) ([]string, error) {
	t, err := engine.LoadType(ctx, tx, "business_request")
	if err != nil {
		return nil, err
	}
	// Anche le fasi delle versioni di prima: una richiesta può esserci ancora ferma.
	known := slices.Concat(t.States, t.Options)
	out := make([]string, 0, len(in))
	for _, name := range in {
		name = strings.TrimSpace(name)
		i := slices.IndexFunc(known, func(st engine.State) bool { return strings.EqualFold(st.Name, name) })
		switch {
		case i >= 0:
			name = known[i].Name
		case !slices.Contains(saved, name):
			return nil, engine.InvalidParam("validation.portfolio.phase_unknown", "excluded_phases", "phase", name,
				"la fase «%s» non esiste nel processo delle richieste", name)
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out, nil
}

// UpdateSettings salva le impostazioni della graduatoria (permesso portfolio.admin).
func (s *Service) UpdateSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SettingsInput) (Settings, error) {
	if err := requireAdmin(actor); err != nil {
		return Settings{}, err
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return st, err
	}
	if in.MandatoryFirst != nil {
		st.MandatoryFirst = *in.MandatoryFirst
	}
	if in.BudgetCents != nil {
		if *in.BudgetCents < 0 {
			return st, engine.InvalidCode("validation.not_negative", "budget_cents", "il budget non può essere negativo")
		}
		st.BudgetCents = in.BudgetCents
	}
	if in.ClearBudget {
		st.BudgetCents = nil
	}
	if in.EstimateBasis != nil {
		switch *in.EstimateBasis {
		case "low", "mid", "high":
			st.EstimateBasis = *in.EstimateBasis
		default:
			return st, engine.InvalidValue("estimate_basis", "valore non ammesso (low, mid, high)")
		}
	}
	if in.ExcludedPhases != nil {
		if st.ExcludedPhases, err = knownPhases(ctx, tx, *in.ExcludedPhases, st.ExcludedPhases); err != nil {
			return st, err
		}
	}
	if in.RankRoles != nil {
		for _, r := range *in.RankRoles {
			ok, err := portfoliosql.New(tx).ObjectRoleExists(ctx, r)
			if err != nil {
				return st, err
			}
			if !ok {
				return st, engine.NotFound("rank_roles", "role", "ruolo %q inesistente", r)
			}
		}
		st.RankRoles = *in.RankRoles
	}
	if st.ExcludedPhases == nil {
		st.ExcludedPhases = []string{}
	}
	if st.RankRoles == nil {
		st.RankRoles = []string{}
	}
	if err := portfoliosql.New(tx).UpsertPortfolioSettings(ctx, portfoliosql.UpsertPortfolioSettingsParams{MandatoryFirst: st.MandatoryFirst,
		BudgetCents: st.BudgetCents, EstimateBasis: st.EstimateBasis, ExcludedPhases: st.ExcludedPhases, RankRoles: st.RankRoles,
		UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return st, err
	}
	ev := audit.Event{Action: "portfolio.settings", EntityType: "portfolio_settings", ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}
	if err := audit.AppendPayload(ctx, tx, ev, settingsPayload{BudgetCents: st.BudgetCents, EstimateBasis: st.EstimateBasis,
		ExcludedPhases: st.ExcludedPhases, MandatoryFirst: st.MandatoryFirst, RankRoles: st.RankRoles}); err != nil {
		return st, err
	}
	return GetSettings(ctx, tx)
}
