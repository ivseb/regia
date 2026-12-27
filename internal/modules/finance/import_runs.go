package finance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Esecuzioni: prova, conferma, annullamento
// ---------------------------------------------------------------------

// Run è una esecuzione di importazione di costi o ore da un foglio, con le righe lette, buone, errate e duplicate.
// Status è preview, done, rolled_back o failed.
type Run struct {
	ID         string       `json:"id"`
	Target     string       `json:"target"`
	ProfileID  *string      `json:"profile_id"`
	Profile    *string      `json:"profile"`
	FileName   string       `json:"file_name"`
	Status     string       `json:"status"` // preview | done | rolled_back | failed
	RowsTotal  int          `json:"rows_total"`
	RowsOK     int          `json:"rows_ok"`
	RowsError  int          `json:"rows_error"`
	RowsDup    int          `json:"rows_duplicate"`
	Errors     []RowError   `json:"errors"`
	Preview    []PreviewRow `json:"preview"`
	DryRun     bool         `json:"dry_run"`
	CreatedBy  *string      `json:"created_by"`
	CreatedAt  time.Time    `json:"created_at"`
	FinishedAt *time.Time   `json:"finished_at"`
}

// runFromRow compone un'esecuzione dalla riga letta; errori e anteprima sono JSON salvati nella tabella.
func runFromRow(r structuresql.ListRunsRow) (Run, error) {
	x := Run{ID: r.ID, Target: r.Target, ProfileID: r.ProfileID, Profile: r.ProfileName, FileName: r.FileName, Status: r.Status,
		RowsTotal: int(r.RowsTotal), RowsOK: int(r.RowsOk), RowsError: int(r.RowsError), RowsDup: int(r.RowsDuplicate), DryRun: r.DryRun,
		CreatedBy: r.CreatedByName, CreatedAt: r.CreatedAt, FinishedAt: r.FinishedAt}
	if err := json.Unmarshal(r.Errors, &x.Errors); err != nil {
		return x, err
	}
	return x, json.Unmarshal(r.Preview, &x.Preview)
}

// Runs elenca le ultime esecuzioni del target (costi se vuoto).
func (s *Service) Runs(ctx context.Context, tx pgx.Tx, target string) ([]Run, error) {
	target, err := NormTarget(target)
	if err != nil {
		return nil, err
	}
	rows, err := structuresql.New(tx).ListRuns(ctx, target)
	if err != nil {
		return nil, err
	}
	runs := make([]Run, 0, len(rows))
	for _, r := range rows {
		x, err := runFromRow(r)
		if err != nil {
			return runs, err
		}
		x.Preview, x.Errors = []PreviewRow{}, []RowError{} // l'elenco resta leggero: anteprima ed errori nel dettaglio
		runs = append(runs, x)
	}
	return runs, nil
}

// RunDetail è un'esecuzione con gli errori e l'anteprima.
func (s *Service) RunDetail(ctx context.Context, tx pgx.Tx, id string) (*Run, error) {
	return s.run(ctx, tx, id)
}

func (s *Service) run(ctx context.Context, tx pgx.Tx, id string) (*Run, error) {
	rows, err := structuresql.New(tx).GetRun(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, engine.ErrNotFound
	}
	x, err := runFromRow(structuresql.ListRunsRow(rows[0]))
	if err != nil {
		return nil, err
	}
	return &x, nil
}

// ImportInput: un file con un profilo salvato, oppure con una mappatura indicata qui
// (prova di una mappatura senza salvarla).
type ImportInput struct {
	Target    string   `json:"target"` // solo con una mappatura senza profilo; vuoto = costi
	ProfileID string   `json:"profile_id"`
	Mapping   *Mapping `json:"mapping"`
	FileName  string   `json:"file_name"`
	CSV       string   `json:"csv"`
}

func fileSHA(content string) []byte {
	sum := sha256.Sum256([]byte(content))
	return sum[:]
}

