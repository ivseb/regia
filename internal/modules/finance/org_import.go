package finance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/orgimport"
	"regia/internal/modules/finance/internal/structuresql"
)

// ---------------------------------------------------------------------
// Import CSV
// ---------------------------------------------------------------------

// OrgImportRow è l'esito di una riga nell'anteprima.
type OrgImportRow struct {
	Line    int    `json:"line"`
	Action  string `json:"action"` // create | update | unchanged | error
	Code    string `json:"code"`
	Name    string `json:"name"`
	Parent  string `json:"parent"`
	Message string `json:"message,omitempty"`
}

// OrgImportReport è l'esito di un'importazione dell'organigramma da file: righe e conteggi per voci da creare, aggiornare, invariate ed errate.
// Applied dice se è stata applicata o era solo una prova; SHA256 identifica il file letto.
type OrgImportReport struct {
	SHA256    string         `json:"sha256"`
	Rows      []OrgImportRow `json:"rows"`
	Create    int            `json:"create"`
	Update    int            `json:"update"`
	Unchanged int            `json:"unchanged"`
	Errors    int            `json:"errors"`
	Applied   bool           `json:"applied"`
}

// ImportOrg legge il CSV e, con apply = false, restituisce l'anteprima senza scrivere nulla;
// con apply = true (e lo stesso file, verificato con l'impronta) applica le righe valide
// solo se non ci sono errori. Le unità si riconoscono per codice (o per nome, senza codice
// e solo sotto lo stesso padre); il padre si indica con il codice (o il nome) di un'unità
// già presente o del file stesso.
func (s *Service) ImportOrg(ctx context.Context, tx pgx.Tx, a engine.Actor, data, delim, sha string, apply bool) (*OrgImportReport, error) {
	check, err := s.startOrgChange(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(data))
	rep := &OrgImportReport{SHA256: hex.EncodeToString(sum[:]), Rows: []OrgImportRow{}}
	if apply && sha != rep.SHA256 {
		return nil, engine.InvalidCode("validation.finance.csv_changed_preview", "sha256", "il file è diverso da quello visto nell'anteprima: rifai l'anteprima")
	}
	rows, err := orgimport.Parse(data, delim)
	if err != nil {
		return nil, err
	}
	q := structuresql.New(tx)
	imp, err := orgimport.Analyze(ctx, q, rows)
	if err != nil {
		return nil, err
	}
	rep.Create, rep.Update, rep.Unchanged, rep.Errors = imp.Create, imp.Update, imp.Unchanged, imp.Errors
	for _, p := range imp.Plans {
		rep.Rows = append(rep.Rows, OrgImportRow{Line: p.Row.Line, Action: p.Action, Code: p.Row.Code, Name: p.Row.Name, Parent: p.Row.Parent, Message: p.Msg})
	}
	if !apply {
		return rep, nil
	}
	if rep.Errors > 0 {
		return rep, engine.InvalidParams("validation.finance.csv_rows_with_errors", "csv", map[string]any{"n": rep.Errors}, "ci sono %d righe con errori: correggi il file e rifai l'anteprima", rep.Errors)
	}
	if err := imp.Write(ctx, q); err != nil {
		return nil, err
	}
	if err := check(); err != nil {
		return nil, err
	}
	rep.Applied = true
	return rep, s.audTyped(ctx, tx, a, "org.import", "org_unit", "", orgImportAudit{SHA256: rep.SHA256, Create: rep.Create, Update: rep.Update})
}
