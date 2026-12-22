package importer

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/importer/internal/importsql"
)

// resolveExisting: le issue già importate (stessa chiave d'origine) si aggiornano.
func (p *plan) resolveExisting(ctx context.Context, tx pgx.Tx, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	q := importsql.New(tx)
	origins, err := q.ListElementOrigins(ctx, importsql.ListElementOriginsParams{System: p.system, Keys: keys})
	if err != nil {
		return err
	}
	found := map[string]importsql.ListElementOriginsRow{}
	for _, o := range origins {
		found[o.SourceKey] = o
	}
	p.adoptExisting(found)
	seen, err := p.importedChildKeys(ctx, q)
	if err != nil {
		return err
	}
	p.dropImportedChildren(seen)
	return nil
}

// adoptExisting aggancia agli elementi già importati id e versione, mantenendone il tipo.
func (p *plan) adoptExisting(found map[string]importsql.ListElementOriginsRow) {
	for _, pi := range p.issues {
		e, ok := found[pi.src.Key]
		if !ok {
			continue
		}
		pi.id, pi.existing, pi.version = e.ID, true, int(e.Version)
		if e.TypeKey != pi.typ {
			// Il tipo non cambia su un elemento esistente: si resta sul suo processo.
			p.addWarning(pi.src, "type", "già importato come %s: il tipo resta quello", e.TypeKey)
			pi.typ = e.TypeKey
			if tt := p.types[e.TypeKey]; tt != nil {
				found := false
				for _, s := range tt.info.States {
					if strings.EqualFold(s.Name, pi.state.Name) {
						pi.state, found = s, true
					}
				}
				if !found {
					pi.state = tt.initial
				}
			}
		}
	}
}

// importedChildKeys elenca le chiavi di commenti e ore già importati per gli elementi esistenti.
func (p *plan) importedChildKeys(ctx context.Context, q *importsql.Queries) (map[string]bool, error) {
	var ckeys, wkeys []string
	for _, pi := range p.issues {
		if !pi.existing {
			continue
		}
		for _, c := range pi.comments {
			ckeys = append(ckeys, c.key)
		}
		for _, w := range pi.worklogs {
			wkeys = append(wkeys, w.key)
		}
	}
	seen := map[string]bool{}
	for kind, list := range map[string][]string{"comment": ckeys, "work_log": wkeys} {
		if len(list) == 0 {
			continue
		}
		done, err := q.ListOriginKeys(ctx, importsql.ListOriginKeysParams{System: p.system, Kind: kind, Keys: list})
		if err != nil {
			return nil, err
		}
		for _, sk := range done {
			seen[sk] = true
		}
	}
	return seen, nil
}

// dropImportedChildren toglie commenti e ore già importati, che non si ripetono.
func (p *plan) dropImportedChildren(seen map[string]bool) {
	for _, pi := range p.issues {
		if !pi.existing {
			continue
		}
		cs := pi.comments[:0]
		for _, c := range pi.comments {
			if !seen[c.key] {
				cs = append(cs, c)
			}
		}
		pi.comments = cs
		ws := pi.worklogs[:0]
		for _, w := range pi.worklogs {
			if !seen[w.key] {
				ws = append(ws, w)
			}
		}
		pi.worklogs = ws
	}
}
