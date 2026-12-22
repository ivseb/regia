package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Bundle è il formato di export e import (anche dei pacchetti di partenza).
type Bundle struct {
	Format      string    `json:"format"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Type        string    `json:"type"`
	Priority    int       `json:"priority"`
	AppliesWhen string    `json:"applies_when,omitempty"`
	Version     int       `json:"version,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	ExportedAt  string    `json:"exported_at,omitempty"`
	Definition  *Workflow `json:"definition"`
}

// Export restituisce la versione indicata (0 = corrente, altrimenti la bozza se non ce n'è una corrente).
func (s *Service) Export(ctx context.Context, tx pgx.Tx, actor Actor, ref string, number int) (*Bundle, error) {
	p, err := s.GetProcess(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	b := &Bundle{Format: BundleFormat, Key: p.Key, Name: p.Name, Description: p.Description, Type: p.TypeKey,
		Priority: p.Priority, AppliesWhen: p.AppliesWhen, ExportedAt: time.Now().UTC().Format(time.RFC3339)}
	for _, v := range p.Versions {
		if (number == 0 && v.Status == "published") || (number != 0 && v.Number == number) {
			b.Version, b.Notes = v.Number, v.Notes
			b.Definition, err = loadVersion(ctx, tx, v.ID)
			return b, err
		}
	}
	if number == 0 && p.Draft != nil {
		for _, v := range p.Versions {
			if v.Status == "draft" {
				b.Version, b.Notes = v.Number, v.Notes
			}
		}
		b.Definition = p.Draft
		return b, nil
	}
	return nil, ErrNotFound
}

// ParseBundle legge un bundle JSON, rifiutando i campi sconosciuti.
func ParseBundle(raw []byte) (*Bundle, error) {
	var head struct {
		Format     string          `json:"format"`
		Definition json.RawMessage `json:"definition"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, InvalidValue("bundle", "JSON non valido: %v", err)
	}
	if head.Format != BundleFormat {
		return nil, InvalidValue("format", "formato %q non riconosciuto (atteso %s)", head.Format, BundleFormat)
	}
	b := &Bundle{}
	if err := json.Unmarshal(raw, b); err != nil {
		return nil, InvalidValue("bundle", "JSON non valido: %v", err)
	}
	def, err := DecodeDefinition(head.Definition)
	if err != nil {
		return nil, err
	}
	b.Definition = def
	return b, nil
}

// Import porta un bundle nel tenant: se il processo esiste diventa la sua bozza,
// altrimenti si crea il processo. Con publish = true la bozza si pubblica subito.
func (s *Service) Import(ctx context.Context, tx pgx.Tx, actor Actor, b *Bundle, publish bool) (*ProcessInfo, []Problem, error) {
	if err := requireProcess(ctx, tx, actor, b.Key); err != nil {
		return nil, nil, err
	}
	notes := b.Notes
	if notes == "" {
		notes = "Importato"
	}
	id, _, err := resolveProcess(ctx, tx, b.Key)
	switch {
	case errors.Is(err, ErrNotFound):
		name, desc, when, prio := b.Name, b.Description, b.AppliesWhen, b.Priority
		if prio == 0 {
			prio = 100
		}
		p, err := s.CreateProcess(ctx, tx, actor, ProcessInput{Key: b.Key, Name: &name, Description: &desc, TypeKey: b.Type,
			Priority: &prio, AppliesWhen: &when}, b.Definition)
		if err != nil {
			return nil, nil, err
		}
		id = p.ID
		if err := saveDraft(ctx, tx, actor, id, b.Definition, notes); err != nil {
			return nil, nil, err
		}
	case err != nil:
		return nil, nil, err
	default:
		if err := saveDraft(ctx, tx, actor, id, b.Definition, notes); err != nil {
			return nil, nil, err
		}
	}
	if err := auditProcess(ctx, tx, actor, "process.import", id, map[string]any{"key": b.Key, "publish": publish}); err != nil {
		return nil, nil, err
	}
	if publish {
		return s.Publish(ctx, tx, actor, id, notes)
	}
	p, err := s.GetProcess(ctx, tx, actor, id)
	if err != nil {
		return nil, nil, err
	}
	return p, p.DraftProblems, nil
}