// Preview analizza il file senza scrivere voci: registra un'esecuzione in stato preview
// con i conteggi, gli errori riga per riga e le prime righe come saranno importate.
func (s *Service) Preview(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ImportInput) (*Run, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	target, m, profileID, err := s.mappingOf(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	a, err := s.analyzeFor(ctx, tx, actor, target, m, in.CSV)
	if err != nil {
		return nil, err
	}
	preview := make([]PreviewRow, 0, 20)
	for _, r := range a.rows {
		if len(preview) == 20 {
			break
		}
		preview = append(preview, r.PreviewRow)
	}
	errs := a.errors
	if len(errs) > 200 {
		errs = errs[:200]
	}
	errsJSON, _ := json.Marshal(errs)
	if errs == nil {
		errsJSON = []byte("[]")
	}
	prevJSON, _ := json.Marshal(preview)
	mapJSON, _ := json.Marshal(m)
	name := strings.TrimSpace(in.FileName)
	if name == "" {
		name = "import.csv"
	}
	id := db.NewID()
	if err := structuresql.New(tx).InsertPreviewRun(ctx, structuresql.InsertPreviewRunParams{ID: id, ProfileID: sqlval.OptionalString(profileID),
		Target: target, FileName: name, FileSha256: fileSHA(in.CSV), RowsTotal: int32(a.total), RowsOk: int32(len(a.rows) - a.duplicates),
		RowsError: int32(a.errorRows()), RowsDuplicate: int32(a.duplicates), Errors: errsJSON, Preview: prevJSON, Mapping: mapJSON,
		CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	return s.run(ctx, tx, id)
}

// mappingOf restituisce il target, la mappatura e l'id del profilo (se c'è) di una richiesta.
func (s *Service) mappingOf(ctx context.Context, tx pgx.Tx, in ImportInput) (string, Mapping, string, error) {
	if len(in.CSV) == 0 {
		return "", Mapping{}, "", engine.InvalidCode("validation.finance.csv_empty", "csv", "il file è vuoto")
	}
	if in.ProfileID != "" {
		p, err := s.profile(ctx, tx, in.ProfileID)
		if err != nil {
			return "", Mapping{}, "", err
		}
		return p.Target, p.Mapping, p.ID, nil
	}
	if in.Mapping == nil {
		return "", Mapping{}, "", engine.Required("profile_id", "indica un profilo o una mappatura")
	}
	target, err := NormTarget(in.Target)
	if err != nil {
		return "", Mapping{}, "", err
	}
	return target, *in.Mapping, "", in.Mapping.validate(target)
}

// analyzeFor analizza il file secondo il target.
func (s *Service) analyzeFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, target string, m Mapping, content string) (*analysis, error) {
	if target == TargetHours {
		return s.analyzeHours(ctx, tx, actor, m, content)
	}
	return s.analyze(ctx, tx, actor, m, content)
}

// ConfirmInput conferma un'anteprima con lo stesso file.
type ConfirmInput struct {
	CSV        string `json:"csv"`
	SkipErrors bool   `json:"skip_errors"` // importa le righe valide anche se altre hanno errori
}

// Confirm importa le righe valide e non duplicate del file già provato. Il file deve
// essere identico (sha256) a quello dell'anteprima; l'analisi si ripete perché i dati di
// riferimento possono essere cambiati nel frattempo.
func (s *Service) Confirm(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, in ConfirmInput) (*Run, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	q := structuresql.New(tx)
	locked, err := q.LockRunToConfirm(ctx, runID)
	status, target, sha, mapRaw := locked.Status, locked.Target, locked.FileSha256, locked.Mapping
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "preview" {
		return nil, engine.InvalidCode("validation.finance.import_not_preview", "status", "l'esecuzione non è un'anteprima da confermare")
	}
	if !bytes.Equal(sha, fileSHA(in.CSV)) {
		return nil, engine.InvalidCode("validation.finance.import_file_changed", "csv", "il file è diverso da quello provato: rifai la prova")
	}
	var m Mapping
	if err := json.Unmarshal(mapRaw, &m); err != nil {
		return nil, err
	}
	a, err := s.analyzeFor(ctx, tx, actor, target, m, in.CSV)
	if err != nil {
		return nil, err
	}
	if len(a.errors) > 0 && !in.SkipErrors {
		return nil, engine.InvalidParams("validation.finance.import_rows_with_errors", "csv", map[string]any{"n": a.errorRows()}, "%d righe con errori: correggile o conferma ignorandole", a.errorRows())
	}
	var inserted int64
	if target == TargetHours {
		inserted, err = s.insertHours(ctx, tx, actor, runID, a.rows)
	} else {
		inserted, err = insertCosts(ctx, tx, actor, runID, a.rows)
		// Lo sforamento del budget si segnala anche per le voci importate, una volta per elemento.
		done := map[string]bool{}
		for _, r := range a.rows {
			if err != nil || r.Duplicate || done[r.elementID] {
				continue
			}
			done[r.elementID] = true
			_, err = s.noteOverrun(ctx, tx, actor, r.elementID)
		}
	}
	if err != nil {
		return nil, err
	}
	dups := len(a.rows) - int(inserted)
	errsJSON, _ := json.Marshal(a.errors)
	if a.errors == nil {
		errsJSON = []byte("[]")
	}
	if err := q.FinishRun(ctx, structuresql.FinishRunParams{ID: runID, RowsTotal: int32(a.total), RowsOk: int32(inserted), RowsError: int32(a.errorRows()),
		RowsDuplicate: int32(dups), Errors: errsJSON}); err != nil {
		return nil, err
	}
	if err := s.audTyped(ctx, tx, actor, "import.confirm", "import_run", runID, importConfirmAudit{RowsTotal: a.total, RowsOK: inserted,
		RowsDuplicate: dups, RowsError: a.errorRows(), FileSHA256: hex.EncodeToString(sha)}); err != nil {
		return nil, err
	}
	return s.run(ctx, tx, runID)
}

// insertCosts scrive in un solo insert le righe nuove (un array per colonna); i riferimenti
// già presenti sono ignorati. Unità e fornitori mancanti viaggiano con un array di indicatori,
// perché un array di testo tipizzato non ammette elementi nulli.
func insertCosts(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, rows []parsedRow) (int64, error) {
	p := structuresql.InsertImportedCostsParams{RunID: runID, CreatedBy: sqlval.OptionalString(actor.MemberID)}
	for _, r := range rows {
		if r.Duplicate {
			continue
		}
		p.Elements, p.Categories, p.Refs, p.Currencies = append(p.Elements, r.elementID), append(p.Categories, r.categoryID), append(p.Refs, r.SourceRef), append(p.Currencies, r.Currency)
		p.Descriptions, p.Kinds, p.Rates = append(p.Descriptions, r.Description), append(p.Kinds, r.Kind), append(p.Rates, r.fxRate)
		p.Units, p.UnitNulls = append(p.Units, sqlval.Deref(r.orgUnitID)), append(p.UnitNulls, r.orgUnitID == nil)
		p.Suppliers, p.SupplierNulls = append(p.Suppliers, sqlval.Deref(r.supplier)), append(p.SupplierNulls, r.supplier == nil)
		p.Dates, p.Orders = append(p.Dates, r.date), append(p.Orders, r.orderID)
		p.Amounts, p.Bases, p.Caps = append(p.Amounts, r.AmountCents), append(p.Bases, r.AmountBaseCents), append(p.Caps, r.capitalizable)
	}
	if len(p.Elements) == 0 {
		return 0, nil
	}
	return structuresql.New(tx).InsertImportedCosts(ctx, p)
}

// Rollback annulla un import: le sue voci o le sue ore si eliminano (gli aggregati si aggiornano).
func (s *Service) Rollback(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string) (*Run, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	q := structuresql.New(tx)
	locked, err := q.LockRunToRollback(ctx, runID)
	status, target := locked.Status, locked.Target
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "done" {
		return nil, engine.InvalidCode("validation.finance.import_undo_only_completed", "status", "si annullano solo gli import completati")
	}
	var deleted int64
	if target == TargetHours {
		// i costi calcolati dalle ore se ne vanno con loro (on delete cascade)
		deleted, err = q.DeleteRunHours(ctx, &runID)
	} else {
		deleted, err = q.DeleteRunCosts(ctx, &runID)
	}
	if err != nil {
		return nil, err
	}
	if err := q.MarkRunRolledBack(ctx, runID); err != nil {
		return nil, err
	}
	if err := s.audTyped(ctx, tx, actor, "import.rollback", "import_run", runID, importRollbackAudit{Deleted: deleted}); err != nil {
		return nil, err
	}
	return s.run(ctx, tx, runID)
}
