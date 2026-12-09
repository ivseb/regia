package engine

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Fatti dell'elemento padre (C13): le regole di un work package possono guardare i campi del suo progetto
// («progetto.dimensione», «progetto.metodologia»), per esempio per non aprire le stesse valutazioni di un
// progetto grande su una manutenzione correttiva. Il modulo registra quali campi di quale tipo offre con quale
// prefisso (DescribeParentFacts) e, quando calcola i fatti, usa PrefixedFieldFacts.

// parentFacts dice che i tipi di chiave typeKey offrono i campi del tipo parentKey con il prefisso indicato.
type parentFacts struct {
	parentKey, prefix, label string
}

// DescribeParentFacts descrive per l'editor i campi del tipo parentKey come fatti «<prefisso>.<campo>» dei
// tipi typeKey. label è il nome da anteporre ai nomi dei campi («Progetto»).
func (s *Service) DescribeParentFacts(typeKey, parentKey, prefix, label string) {
	r := &s.editor
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.parents == nil {
		r.parents = map[string][]parentFacts{}
	}
	r.parents[typeKey] = append(r.parents[typeKey], parentFacts{parentKey: parentKey, prefix: strings.ToLower(prefix), label: label})
}

// parentFactInfos elenca come fatti i campi dei tipi padre descritti per il tipo typeKey.
func (s *Service) parentFactInfos(ctx context.Context, tx pgx.Tx, typeKey string) ([]FactInfo, error) {
	s.editor.mu.RLock()
	list := append([]parentFacts(nil), s.editor.parents[typeKey]...)
	s.editor.mu.RUnlock()
	var out []FactInfo
	for _, p := range list {
		var id string
		if err := tx.QueryRow(ctx, "select id::text from element_types where key = $1", p.parentKey).Scan(&id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return nil, err
		}
		defs, err := loadTypeFields(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		for _, d := range defs {
			f, err := fieldFactInfo(ctx, tx, d, p.prefix+".", p.label+" · ")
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
	f := FactInfo{Key: keyPrefix + strings.ToLower(d.Key), Name: namePrefix + d.Name, Kind: fieldKind(d.DataType), Source: "campo"}
	if d.DataType == "enum" && d.OptionSetID != nil {
		rows, err := tx.Query(ctx, `select name from options where option_set_id = $1 and not archived order by ordinal`, *d.OptionSetID)
		if err != nil {
			return f, err
		}
		if f.Values, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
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
	defs, err := loadTypeFields(ctx, tx, typeID)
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
