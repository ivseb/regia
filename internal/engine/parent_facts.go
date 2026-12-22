package engine

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"
)

// Fatti dell'elemento padre: le regole di un work package possono guardare i campi del suo progetto
// («progetto.dimensione», «progetto.metodologia»), per esempio per non aprire le stesse valutazioni di un
// progetto grande su una manutenzione correttiva. Il modulo registra quali campi di quale tipo offre con quale
// prefisso (DescribeParentFacts) e, quando calcola i fatti, usa PrefixedFieldFacts.

// ParentFacts dice che i tipi di chiave typeKey offrono i campi del tipo parentKey con il prefisso indicato.
type ParentFacts struct {
	ParentKey, Prefix, Label string
}

// DescribeParentFacts descrive per l'editor i campi del tipo parentKey come fatti «<prefisso>.<campo>» dei
// tipi typeKey. label è il nome da anteporre ai nomi dei campi («Progetto»).
func (s *Service) DescribeParentFacts(typeKey, parentKey, prefix, label string) {
	r := &s.Editor
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Parents == nil {
		r.Parents = map[string][]ParentFacts{}
	}
	r.Parents[typeKey] = append(r.Parents[typeKey], ParentFacts{ParentKey: parentKey, Prefix: strings.ToLower(prefix), Label: label})
}

// parentFactInfos elenca come fatti i campi dei tipi padre descritti per il tipo typeKey.
func (s *Service) parentFactInfos(ctx context.Context, tx pgx.Tx, typeKey string) ([]FactInfo, error) {
	s.Editor.Mu.RLock()
	list := append([]ParentFacts(nil), s.Editor.Parents[typeKey]...)
	s.Editor.Mu.RUnlock()
	var out []FactInfo
	q := elementsql.New(tx)
	for _, p := range list {
		id, err := q.TypeIDByKey(ctx, p.ParentKey)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return nil, err
		}
		defs, err := LoadTypeFields(ctx, tx, id)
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
func fieldFactInfo(ctx context.Context, tx pgx.Tx, d FieldDef, keyPrefix, namePrefix string) (FactInfo, error) {
	f := FactInfo{Key: keyPrefix + strings.ToLower(d.Key), Name: namePrefix + d.Name, Kind: fieldKind(d.DataType), Source: "field"}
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
func PrefixedFieldFacts(ctx context.Context, tx pgx.Tx, typeID string, fields map[string]any, prefix string, f Facts) error {
	if len(fields) == 0 {
		return nil
	}
	defs, err := LoadTypeFields(ctx, tx, typeID)
	if err != nil {
		return err
	}
	tmp := Facts{}
	if err := fieldFacts(ctx, tx, defs, fields, tmp); err != nil {
		return err
	}
	prefix = strings.ToLower(prefix)
	for k, v := range tmp {
		f[prefix+"."+k] = v
	}
	return nil
}
