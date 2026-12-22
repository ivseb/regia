package providers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/internal/risksql"
)

// ---------------------------------------------------------------------------
// Impostazioni

// Column è una colonna dell'export del registro delle informazioni.
type Column struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Settings sono le impostazioni del modulo.
type Settings struct {
	RegisterColumns          []Column `json:"register_columns"`
	ContractNoticeDays       int      `json:"contract_notice_days"`
	ReviewNoticeDays         int      `json:"review_notice_days"`
	NotificationWarningHours int      `json:"notification_warning_hours"`
}

// LoadSettings legge le impostazioni del registro dei fornitori.
func LoadSettings(ctx context.Context, tx pgx.Tx) (*Settings, error) {
	st := &Settings{RegisterColumns: defaultColumns(), ContractNoticeDays: 90, ReviewNoticeDays: 14, NotificationWarningHours: 4}
	row, err := risksql.New(tx).Settings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	st.ContractNoticeDays, st.ReviewNoticeDays, st.NotificationWarningHours = int(row.ContractNoticeDays), int(row.ReviewNoticeDays), int(row.NotificationWarningHours)
	var cols []Column
	if err := json.Unmarshal(row.RegisterColumns, &cols); err != nil {
		return nil, err
	}
	if len(cols) > 0 {
		st.RegisterColumns = cols
	}
	return st, nil
}

// ValidColumns controlla le colonne del registro e dà quelle da salvare.
func ValidColumns(in []Column) ([]Column, error) {
	if len(in) == 0 {
		return defaultColumns(), nil
	}
	if len(in) > 80 {
		return nil, engine.InvalidCode("validation.risk.columns_too_many", "register_columns", "al massimo 80 colonne")
	}
	out := make([]Column, 0, len(in))
	seen := map[string]bool{}
	for _, c := range in {
		info, ok := columnCatalog[c.Key]
		if !ok {
			return nil, engine.InvalidValue("register_columns", "colonna %q sconosciuta", c.Key)
		}
		if seen[c.Key] {
			return nil, engine.Duplicate("register_columns", "colonna %q ripetuta", c.Key)
		}
		seen[c.Key] = true
		c.Label = strings.TrimSpace(c.Label)
		if c.Label == "" {
			c.Label = info.Label
		}
		if len(c.Label) > 120 || strings.ContainsAny(c.Label, "\r\n") {
			return nil, engine.InvalidValue("register_columns", "intestazione della colonna %s non valida", c.Key)
		}
		out = append(out, c)
	}
	return out, nil
}
