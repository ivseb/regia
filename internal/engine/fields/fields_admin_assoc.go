package fields

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/platform/sqlval"
)

// FieldAssoc è l'associazione di un campo a un tipo di elemento.
type FieldAssoc struct {
	Type         string `json:"type"`
	TypeName     string `json:"type_name,omitempty"`
	Required     bool   `json:"required"`
	RequiredFrom string `json:"required_from,omitempty"`
	// EditableUntil: fase fino a cui il campo si modifica; dopo è bloccato (fields_blocks.go).
	EditableUntil string `json:"editable_until,omitempty"`
	// CorrectBy: i ruoli che lo correggono sul posto quando è bloccato (fields_corrections.go).
	CorrectBy   []string `json:"correct_by,omitempty"`
	VisibleWhen string   `json:"visible_when,omitempty"`
	Section     string   `json:"section,omitempty"`
	Ordinal     int      `json:"ordinal"`
	// Problem: avviso, es. la fase "obbligatorio da" non esiste più nel processo corrente.
	Problem string `json:"problem,omitempty"`
}

// AssocInput associa un campo a un tipo (o ne cambia le regole).
type AssocInput struct {
	Required     bool   `json:"required"`
	RequiredFrom string `json:"required_from"`
	// EditableUntil: fase fino a cui il campo si modifica ("" = sempre); assente = resta com'è.
	EditableUntil *string `json:"editable_until"`
	VisibleWhen   string  `json:"visible_when"`
	Section       string  `json:"section"`
	Ordinal       *int    `json:"ordinal"`
}

// attachFieldAssociations aggiunge a ogni campo i tipi a cui è associato, con il controllo delle fasi
// «obbligatorio da» e «modificabile fino a» sul processo corrente.
func attachFieldAssociations(ctx context.Context, tx pgx.Tx, list []FieldConfig, onlyID string) error {
	byID := map[string]*FieldConfig{}
	for i := range list {
		byID[list[i].ID] = &list[i]
	}
	assocs, err := fieldsql.New(tx).ListFieldAssociations(ctx, onlyID)
	if err != nil {
		return err
	}
	types := map[string]*core.TypeInfo{}
	for _, x := range assocs {
		c, ok := byID[x.FieldID]
		if !ok {
			continue
		}
		a := FieldAssoc{Type: x.Key, TypeName: x.Name, Required: x.Required, RequiredFrom: x.RequiredFrom,
			EditableUntil: x.EditableUntil, CorrectBy: x.CorrectBy, VisibleWhen: x.VisibleWhen, Section: x.Section, Ordinal: int(x.Ordinal)}
		if a.RequiredFrom != "" || a.EditableUntil != "" {
			t, ok := types[x.TypeID]
			if !ok {
				if t, err = core.LoadTypeByID(ctx, tx, x.TypeID); err != nil {
					return err
				}
				types[x.TypeID] = t
			}
			a.Problem = assocProblem(t, a)
		}
		c.Types = append(c.Types, a)
	}
	return nil
}

// assocProblem dice se una fase dell'associazione non è più nel percorso principale del processo.
func assocProblem(t *core.TypeInfo, a FieldAssoc) string {
	if len(t.States) == 0 {
		return ""
	}
	if a.RequiredFrom != "" && MainPathIndex(t.States, a.RequiredFrom) < 0 {
		return "la fase «" + a.RequiredFrom + "» non è nel percorso principale del processo corrente: l'obbligo non si applica"
	}
	if a.EditableUntil != "" && MainPathIndex(t.States, a.EditableUntil) < 0 {
		return "la fase «" + a.EditableUntil + "» non è nel percorso principale del processo corrente: il blocco non si applica"
	}
	return ""
}

// validateAssocVisibleWhen normalizza e controlla la condizione di visibilità dell'associazione.
func validateAssocVisibleWhen(in *AssocInput) error {
	in.VisibleWhen = strings.TrimSpace(in.VisibleWhen)
	if in.VisibleWhen != "" {
		if _, err := core.ParseCondition(in.VisibleWhen); err != nil {
			return core.InvalidValue("visible_when", "condizione non valida: %v", err)
		}
		if len(in.VisibleWhen) > 2000 {
			return core.Invalid("visible_when", "condizione troppo lunga")
		}
	}
	return nil
}

