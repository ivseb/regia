package engine

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// TypeFacts elenca i fatti che un tipo di elemento offre alle condizioni (gli stessi del
// costruttore di condizioni dei processi), con un elemento d'esempio se esiste. Serve ai moduli
// che hanno condizioni proprie, come il gate di rilascio.
func (s *Service) TypeFacts(ctx context.Context, tx pgx.Tx, actor Actor, typeKey string) ([]FactInfo, string, error) {
	var id string
	if err := tx.QueryRow(ctx, "select id::text from element_types where key = $1", typeKey).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []FactInfo{}, "", nil
		}
		return nil, "", err
	}
	t, err := loadTypeByID(ctx, tx, id)
	if err != nil {
		return nil, "", err
	}
	rows, err := tx.Query(ctx, `select key, name from roles where 'object' = any(scopes) order by name`)
	if err != nil {
		return nil, "", err
	}
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByPos[NamedKey])
	if err != nil {
		return nil, "", err
	}
	return s.availableFacts(ctx, tx, actor, t, roles)
}

// FactNames dà il nome leggibile dei fatti dei tipi indicati, nella lingua di chi chiama: quelli di
// base, quelli descritti dai moduli, i campi personalizzati e i ruoli. Serve a mostrare le condizioni
// a parole («Motivazione principale è normativo» invece di «driver: normativo») a chi non configura:
// niente elemento d'esempio, niente permessi di configurazione. Con più tipi vale il primo nome trovato.
func (s *Service) FactNames(ctx context.Context, tx pgx.Tx, typeKeys ...string) (map[string]string, error) {
	names, _, err := s.FactAndValueNames(ctx, tx, typeKeys...)
	return names, err
}

// FactAndValueNames dà, oltre ai nomi dei fatti (FactNames), i nomi leggibili dei loro valori che sono
// codici (fatto → valore → nome), nella lingua di chi chiama: «Classificazione dei dati è dati
// personali» invece di «… è personal». Con più tipi vale il primo nome trovato.
func (s *Service) FactAndValueNames(ctx context.Context, tx pgx.Tx, typeKeys ...string) (map[string]string, map[string]map[string]string, error) {
	out := map[string]string{}
	values := map[string]map[string]string{}
	rows, err := tx.Query(ctx, `select key, name from roles where 'object' = any(scopes) order by name`)
	if err != nil {
		return nil, nil, err
	}
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByPos[NamedKey])
	if err != nil {
		return nil, nil, err
	}
	for _, key := range typeKeys {
		facts, err := s.namedFacts(ctx, tx, key, roles)
		if err != nil {
			return nil, nil, err
		}
		for _, f := range localizeFacts(ctx, facts) {
			if _, ok := out[f.Key]; !ok && f.Name != "" {
				out[f.Key] = f.Name
			}
			if _, ok := values[f.Key]; !ok && len(f.ValueNames) > 0 {
				values[f.Key] = f.ValueNames
			}
		}
	}
	return out, values, nil
}

// namedFacts elenca i fatti di un tipo con i soli nomi (in italiano), senza esempi: quelli di base,
// quelli descritti dai moduli, i campi personalizzati e i ruoli. Un tipo che non esiste non ne ha.
func (s *Service) namedFacts(ctx context.Context, tx pgx.Tx, key string, roles []NamedKey) ([]FactInfo, error) {
	var exists bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from element_types where key = $1)", key).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	t, err := LoadType(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	facts := []FactInfo{
		{Key: "type", Name: "Tipo di elemento", Source: "base"},
		{Key: "state", Name: "Fase attuale", Source: "base"},
		{Key: "category", Name: "Categoria della fase", Source: "base", ValueNames: phaseCategoryValueNames()},
		{Key: "space", Name: "Spazio", Source: "base"},
	}
	s.editor.mu.RLock()
	described := slices.Clone(s.editor.facts[t.Key])
	if len(described) == 0 {
		described = slices.Clone(s.editor.modFacts[t.Module])
	}
	s.editor.mu.RUnlock()
	facts = append(facts, described...)
	defs, err := loadTypeFields(ctx, tx, t.ID)
	if err != nil {
		return nil, err
	}
	for _, d := range defs {
		facts = append(facts, FactInfo{Key: strings.ToLower(d.Key), Name: d.Name, Source: "field"})
	}
	for _, r := range roles {
		facts = append(facts, FactInfo{Key: "role." + r.Key, Name: "Ruolo " + r.Name, Source: "role"})
	}
	return facts, nil
}
