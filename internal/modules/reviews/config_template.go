package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Modelli di questionario, versionati come i processi e le scorecard

// TemplateVersion è una versione di un modello.
type TemplateVersion struct {
	ID          string      `json:"id"`
	Key         string      `json:"key"`
	Version     int         `json:"version"`
	Status      string      `json:"status"` // draft | published | superseded
	Name        string      `json:"name"`
	Notes       string      `json:"notes"`
	CreatedAt   time.Time   `json:"created_at"`
	PublishedAt *time.Time  `json:"published_at"`
	PublishedBy *string     `json:"published_by"`
	Reviews     int         `json:"reviews"` // valutazioni legate a questa versione
	Definition  *Definition `json:"definition,omitempty"`
}

// templateVersions legge le versioni dei modelli, tutte o quelle di una chiave (e di un numero).
func templateVersions(ctx context.Context, tx pgx.Tx, key *string, version *int32) ([]*TemplateVersion, error) {
	rows, err := reviewsql.New(tx).TemplateVersions(ctx, reviewsql.TemplateVersionsParams{Key: key, Version: version})
	if err != nil {
		return nil, err
	}
	var out []*TemplateVersion
	for _, r := range rows {
		v := &TemplateVersion{ID: r.ID, Key: r.Key, Version: int(r.Version), Status: r.Status, Name: r.Name, Notes: r.Notes, CreatedAt: r.CreatedAt,
			PublishedAt: r.PublishedAt, PublishedBy: r.PublishedBy, Reviews: int(r.Reviews), Definition: &Definition{}}
		if err := json.Unmarshal(r.Definition, v.Definition); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// Template è un modello con versione corrente, bozza e storia delle versioni.
type Template struct {
	Key           string             `json:"key"`
	Name          string             `json:"name"`
	Current       *TemplateVersion   `json:"current"`
	Draft         *TemplateVersion   `json:"draft"`
	DraftProblems []Problem          `json:"draft_problems,omitempty"`
	Versions      []*TemplateVersion `json:"versions"` // dalla più recente, senza definizione
	CanEdit       bool               `json:"can_edit"`
}

// Templates elenca i modelli (senza le definizioni).
func (s *Service) Templates(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Template, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	vs, err := templateVersions(ctx, tx, nil, nil)
	if err != nil {
		return nil, err
	}
	out := []Template{}
	for _, v := range vs {
		if len(out) == 0 || out[len(out)-1].Key != v.Key {
			out = append(out, Template{Key: v.Key, Name: v.Name, Versions: []*TemplateVersion{}, CanEdit: scope.Can(engine.AreaReviews, engine.KindReviewTemplate, v.Key)})
		}
		t := &out[len(out)-1]
		light := *v
		light.Definition = nil
		t.Versions = append(t.Versions, &light)
		switch v.Status {
		case "published":
			t.Current, t.Name = &light, v.Name
		case "draft":
			t.Draft = &light
		}
	}
	return out, nil
}

// Template restituisce un modello con le definizioni della versione corrente e della bozza.
func (s *Service) Template(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Template, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	canEdit, err := engine.CanConfigure(ctx, tx, actor, engine.AreaReviews, engine.KindReviewTemplate, key)
	if err != nil {
		return nil, err
	}
	vs, err := templateVersions(ctx, tx, &key, nil)
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, engine.ErrNotFound
	}
	t := &Template{Key: key, Name: vs[0].Name, Versions: []*TemplateVersion{}, CanEdit: canEdit}
	for _, v := range vs {
		switch v.Status {
		case "published":
			t.Current, t.Name = v, v.Name
		case "draft":
			t.Draft = v
			t.DraftProblems = v.Definition.Validate()
			more, err := s.configProblems(ctx, tx, v.Definition)
			if err != nil {
				return nil, err
			}
			t.DraftProblems = append(t.DraftProblems, more...)
			if more, err = answersProblems(ctx, tx, key, v.Definition); err != nil {
				return nil, err
			}
			t.DraftProblems = append(t.DraftProblems, more...)
		}
		light := *v
		light.Definition = nil
		t.Versions = append(t.Versions, &light)
	}
	return t, nil
}

// TemplateVersionByNumber restituisce una versione per numero (per vedere quelle precedenti).
func (s *Service) TemplateVersionByNumber(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, n int) (*TemplateVersion, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	number, err := sqlval.Int32(n)
	if err != nil {
		return nil, err
	}
	vs, err := templateVersions(ctx, tx, &key, &number)
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, engine.ErrNotFound
	}
	return vs[0], nil
}

