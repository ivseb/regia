package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Publish pubblica la bozza: diventa la versione corrente e le nuove richieste la usano.
// Gli elementi già avviati restano sulla loro versione (vedi Migrate). Le fasi nuove
// diventano opzioni dell'insieme di stati del tipo.
func (s *Service) Publish(ctx context.Context, tx pgx.Tx, actor core.Actor, ref, notes string) (*ProcessInfo, []core.Problem, error) {
	return s.PublishWith(ctx, tx, actor, ref, PublishInput{Notes: notes})
}

// PublishWith è Publish con data di entrata in vigore, data di fine e regola di transizione (versions.go).
func (s *Service) PublishWith(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, in PublishInput) (*ProcessInfo, []core.Problem, error) {
	notes := in.Notes
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, nil, err
	}
	id, typeID, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, nil, err
	}
	// Prima il registro, poi le righe: chi ha già scritto un evento e tocca le stesse fasi aspetterebbe noi, e noi lui.
	if err := audit.LockChain(ctx, tx); err != nil {
		return nil, nil, err
	}
	// Una pubblicazione alla volta per processo.
	q := processsql.New(tx)
	if err := q.LockProcessDefinition(ctx, id); err != nil {
		return nil, nil, err
	}
	draft, err := q.DraftVersion(ctx, id)
	vid, number, raw := draft.ID, int(draft.Number), draft.Definition
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, core.Invalid("draft", "non c'è nessuna bozza da pubblicare")
	}
	if err != nil {
		return nil, nil, err
	}
	w, err := DecodeDefinition(raw)
	if err != nil {
		return nil, nil, err
	}
	problems := Validate(w)
	changes, err := draftChanges(ctx, tx, vid)
	if err != nil {
		return nil, nil, err
	}
	refs, err := s.validateRefs(ctx, tx, w, typeID, changes)
	if err != nil {
		return nil, nil, err
	}
	problems = append(problems, refs...)
	if core.HasErrors(problems) {
		if err := RuleCodeError(problems); err != nil {
			return nil, problems, err
		}
		return nil, problems, core.Invalid("definition", "la bozza ha errori: correggili prima di pubblicare")
	}
	if err := ensurePhaseOptions(ctx, tx, typeID, w); err != nil {
		return nil, nil, err
	}
	if notes == "" {
		notes, _ = q.VersionNotes(ctx, vid)
	}
	if err := q.SetVersionNotes(ctx, processsql.SetVersionNotesParams{ID: vid, Notes: notes}); err != nil {
		return nil, nil, err
	}
	if err := s.publishVersion(ctx, tx, actor, id, typeID, vid, number, in, changes); err != nil {
		return nil, nil, err
	}
	p, err := s.GetProcess(ctx, tx, actor, id)
	return p, problems, err
}

// ensurePhaseOptions crea le opzioni di stato mancanti e aggiorna ordine, colore e categoria
// di quelle esistenti secondo la versione pubblicata. Le opzioni non più usate restano
// (servono alle versioni precedenti e alla storia).
func ensurePhaseOptions(ctx context.Context, tx pgx.Tx, typeID string, w *core.Workflow) error {
	q := processsql.New(tx)
	setID, err := q.ElementTypeStateSet(ctx, typeID)
	if err != nil {
		return err
	}
	if setID == nil {
		id := db.NewID()
		if err := q.InsertStateOptionSet(ctx, id); err != nil {
			return err
		}
		if err := q.SetElementTypeStateSet(ctx, processsql.SetElementTypeStateSetParams{ID: typeID, StateSetID: id}); err != nil {
			return err
		}
		setID = &id
	}
	for i, p := range w.Phases {
		color := sqlval.OptionalString(p.Color)
		lb := string(core.LabelsJSON(p.Labels))
		updated, err := q.UpdateStateOption(ctx, processsql.UpdateStateOptionParams{OptionSetID: *setID, Name: p.Name,
			Ordinal: int32(i), Category: p.Category, Color: color, Labels: []byte(lb)})
		if err != nil {
			return err
		}
		if updated == 0 {
			if err := q.InsertStateOption(ctx, processsql.InsertStateOptionParams{ID: db.NewID(), OptionSetID: *setID, Name: p.Name,
				Color: color, Ordinal: int32(i), Category: p.Category, Labels: []byte(lb)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// RestoreVersionToDraft riporta la definizione di una versione precedente nella bozza («Riporta
// la vN in bozza»). Non pubblica: la bozza si rivede e si pubblica come sempre (PublishWith),
// quindi regole, date di vigore e gli eventuali controlli di chi approva valgono come per ogni
// altra modifica. La bozza si scrive con SaveDraft (nota «Riportata la versione N»). Se c'è già
// una bozza aperta, la sostituisce solo con replace=true: altrimenti rifiuta.
// Audit: process.version_restore con la versione di origine.
func (s *Service) RestoreVersionToDraft(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, number int, replace bool) (*ProcessInfo, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	q := processsql.New(tx)
	status, err := versionStatusByNumber(ctx, q, id, number)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, core.ErrNotFound
		}
		return nil, err
	}
	if status == "draft" {
		return nil, core.Invalid("number", "la versione %d è già la bozza", number)
	}
	draftNumber, err := q.DraftVersionNumber(ctx, id)
	hasDraft := true
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		hasDraft = false
	}
	if hasDraft && !replace {
		return nil, core.Invalid("draft", "c'è già una bozza aperta (v%d): riportare la versione %d la sostituisce", draftNumber, number)
	}
	w, err := s.VersionDefinition(ctx, tx, actor, ref, number)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(w)
	if err != nil {
		return nil, err
	}
	info, err := s.SaveDraft(audit.WithExtra(ctx, "restored_from_version", number), tx, actor, ref, raw, fmt.Sprintf("Riportata la versione %d", number))
	if err != nil {
		return nil, err
	}
	if err := AuditProcess(ctx, tx, actor, "process.version_restore", id, map[string]any{"from_version": number, "replaced_draft": hasDraft}); err != nil {
		return nil, err
	}
	return info, nil
}
