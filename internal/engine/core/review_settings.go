package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ReviewSetting cambia tempi e persone di un tipo di valutazione insieme al percorso che la apre. I campi
// assenti restano come sono; zero giorni = nessun termine o nessun avviso in più.
type ReviewSetting struct {
	Key            string   `json:"key"`
	UnitID         *string  `json:"unit_id,omitempty"`
	OwnerRoles     []string `json:"owner_roles,omitempty"`
	CompileDays    *int     `json:"compile_days,omitempty"`
	SLADays        *int     `json:"sla_days,omitempty"`
	EscalationDays *int     `json:"escalation_days,omitempty"`
	WatchDays      *int     `json:"watch_days,omitempty"`
	WatchRoles     []string `json:"watch_roles,omitempty"`
	Mandatory      *bool    `json:"mandatory,omitempty"`
}

// ReviewSettingsFuncs: chi tiene i tipi di valutazione controlla che la persona possa cambiarli e li scrive.
// I due momenti sono separati perché la bozza può entrare in vigore più tardi, per mano di chi approva.
type ReviewSettingsFuncs struct {
	Check func(ctx context.Context, tx pgx.Tx, actor Actor, set []ReviewSetting) error
	Apply func(ctx context.Context, tx pgx.Tx, actor Actor, set []ReviewSetting) error
}

// OnReviewSettings registra chi tiene i tipi di valutazione.
func (s *Service) OnReviewSettings(f ReviewSettingsFuncs) { s.Hooks.ReviewSettings = f }
