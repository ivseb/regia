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
	rows, err := tx.Query(ctx, `select key, name from stakeholder_roles order by name`)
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
	out := map[string]string{}
	rows, err := tx.Query(ctx, `select key, name from stakeholder_roles order by name`)
	if err != nil {
		return nil, err
	}
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByPos[NamedKey])
	if err != nil {
		return nil, err
	}
	for _, key := range typeKeys {
		var exists bool
		if err := tx.QueryRow(ctx, "select exists (select 1 from element_types where key = $1)", key).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		t, err := LoadType(ctx, tx, key)
		if err != nil {
			return nil, err
		}
		facts := []FactInfo{
			{Key: "tipo", Name: "Tipo di elemento", Source: "base"},
			{Key: "stato", Name: "Fase attuale", Source: "base"},
			{Key: "categoria", Name: "Categoria della fase", Source: "base"},
			{Key: "spazio", Name: "Spazio", Source: "base"},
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
			facts = append(facts, FactInfo{Key: strings.ToLower(d.Key), Name: d.Name, Source: "campo"})
		}
		for _, r := range roles {
			facts = append(facts, FactInfo{Key: "ruolo." + r.Key, Name: "Ruolo " + r.Name, Source: "ruolo"})
		}
		for _, f := range localizeFacts(ctx, facts) {
			if _, ok := out[f.Key]; !ok && f.Name != "" {
				out[f.Key] = f.Name
			}
		}
	}
	return out, nil
}
