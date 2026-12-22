package facts

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/fields"
	"regia/internal/engine/internal/elementsql"
)

// DescribeParentFacts descrive per l'editor i campi del tipo parentKey come fatti «<prefisso>.<campo>» dei
// tipi typeKey. label è il nome da anteporre ai nomi dei campi («Progetto»).
func (s *Service) DescribeParentFacts(typeKey, parentKey, prefix, label string) {
	r := &s.Editor
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Parents == nil {
		r.Parents = map[string][]core.ParentFacts{}
	}
	r.Parents[typeKey] = append(r.Parents[typeKey], core.ParentFacts{ParentKey: parentKey, Prefix: strings.ToLower(prefix), Label: label})
}

// parentFactInfos elenca come fatti i campi dei tipi padre descritti per il tipo typeKey.
func (s *Service) parentFactInfos(ctx context.Context, tx pgx.Tx, typeKey string) ([]core.FactInfo, error) {
	s.Editor.Mu.RLock()
	list := append([]core.ParentFacts(nil), s.Editor.Parents[typeKey]...)
	s.Editor.Mu.RUnlock()
	var out []core.FactInfo
	q := elementsql.New(tx)
	for _, p := range list {
		id, err := q.TypeIDByKey(ctx, p.ParentKey)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return nil, err
		}
		defs, err := fields.LoadTypeFields(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		for _, d := range defs {
			f, err := fieldFactInfo(ctx, tx, d, p.Prefix+".", p.Label+" · ")
			if err != nil {
				return nil, err
			}
			out = append(out, f)
		}
	}
	return out, nil
}

// fieldFactInfo descrive un campo personalizzato come fatto (con le opzioni se è una scelta).
func fieldFactInfo(ctx context.Context, tx pgx.Tx, d fields.FieldDef, keyPrefix, namePrefix string) (core.FactInfo, error) {
	f := core.FactInfo{Key: keyPrefix + strings.ToLower(d.Key), Name: namePrefix + d.Name, Kind: fieldKind(d.DataType), Source: "field"}
	if d.DataType == "enum" && d.OptionSetID != nil {
		var err error
		if f.Values, err = elementsql.New(tx).ListEnumOptionNames(ctx, *d.OptionSetID); err != nil {
			return f, err
		}
	}
	return f, nil
}

// PrefixedFieldFacts aggiunge ai fatti f i campi personalizzati di un altro elemento (tipo typeID, valori
// fields), in forma leggibile e con il prefisso indicato: «dimensione» diventa «progetto.dimensione».
func PrefixedFieldFacts(ctx context.Context, tx pgx.Tx, typeID string, fieldValues map[string]any, prefix string, f core.Facts) error {
	if len(fieldValues) == 0 {
		return nil
	}
	defs, err := fields.LoadTypeFields(ctx, tx, typeID)
	if err != nil {
		return err
	}
	tmp := core.Facts{}
	if err := fieldFacts(ctx, tx, defs, fieldValues, tmp); err != nil {
		return err
	}
	prefix = strings.ToLower(prefix)
	for k, v := range tmp {
		f[prefix+"."+k] = v
	}
	return nil
}