// validateAssocRequiredFrom controlla la fase da cui il campo è obbligatorio e ne fissa le maiuscole.
func validateAssocRequiredFrom(t *core.TypeInfo, in *AssocInput) error {
	in.RequiredFrom = strings.TrimSpace(in.RequiredFrom)
	if in.RequiredFrom == "" {
		return nil
	}
	idx := MainPathIndex(t.States, in.RequiredFrom)
	if idx < 0 {
		var names []string
		for _, st := range t.States {
			if !st.OffPath {
				names = append(names, st.Name)
			}
		}
		if len(names) == 0 {
			return core.Invalid("required_from", "il tipo %s non ha fasi", t.Name)
		}
		return core.NotFound("required_from", "", "fase %q inesistente nel percorso del tipo (%s)", in.RequiredFrom, strings.Join(names, ", "))
	}
	for _, st := range t.States {
		if strings.EqualFold(st.Name, in.RequiredFrom) {
			in.RequiredFrom = st.Name // con le maiuscole del processo
		}
	}
	return nil
}

// AssociateField associa il campo a un tipo di elemento o ne cambia le regole.
func (s *Service) AssociateField(ctx context.Context, tx pgx.Tx, actor core.Actor, ref, typeKey string, in AssocInput) (*FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	f, err := loadFieldRow(ctx, tx, ref, false)
	if err != nil {
		return nil, err
	}
	if f.archived {
		return nil, core.Invalid("field", "il campo «%s» è archiviato: ripristinalo prima di associarlo", f.name)
	}
	t, err := core.LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	if err := validateAssocVisibleWhen(&in); err != nil {
		return nil, err
	}
	if err := validateAssocRequiredFrom(t, &in); err != nil {
		return nil, err
	}
	section := strings.Join(strings.Fields(in.Section), " ")
	if utf8.RuneCountInString(section) > 60 {
		return nil, core.TooLong("section", 60, "sezione troppo lunga (massimo 60 caratteri)")
	}
	q := fieldsql.New(tx)
	assoc, err := q.TypeFieldAssociation(ctx, fieldsql.TypeFieldAssociationParams{TypeID: t.ID, FieldID: f.id})
	until := assoc.EditableUntil
	isNew := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !isNew {
		return nil, err
	}
	if in.EditableUntil != nil {
		if until, err = validLockPhase(t, "editable_until", *in.EditableUntil); err != nil {
			return nil, err
		}
	}
	var ordinal int32
	if in.Ordinal != nil {
		ordinal, err = sqlval.Int32(*in.Ordinal)
	} else if isNew {
		ordinal, err = q.NextTypeFieldOrdinal(ctx, t.ID)
	}
	if err != nil {
		return nil, err
	}
	rules := assocWrite{id: assoc.ID, typeID: t.ID, fieldID: f.id, ordinal: ordinal, until: until, section: section}
	if err := rules.save(ctx, q, in, isNew); err != nil {
		return nil, err
	}
	if err := auditField(ctx, tx, actor, "field.associate", f.id, FieldAssocAudit{Key: f.key, Type: t.Key, New: isNew,
		Required: in.Required, RequiredFrom: in.RequiredFrom, EditableUntil: until, VisibleWhen: in.VisibleWhen, Section: section}); err != nil {
		return nil, err
	}
	return s.GetField(ctx, tx, actor, f.id)
}

// DissociateField toglie il campo da un tipo. I valori già salvati negli elementi restano
// (e restano cercabili): tornano visibili se il campo si riassocia.
func (s *Service) DissociateField(ctx context.Context, tx pgx.Tx, actor core.Actor, ref, typeKey string) (*FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	f, err := loadFieldRow(ctx, tx, ref, false)
	if err != nil {
		return nil, err
	}
	n, err := fieldsql.New(tx).DissociateTypeField(ctx, fieldsql.DissociateTypeFieldParams{TypeKey: typeKey, FieldID: f.id})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, core.ErrNotFound
	}
	if err := auditField(ctx, tx, actor, "field.dissociate", f.id, fieldDissociateAudit{Key: f.key, Type: typeKey}); err != nil {
		return nil, err
	}
	return s.GetField(ctx, tx, actor, f.id)
}

// ReorderTypeFields fissa l'ordine dei campi di un tipo (chiavi nell'ordine voluto).
func (s *Service) ReorderTypeFields(ctx context.Context, tx pgx.Tx, actor core.Actor, typeKey string, keys []string) error {
	if err := requireFieldsAdmin(actor); err != nil {
		return err
	}
	t, err := core.LoadType(ctx, tx, typeKey)
	if err != nil {
		return err
	}
	q := fieldsql.New(tx)
	for i, k := range keys {
		n, err := q.ReorderTypeField(ctx, fieldsql.ReorderTypeFieldParams{TypeID: t.ID, Key: k, Ordinal: int32(i)})
		if err != nil {
			return err
		}
		if n == 0 {
			return core.Invalid("fields", "il campo %q non è associato al tipo %s", k, t.Name)
		}
	}
	return AuditType(ctx, tx, actor, "fields.reorder", t.ID, fieldReorderAudit{Type: t.Key, Fields: keys})
}