// SaveTemplateDraft crea o sostituisce la bozza del modello (una chiave nuova crea il
// modello). Salva anche con errori, che tornano in DraftProblems: la pubblicazione li rifiuta.
func (s *Service) SaveTemplateDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, raw []byte, notes string) (*Template, error) {
	if err := requireTemplate(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	if !keyRe.MatchString(key) {
		return nil, engine.InvalidValue("key", "chiave del modello non valida (minuscole, cifre e _)")
	}
	d, err := DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	if err := saveTemplateDraft(ctx, tx, actor, key, d, notes); err != nil {
		return nil, err
	}
	return s.Template(ctx, tx, actor, key)
}

func saveTemplateDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, d *Definition, notes string) error {
	def, _ := json.Marshal(d)
	name := strings.TrimSpace(d.Name)
	if name == "" {
		name = key
	}
	q := reviewsql.New(tx)
	by := sqlval.OptionalString(actor.MemberID)
	n, err := q.UpdateTemplateDraft(ctx, reviewsql.UpdateTemplateDraftParams{Key: key, Definition: def, Name: name, Description: d.Description, Notes: notes, CreatedBy: by})
	if err != nil {
		return err
	}
	if n == 0 {
		if err := q.InsertTemplateDraft(ctx, reviewsql.InsertTemplateDraftParams{ID: db.NewID(), Key: key, Name: name, Description: d.Description,
			Definition: def, Notes: notes, CreatedBy: by}); err != nil {
			return err
		}
	}
	return auditCfg(ctx, tx, actor, "questionnaire.draft", "questionnaire_template", "", cfgKey{key})
}

// DiscardTemplateDraft scarta la bozza.
func (s *Service) DiscardTemplateDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) error {
	if err := requireTemplate(ctx, tx, actor, key); err != nil {
		return err
	}
	n, err := reviewsql.New(tx).DeleteTemplateDraft(ctx, key)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return auditCfg(ctx, tx, actor, "questionnaire.discard", "questionnaire_template", "", cfgKey{key})
}

// PublishTemplate pubblica la bozza: le nuove valutazioni useranno questa versione, quelle
// già aperte restano sulla loro.
func (s *Service) PublishTemplate(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, notes string) (*Template, error) {
	if err := requireTemplate(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	q := reviewsql.New(tx)
	draft, err := q.LockTemplateDraft(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidCode("validation.no_draft", "draft", "non c'è una bozza da pubblicare")
	}
	if err != nil {
		return nil, err
	}
	id := draft.ID
	d, err := DecodeDefinition(draft.Definition)
	if err != nil {
		return nil, err
	}
	ps := d.Validate()
	more, err := s.configProblems(ctx, tx, d)
	if err != nil {
		return nil, err
	}
	if ps = append(ps, more...); hasErrors(ps) {
		return nil, &InvalidDefinition{Problems: ps}
	}
	if err := q.SupersedePublishedTemplate(ctx, key); err != nil {
		return nil, err
	}
	if notes != "" {
		if err := q.SetTemplateNotes(ctx, reviewsql.SetTemplateNotesParams{ID: id, Notes: notes}); err != nil {
			return nil, err
		}
	}
	if err := q.PublishTemplateDraft(ctx, reviewsql.PublishTemplateDraftParams{ID: id, PublishedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := auditCfg(ctx, tx, actor, "questionnaire.publish", "questionnaire_template", id, cfgKeyVersion{key, int(draft.Version)}); err != nil {
		return nil, err
	}
	return s.Template(ctx, tx, actor, key)
}

// loadTemplateVersion legge la definizione di una versione. Le versioni pubblicate sono
// immutabili: si tengono in memoria (l'id è unico tra i tenant e arriva da una query
// già filtrata dalla RLS, come per i processi).
func loadTemplateVersion(ctx context.Context, tx pgx.Tx, id string) (*Definition, int, error) {
	if c, ok := templateCache.Load(id); ok {
		e := c.(cachedTemplate)
		return e.def, e.version, nil
	}
	row, err := reviewsql.New(tx).TemplateDefinition(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	d := &Definition{}
	if err := json.Unmarshal(row.Definition, d); err != nil {
		return nil, 0, err
	}
	version := int(row.Version)
	if row.Status != "draft" {
		templateCache.Store(id, cachedTemplate{def: d, version: version})
	}
	return d, version, nil
}
