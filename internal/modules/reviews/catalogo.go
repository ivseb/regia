package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Le regole di derivazione di tipo «catalog» accendono voci di un catalogo di requisiti per
// riferimento (chiave del catalogo, baseline, voci), senza copiarne il testo. Si controllano
// contro il catalogo pubblicato quando si salva la bozza e quando si pubblica il modello.

// catalogShape è la parte della definizione di un catalogo che serve al controllo.
type catalogShape struct {
	Items []struct {
		Key string `json:"key"`
	} `json:"items"`
	Baselines []struct {
		Key string `json:"key"`
	} `json:"baselines"`
}

// catalogProblems controlla le regole «catalog» del modello: il catalogo ha una versione
// pubblicata e le baseline e le voci indicate esistono.
func (s *Service) catalogProblems(ctx context.Context, tx pgx.Tx, d *Definition) ([]Problem, error) {
	var ps []Problem
	shapes := map[string]*catalogShape{}
	for i, r := range d.Derivations {
		if r.Kind != KindCatalog || r.Catalog == "" {
			continue
		}
		path := fmt.Sprintf("derivations[%d]", i)
		sh, ok := shapes[r.Catalog]
		if !ok {
			var raw []byte
			err := tx.QueryRow(ctx, `select definition from requirement_catalogs where key = $1 and status = 'published'`, r.Catalog).Scan(&raw)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
			if err == nil {
				sh = &catalogShape{}
				if err := json.Unmarshal(raw, sh); err != nil {
					return nil, err
				}
			}
			shapes[r.Catalog] = sh
		}
		if sh == nil {
			ps = append(ps, Problem{"error", path + ".catalog", fmt.Sprintf("il catalogo %q non esiste o non ha una versione pubblicata", r.Catalog)})
			continue
		}
		for _, b := range r.Baselines {
			found := false
			for _, x := range sh.Baselines {
				found = found || x.Key == b
			}
			if !found {
				ps = append(ps, Problem{"error", path + ".baselines", fmt.Sprintf("la baseline %q non esiste nel catalogo %s", b, r.Catalog)})
			}
		}
		for _, it := range r.Items {
			found := false
			for _, x := range sh.Items {
				found = found || x.Key == it
			}
			if !found {
				ps = append(ps, Problem{"error", path + ".items", fmt.Sprintf("la voce %q non esiste nel catalogo %s", it, r.Catalog)})
			}
		}
	}
	return ps, nil
}

// configProblems sono i controlli di un modello che dipendono dalla configurazione del tenant:
// i dati del dossier a cui sono legate le domande e i cataloghi che le regole accendono.
func (s *Service) configProblems(ctx context.Context, tx pgx.Tx, d *Definition) ([]Problem, error) {
	ps, err := s.dossierProblems(ctx, tx, d)
	if err != nil {
		return nil, err
	}
	more, err := s.catalogProblems(ctx, tx, d)
	if err != nil {
		return nil, err
	}
	return append(ps, more...), nil
}

// ValidateDefinition è la validazione completa di un modello: la forma e i controlli sulla
// configurazione del tenant (dossier e cataloghi).
func (s *Service) ValidateDefinition(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *Definition) ([]Problem, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	ps := d.Validate()
	more, err := s.configProblems(ctx, tx, d)
	if err != nil {
		return nil, err
	}
	return append(ps, more...), nil
}
