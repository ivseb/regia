package core

import (
	"context"
	"errors"
	"math"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// LinkRequestCreates è il legame «la richiesta approvata diventa il progetto». Si sceglie nei legami
// tra elementi; le impostazioni dei progetti lo mostrano e lo scrivono nello stesso posto.
const LinkRequestCreates = "request_creates_project"

// Settings sono le impostazioni del tenant per i progetti (projects.md §8).
type Settings struct {
	DefaultTemplate string `json:"default_template"`
	AutoFromRequest bool   `json:"auto_from_request"`
	ProgramsEnabled bool   `json:"programs_enabled"`
	ProgressMethod  string `json:"progress_method"` // weighted_estimate | equal
	// Tolleranze oltre cui una modifica del piano apre una change request: giorni lavorativi
	// su una milestone o sulla fine del progetto, percentuale sul budget.
	ToleranceDays      int     `json:"tolerance_days"`
	ToleranceBudgetPct float64 `json:"tolerance_budget_pct"`
	// BudgetTranches: budget a tranche (tranche.go). Il budget approvato di un progetto non è tutto disponibile
	// dall'inizio: lo sblocca a mano, un importo alla volta, chi governa il budget.
	BudgetTranches bool   `json:"budget_tranches"`
	Roles          []Role `json:"roles"`
	// AvailableRoles: i ruoli per oggetto del tenant che si possono aggiungere al progetto.
	AvailableRoles []RoleRef `json:"available_roles"`
	CanEdit        bool      `json:"can_edit"`
}

// Role è un ruolo del progetto: un ruolo assegnabile sugli elementi (ambito «object» del catalogo dei ruoli) con le sue regole.
type Role struct {
	Key                string `json:"key"`
	Name               string `json:"name"`
	Required           bool   `json:"required"`
	InheritFromRequest bool   `json:"inherit_from_request"`
}

// RoleRef è un ruolo per oggetto del catalogo che si può aggiungere al progetto.
type RoleRef struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// GetSettings legge le impostazioni (i predefiniti se il tenant non le ha ancora salvate).
func (s *Service) GetSettings(ctx context.Context, tx pgx.Tx) (*Settings, error) {
	st := &Settings{DefaultTemplate: "mixed", ProgressMethod: "weighted_estimate", ToleranceDays: 10, ToleranceBudgetPct: 5}
	q := changesql.New(tx)
	row, err := q.GetSettings(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		st.DefaultTemplate, st.ProgramsEnabled = row.DefaultTemplate, row.ProgramsEnabled
		st.ProgressMethod, st.BudgetTranches = row.ProgressMethod, row.BudgetTranches
		st.ToleranceDays, st.ToleranceBudgetPct = int(row.ToleranceDays), row.ToleranceBudgetPct
	}
	link, err := s.Eng.LinkChoice(ctx, tx, LinkRequestCreates)
	if err != nil {
		return nil, err
	}
	st.AutoFromRequest = link.Enabled
	roles, err := q.ProjectRoles(ctx)
	if err != nil {
		return nil, err
	}
	st.Roles = make([]Role, len(roles))
	for i, r := range roles {
		st.Roles[i] = Role(r)
	}
	return st, nil
}

// SettingsFor aggiunge i ruoli disponibili e se l'attore può modificarle.
func (s *Service) SettingsFor(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Settings, error) {
	// La configurazione non è lavoro di un'unità: la legge chi legge gli elementi anche solo di alcune unità.
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	st, err := s.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	st.CanEdit = actor.Has("tenant.admin")
	roles, err := changesql.New(tx).AvailableRoles(ctx)
	if err != nil {
		return nil, err
	}
	st.AvailableRoles = make([]RoleRef, len(roles))
	for i, r := range roles {
		st.AvailableRoles[i] = RoleRef(r)
	}
	return st, nil
}

// SettingsInput sostituisce le impostazioni; Roles, se indicato, sostituisce i ruoli del progetto.
type SettingsInput struct {
	DefaultTemplate    *string  `json:"default_template"`
	AutoFromRequest    *bool    `json:"auto_from_request"`
	ProgramsEnabled    *bool    `json:"programs_enabled"`
	ProgressMethod     *string  `json:"progress_method"`
	ToleranceDays      *int     `json:"tolerance_days"`
	ToleranceBudgetPct *float64 `json:"tolerance_budget_pct"`
	BudgetTranches     *bool    `json:"budget_tranches"`
	Roles              []Role   `json:"roles"`
}

// validateSettingsInput controlla i valori presenti nella richiesta (modello, metodo, tolleranze) e toglie il budget a tranche se non cambia.
func validateSettingsInput(ctx context.Context, tx pgx.Tx, in *SettingsInput) error {
	if in.DefaultTemplate != nil {
		if ok, err := ValidTemplate(ctx, tx, *in.DefaultTemplate); err != nil {
			return err
		} else if !ok {
			return engine.InvalidCode("validation.projects.template", "default_template", "modello non ammesso (agile, waterfall, mixed, contract o un modello dell'organizzazione)")
		}
	}
	if in.ProgressMethod != nil && *in.ProgressMethod != "weighted_estimate" && *in.ProgressMethod != "equal" {
		return engine.InvalidValue("progress_method", "metodo di avanzamento non ammesso (weighted_estimate, equal)")
	}
	if in.ToleranceDays != nil && (*in.ToleranceDays < 0 || *in.ToleranceDays > 365) {
		return engine.InvalidCode("validation.projects.tolerance_days", "tolerance_days", "la tolleranza va da 0 a 365 giorni lavorativi")
	}
	if in.ToleranceBudgetPct != nil && (math.IsNaN(*in.ToleranceBudgetPct) || *in.ToleranceBudgetPct < 0 || *in.ToleranceBudgetPct > 100) {
		return engine.InvalidCode("validation.projects.tolerance_budget", "tolerance_budget_pct", "la tolleranza sul budget va da 0 a 100%%")
	}
	// Il budget a tranche si scrive solo se cambia: salvare le altre impostazioni non lo segna come «già scelto»
	// (finché nessuno sceglie, un modello di avvio può accenderlo: EnsureTranches).
	if in.BudgetTranches != nil {
		if on, _, err := TrancheSetting(ctx, tx); err != nil {
			return err
		} else if on == *in.BudgetTranches {
			in.BudgetTranches = nil
		}
	}
	return nil
}

// SaveSettings salva le impostazioni dei progetti dell'organizzazione. Solo per chi amministra (tenant.admin);
// i valori sono validati prima della scrittura.
func (s *Service) SaveSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SettingsInput) (*Settings, error) {
	if !actor.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	if err := validateSettingsInput(ctx, tx, &in); err != nil {
		return nil, err
	}
	q := changesql.New(tx)
	params := changesql.SaveSettingsParams{
		DefaultTemplate: in.DefaultTemplate, ProgramsEnabled: in.ProgramsEnabled,
		ProgressMethod: in.ProgressMethod, ToleranceBudgetPct: in.ToleranceBudgetPct, BudgetTranches: in.BudgetTranches,
		UpdatedBy: sqlval.OptionalString(actor.MemberID),
	}
	if in.ToleranceDays != nil {
		days := int32(*in.ToleranceDays)
		params.ToleranceDays = &days
	}
	if err := q.SaveSettings(ctx, params); err != nil {
		return nil, err
	}
	if in.AutoFromRequest != nil {
		link, err := s.Eng.LinkChoice(ctx, tx, LinkRequestCreates)
		if err != nil {
			return nil, err
		}
		link.Enabled = *in.AutoFromRequest
		if err := s.Eng.SaveLink(ctx, tx, actor, link); err != nil {
			return nil, err
		}
	}
	if in.Roles != nil {
		if err := q.ClearRoles(ctx); err != nil {
			return nil, err
		}
		for i, r := range in.Roles {
			count, err := q.AddRole(ctx, changesql.AddRoleParams{RoleKey: r.Key, Required: r.Required, InheritFromRequest: r.InheritFromRequest, Ordinal: int32(i)})
			if err != nil {
				return nil, err
			}
			if count == 0 {
				return nil, engine.InvalidParam("validation.role_not_found", "roles", "role", r.Key, "ruolo %q inesistente", r.Key)
			}
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "projects.settings", EntityType: "project_settings",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, in); err != nil {
		return nil, err
	}
	return s.SettingsFor(ctx, tx, actor)
}
