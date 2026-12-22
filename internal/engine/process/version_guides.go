package process

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/sqlval"
)

// Guide è un riferimento utile a chi lavora sulla richiesta: un documento, un link o una pagina Knowledge.
type Guide struct {
	ID       string  `json:"id"`
	Phase    *string `json:"phase"` // null = guida dell'intero processo
	Kind     string  `json:"kind"`  // document | link | knowledge
	Title    string  `json:"title"`
	Target   string  `json:"target"` // indirizzo, oppure chiave della pagina Knowledge
	Position int     `json:"position"`
}

// GuideInput crea o modifica una guida.
type GuideInput struct {
	Phase    *string `json:"phase"`
	Kind     string  `json:"kind"`
	Title    string  `json:"title"`
	Target   string  `json:"target"`
	Position *int    `json:"position"`
}

// Guides elenca le guide del processo (la lettura è di tutti, dentro il tenant).
func (s *Service) Guides(ctx context.Context, tx pgx.Tx, ref string) ([]Guide, error) {
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	return guidesOf(ctx, tx, id)
}

func guidesOf(ctx context.Context, tx pgx.Tx, processID string) ([]Guide, error) {
	rows, err := elementsql.New(tx).ListProcessGuides(ctx, processID)
	if err != nil {
		return nil, err
	}
	list := make([]Guide, len(rows))
	for i, r := range rows {
		list[i] = Guide{ID: r.ID, Phase: r.Phase, Kind: r.Kind, Title: r.Title, Target: r.Target, Position: int(r.Position)}
	}
	return list, nil
}

// GuidesFor sono le guide che servono a chi lavora in una fase: quelle della fase e quelle di tutto il processo.
func (s *Service) GuidesFor(ctx context.Context, tx pgx.Tx, processID, phase string) ([]Guide, error) {
	all, err := guidesOf(ctx, tx, processID)
	if err != nil {
		return nil, err
	}
	out := []Guide{}
	for _, g := range all {
		if g.Phase == nil || strings.EqualFold(*g.Phase, phase) {
			out = append(out, g)
		}
	}
	return out, nil
}

func (in *GuideInput) check(ctx context.Context, tx pgx.Tx, processID string) error {
	in.Title, in.Target = strings.TrimSpace(in.Title), strings.TrimSpace(in.Target)
	if !slices.Contains([]string{"document", "link", "knowledge"}, in.Kind) {
		return core.Invalid("kind", "tipo di guida non valido: documento, link o pagina Knowledge")
	}
	if in.Title == "" || len([]rune(in.Title)) > 200 {
		return core.Invalid("title", "il titolo è obbligatorio (fino a 200 caratteri)")
	}
	if in.Target == "" || len(in.Target) > 2000 {
		return core.Invalid("target", "la destinazione è obbligatoria")
	}
	if in.Kind == "knowledge" {
		if strings.ContainsAny(in.Target, " /?#\\") {
			return core.Invalid("target", "indica la chiave della pagina Knowledge, per esempio DOC-12")
		}
	} else if !(strings.HasPrefix(in.Target, "https://") || strings.HasPrefix(in.Target, "http://") || (strings.HasPrefix(in.Target, "/") && !strings.HasPrefix(in.Target, "//"))) {
		return core.Invalid("target", "l'indirizzo deve iniziare con https://, http:// o /")
	}
	if in.Phase != nil {
		ph := strings.TrimSpace(*in.Phase)
		if ph == "" {
			in.Phase = nil
		} else {
			in.Phase = &ph
			ok, err := elementsql.New(tx).GuidePhaseExists(ctx, elementsql.GuidePhaseExistsParams{ProcessID: processID, Phase: ph})
			if err != nil {
				return err
			}
			if !ok {
				return core.Invalid("phase", "il processo non ha una fase %q", ph)
			}
		}
	}
	return nil
}

