package fields

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/engine/visibility"
	"regia/internal/platform/db"
)

// lookupElementRef risolve il valore di un campo «element»: una chiave (DEM-12) o un id. Un testo
// che non è né l'una né l'altro è un errore di validazione, un elemento che non c'è è ErrNoRows.
func lookupElementRef(ctx context.Context, tx pgx.Tx, fieldKey, s string) (fieldsql.ElementByKeyRow, error) {
	q := fieldsql.New(tx)
	switch {
	case visibility.KeyRe.MatchString(strings.ToUpper(s)):
		return q.ElementByKey(ctx, s)
	case config.UuidRe.MatchString(strings.ToLower(s)):
		r, err := q.ElementByID(ctx, strings.ToLower(s))
		return fieldsql.ElementByKeyRow(r), err
	}
	return fieldsql.ElementByKeyRow{}, core.Invalid(fieldKey, "«%s» non è una chiave: scrivi ad esempio DEM-12", s)
}

// RefLabelsFound legge le etichette dei riferimenti con una query per genere (persone, gruppi,
// elementi): id → etichetta.
func RefLabelsFound(ctx context.Context, tx pgx.Tx, ids map[string][]string) (map[string]RefLabel, error) {
	q := fieldsql.New(tx)
	found := map[string]RefLabel{}
	for kind, list := range ids {
		if len(list) == 0 {
			continue
		}
		switch kind {
		case "member":
			rows, err := q.MemberRefLabels(ctx, list)
			if err != nil {
				return nil, err
			}
			for _, r := range rows {
				found[r.ID] = RefLabel{Label: r.Label}
			}
		case "group":
			rows, err := q.GroupRefLabels(ctx, list)
			if err != nil {
				return nil, err
			}
			for _, r := range rows {
				found[r.ID] = RefLabel{Label: r.Label}
			}
		case "element":
			rows, err := q.ElementRefLabels(ctx, list)
			if err != nil {
				return nil, err
			}
			for _, r := range rows {
				found[r.ID] = RefLabel{Label: r.Label, Key: r.RefKey, Type: r.TypeKey}
			}
		}
	}
	return found, nil
}

// Dati scritti nel registro dalle modifiche ai blocchi per fase.
type LockAudit struct {
	Type  string `json:"type"`
	Key   string `json:"key"`
	Kind  string `json:"kind"`
	From  string `json:"from"`
	Until string `json:"until"`
}

// CorrectionAudit è il record di registro della scelta su come si corregge un dato bloccato (nessun ruolo = tornando indietro).
type CorrectionAudit struct {
	Type  string   `json:"type"`
	Key   string   `json:"key"`
	Roles []string `json:"roles"`
}

// LockProposalAudit è il record di registro della decisione su una proposta di blocchi.
type LockProposalAudit struct {
	Type     string `json:"type"`
	Accepted bool   `json:"accepted"`
	// Locks: blocchi applicati, chiave del dato → fase (le chiavi le definiscono i moduli).
	Locks map[string]string `json:"locks"`
}

// ImportAudit è il record di registro di un'importazione di campi.
type ImportAudit struct {
	Created      []string `json:"created"`
	Updated      []string `json:"updated"`
	Associations int      `json:"associations"`
}

// Dati scritti nel registro dalle modifiche ai campi personalizzati.
type FieldCreateAudit struct {
	Key      string `json:"key"`
	DataType string `json:"data_type"`
	Multi    bool   `json:"multi"`
}

// FieldChangeAudit è il record di registro della modifica di un campo.
type FieldChangeAudit struct {
	Key     string   `json:"key"`
	Changed []string `json:"changed"`
}

type fieldKeyAudit struct {
	Key string `json:"key"`
}

// FieldOptionsAudit è il record di registro della modifica delle opzioni di un campo.
type FieldOptionsAudit struct {
	Key      string `json:"key"`
	Options  int    `json:"options"`
	Removed  int    `json:"removed"`
	Archived int    `json:"archived"`
}

// FieldAssocAudit è il record di registro dell'associazione di un campo a un tipo.
type FieldAssocAudit struct {
	Key           string `json:"key"`
	Type          string `json:"type"`
	New           bool   `json:"new"`
	Required      bool   `json:"required"`
	RequiredFrom  string `json:"required_from"`
	EditableUntil string `json:"editable_until"`
	VisibleWhen   string `json:"visible_when"`
	Section       string `json:"section"`
}

type fieldDissociateAudit struct {
	Key  string `json:"key"`
	Type string `json:"type"`
}

type fieldReorderAudit struct {
	Type   string   `json:"type"`
	Fields []string `json:"fields"`
}

// assocWrite raccoglie ciò che serve a salvare l'associazione di un campo a un tipo.
type assocWrite struct {
	id, typeID, fieldID string
	ordinal             int32
	until, section      string
}

// save inserisce l'associazione o ne aggiorna le regole; l'ordine cambia solo se è stato indicato.
func (w assocWrite) save(ctx context.Context, q *fieldsql.Queries, in AssocInput, isNew bool) error {
	switch {
	case isNew:
		return q.InsertTypeField(ctx, fieldsql.InsertTypeFieldParams{ID: db.NewID(), TypeID: w.typeID, FieldID: w.fieldID,
			Required: in.Required, RequiredFrom: in.RequiredFrom, VisibleWhen: in.VisibleWhen, Section: w.section,
			Ordinal: w.ordinal, EditableUntil: w.until})
	case in.Ordinal != nil:
		return q.UpdateTypeFieldWithOrdinal(ctx, fieldsql.UpdateTypeFieldWithOrdinalParams{ID: w.id, Required: in.Required,
			RequiredFrom: in.RequiredFrom, VisibleWhen: in.VisibleWhen, Section: w.section, Ordinal: w.ordinal, EditableUntil: w.until})
	}
	return q.UpdateTypeFieldRules(ctx, fieldsql.UpdateTypeFieldRulesParams{ID: w.id, Required: in.Required,
		RequiredFrom: in.RequiredFrom, VisibleWhen: in.VisibleWhen, Section: w.section, EditableUntil: w.until})
}
