package sandbox

import (
	"encoding/json"
)

// Forma tipizzata dei dati di ciascun tipo di oggetto, come li produce lo snapshot: la promozione li
// rilegge da Obj.Data (mappa generica, vedi snapshot.go) prima di passarli alle query.

type fieldData struct {
	Name     string          `json:"name"`
	Help     string          `json:"help"`
	Default  json.RawMessage `json:"default"`
	Settings json.RawMessage `json:"settings"`
	Aliases  []string        `json:"aliases"`
	Archived bool            `json:"archived"`
}

type typeFieldData struct {
	Required      bool            `json:"required"`
	Default       json.RawMessage `json:"default"`
	Ordinal       int32           `json:"ordinal"`
	Private       bool            `json:"private"`
	ShowInList    bool            `json:"show_in_list"`
	Condition     json.RawMessage `json:"condition"`
	Section       string          `json:"section"`
	VisibleWhen   string          `json:"visible_when"`
	RequiredFrom  string          `json:"required_from"`
	EditableUntil *string         `json:"editable_until"`
}

type typeData struct {
	Name        string            `json:"name"`
	PluralName  *string           `json:"plural_name"`
	Description string            `json:"description"`
	Icon        *string           `json:"icon"`
	Color       *string           `json:"color"`
	Portal      bool              `json:"portal"`
	Archived    bool              `json:"archived"`
	Labels      json.RawMessage   `json:"labels"`
	LockMode    string            `json:"lock_mode"`
	DataLocks   map[string]string `json:"data_locks"`
	// Corrections: i ruoli che correggono sul posto ogni dato bloccato, separati da virgole.
	Corrections map[string]string        `json:"lock_corrections"`
	Fields      map[string]typeFieldData `json:"fields"`
}

type processData struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	AppliesWhen string `json:"applies_when"`
	Priority    int    `json:"priority"`
	Archived    bool   `json:"archived"`
}

type gateData struct {
	Mode            string          `json:"mode"`
	Rules           json.RawMessage `json:"rules"`
	OverrideEnabled bool            `json:"override_enabled"`
	OverrideHours   int32           `json:"override_hours"`
}

type bodyData struct {
	Name               string `json:"name"`
	Kind               string `json:"kind"`
	Description        string `json:"description"`
	ApprovalLimitCents *int64 `json:"approval_limit_cents"`
	Quorum             *int16 `json:"quorum"`
	Archived           bool   `json:"archived"`
	InlineDecision     bool   `json:"inline_decision"`
}

type catalogData struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Definition  json.RawMessage `json:"definition"`
}

// optionRow è la riga di una opzione letta dalla prova come JSON.
type optionRow struct {
	Name     string          `json:"name"`
	Color    *string         `json:"color"`
	Ordinal  int32           `json:"ordinal"`
	Archived bool            `json:"archived"`
	Category *string         `json:"category"`
	Labels   json.RawMessage `json:"labels"`
}

// dataOf riporta i dati generici dell'oggetto nella struct del suo tipo.
func dataOf[T any](o *Obj) (T, error) {
	var out T
	raw, err := json.Marshal(o.Data)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}

// sqlJSON passa un valore jsonb alla query: assente o «null» diventano NULL, come un valore nullo di Go.
func sqlJSON(raw json.RawMessage) []byte {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return raw
}