// CreateGuide allega una guida al processo o a una sua fase.
func (s *Service) CreateGuide(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, in GuideInput) (*Guide, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if err := in.check(ctx, tx, id); err != nil {
		return nil, err
	}
	q := elementsql.New(tx)
	pos, err := guidePosition(ctx, q, id, in.Position)
	if err != nil {
		return nil, err
	}
	g := &Guide{Phase: in.Phase, Kind: in.Kind, Title: in.Title, Target: in.Target, Position: int(pos)}
	if g.ID, err = q.InsertGuide(ctx, elementsql.InsertGuideParams{ProcessID: id, Phase: in.Phase, Kind: in.Kind, Title: in.Title,
		Target: in.Target, Position: pos, MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	return g, AuditProcess(ctx, tx, actor, "process.guide.add", id, map[string]any{"guide": g.ID, "kind": g.Kind})
}

// UpdateGuide sostituisce i dati di una guida.
func (s *Service) UpdateGuide(ctx context.Context, tx pgx.Tx, actor core.Actor, ref, guideID string, in GuideInput) (*Guide, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if err := in.check(ctx, tx, id); err != nil {
		return nil, err
	}
	position, err := element.OptionalInt32(in.Position)
	if err != nil {
		return nil, err
	}
	row, err := elementsql.New(tx).UpdateGuide(ctx, elementsql.UpdateGuideParams{ProcessID: id, GuideID: guideID, Phase: in.Phase,
		Kind: in.Kind, Title: in.Title, Target: in.Target, Position: position})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g := &Guide{ID: row.ID, Phase: row.Phase, Kind: row.Kind, Title: row.Title, Target: row.Target, Position: int(row.Position)}
	return g, AuditProcess(ctx, tx, actor, "process.guide.update", id, map[string]any{"guide": g.ID})
}

// DeleteGuide toglie una guida.
func (s *Service) DeleteGuide(ctx context.Context, tx pgx.Tx, actor core.Actor, ref, guideID string) error {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return err
	}
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return err
	}
	removed, err := elementsql.New(tx).DeleteGuide(ctx, elementsql.DeleteGuideParams{ProcessID: id, GuideID: guideID})
	if err != nil {
		return err
	}
	if removed == 0 {
		return core.ErrNotFound
	}
	return AuditProcess(ctx, tx, actor, "process.guide.remove", id, map[string]any{"guide": guideID})
}

// VersionNotice avvisa chi lavora su una richiesta ancora su una versione sostituita.
type VersionNotice struct {
	Kind           string     `json:"kind"` // deprecated
	ProcessKey     string     `json:"process_key"`
	ProcessName    string     `json:"process_name"`
	Version        int        `json:"version"`         // quella della richiesta
	CurrentVersion int        `json:"current_version"` // quella in vigore
	Since          time.Time  `json:"since"`
	EndsAt         *time.Time `json:"ends_at,omitempty"`
	// PhaseExists: la fase attuale esiste anche nella versione in vigore (la migrazione è diretta).
	PhaseExists bool `json:"phase_exists"`
	// CanMigrate: chi guarda può chiedere la migrazione (amministratore di processo); gli altri la chiedono a lui.
	CanMigrate bool `json:"can_migrate"`
	// Owners: nomi di chi è responsabile del processo (gruppi o persone); vuoto = l'amministratore.
	Owners []string `json:"owners"`
}

// VersionNoticeOf restituisce l'avviso per l'elemento, o nil se è sulla versione in vigore (o senza processo).
func (s *Service) VersionNoticeOf(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) (*VersionNotice, error) {
	if el.ProcessVersionID == nil {
		return nil, nil
	}
	n := &VersionNotice{Kind: "deprecated", Owners: []string{}}
	row, err := elementsql.New(tx).VersionNoticeRow(ctx, *el.ProcessVersionID)
	if err != nil {
		return nil, err
	}
	processID, status, since := row.ID, row.Status, row.DeprecatedAt
	n.ProcessKey, n.ProcessName, n.Version, n.EndsAt = row.Key, row.Name, int(row.Number), row.EffectiveTo
	if status != "superseded" || since == nil || since.After(time.Now()) {
		return nil, nil
	}
	n.Since = *since
	if n.CanMigrate, err = config.CanProcessKey(ctx, tx, actor, n.ProcessKey); err != nil {
		return nil, err
	}
	if n.Owners, err = config.ConfigOwnerNames(ctx, tx, config.AreaProcesses, config.KindProcess, n.ProcessKey); err != nil {
		return nil, err
	}
	published, err := processsql.New(tx).PublishedVersionOfProcess(ctx, processID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n.CurrentVersion = int(published.Number)
	cur, err := core.LoadVersion(ctx, tx, published.ID)
	if err != nil {
		return nil, err
	}
	for _, p := range cur.Phases {
		if strings.EqualFold(p.Name, el.State) {
			n.PhaseExists = true
		}
	}
	return n, nil
}

// GuideProcessOf dà l'id del processo dell'elemento (vuoto se non ne ha uno).
func (s *Service) GuideProcessOf(ctx context.Context, tx pgx.Tx, el *core.Element) (string, error) {
	if el.ProcessVersionID == nil {
		return "", nil
	}
	id, err := elementsql.New(tx).ProcessIDOfVersion(ctx, *el.ProcessVersionID)
	if err != nil {
		return "", fmt.Errorf("processo dell'elemento: %w", err)
	}
	return id, nil
}
