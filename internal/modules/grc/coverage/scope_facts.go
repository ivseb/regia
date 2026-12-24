package coverage

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
)

// scopedFacts è un perimetro con i suoi fatti.
type scopedFacts struct {
	Scope
	facts engine.Facts
}

// scopesOf elenca i perimetri di un tipo con i fatti, per valutare le regole. keys sono i fatti che servono:
// gli altri possono mancare.
func (s *Service) scopesOf(ctx context.Context, tx pgx.Tx, kind string, st *core.Settings, keys []string) ([]scopedFacts, error) {
	var out []scopedFacts
	switch kind {
	case "legal_entity":
		rows, err := grcsql.New(tx).LegalEntityScopes(ctx)
		if err != nil {
			return nil, err
		}
		for _, sc := range rows {
			f := engine.Facts{}
			f.Set("name", sc.Name)
			f.Set("code", sc.Code)
			f.Set("type", "legal_entity", "entità legale")
			out = append(out, scopedFacts{Scope{Kind: kind, ID: sc.ID, Key: sc.Code, Name: sc.Name}, f})
		}
		return out, nil
	case "application", "process":
		types := []string{core.AppType}
		if kind == "process" {
			types = st.ProcessTypes
		}
		return s.elementScopes(ctx, tx, kind, types, keys)
	}
	return nil, nil
}

// elementScopes legge applicazioni o processi con i fatti: tutti insieme se il tipo sa produrre in blocco quelli
// che servono, altrimenti uno alla volta, con le sole letture
// che servono e quelle uguali per tutti fatte una volta sola.
func (s *Service) elementScopes(ctx context.Context, tx pgx.Tx, kind string, types, keys []string) ([]scopedFacts, error) {
	ids, err := grcsql.New(tx).ScopeElementIDs(ctx, types)
	if err != nil {
		return nil, err
	}
	out := make([]scopedFacts, 0, len(ids))
	if len(types) == 1 {
		els, ok, err := s.Eng.FactsInBulk(ctx, tx, types[0], ids, keys)
		if err != nil {
			return nil, err
		}
		if ok {
			for _, el := range els {
				out = append(out, scopedFacts{Scope{Kind: kind, ID: el.ID, Key: el.Key, Name: el.Title}, el.Facts})
			}
			return out, nil
		}
	}
	if keys == nil {
		keys = []string{}
	}
	ctx = engine.WithFactKeys(engine.WithSharedReads(ctx), keys)
	for _, id := range ids {
		el, err := s.Eng.Get(ctx, tx, core.SysActor, id)
		if err != nil {
			return nil, err
		}
		f, err := s.Eng.ElementFacts(ctx, tx, el)
		if err != nil {
			return nil, err
		}
		out = append(out, scopedFacts{Scope{Kind: kind, ID: el.ID, Key: el.Key, Name: el.Title}, f})
	}
	return out, nil
}
