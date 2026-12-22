package problems

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/problems/internal/problemsql"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// LinkInput registra un collegamento già creato altrove (la pull request di adozione).
type LinkInput struct {
	Kind   string `json:"kind"`
	Ref    string `json:"ref"`
	Action string `json:"action"`
	Target string `json:"target_ref"`
	Label  string `json:"target_label"`
	Note   string `json:"note"`
}

// AddLink registra che un'azione svolta in un altro modulo (eccezione, override, PR) nasce da questo problema.
func (s *Service) AddLink(ctx context.Context, tx pgx.Tx, actor engine.Actor, in LinkInput) (*Link, error) {
	if !actor.Has(rbac.ElementWrite) {
		return nil, engine.ErrForbidden
	}
	if !slices.Contains(Actions, in.Action) || in.Action == "work_item" {
		return nil, engine.InvalidValue("action", "azione non ammessa (%s)", strings.Join(Actions[1:], ", "))
	}
	if strings.TrimSpace(in.Target) == "" {
		return nil, engine.Required("target_ref", "indica che cosa è stato creato")
	}
	sub, err := s.resolve(ctx, tx, actor, in.Kind, in.Ref, "")
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	if err := problemsql.New(tx).InsertLink(ctx, problemsql.InsertLinkParams{ID: id, SourceKind: in.Kind, SourceRef: strings.TrimSpace(in.Ref),
		SourceLabel: clip.TrimmedRunes(sub.label, 300), ApplicationID: optionalTrim(sub.app), Action: in.Action, TargetRef: clip.TrimmedRunes(in.Target, 500),
		TargetLabel: clip.TrimmedRunes(in.Label, 500), Note: clip.TrimmedRunes(in.Note, 2000), CreatedBy: optionalTrim(actor.MemberID)}); err != nil {
		return nil, err
	}
	now := s.Now()
	return &Link{ID: id, Action: in.Action, Ref: in.Target, Label: in.Label, URL: urlOf(in.Target), At: &now}, nil
}

func urlOf(ref string) string {
	if strings.HasPrefix(ref, "https://") || strings.HasPrefix(ref, "http://") {
		return ref
	}
	return ""
}

func (s *Service) ensureRelation(ctx context.Context, tx pgx.Tx) error {
	return problemsql.New(tx).EnsureRelation(ctx, problemsql.EnsureRelationParams{ID: db.NewID(), Key: RelRaisedFrom})
}

func relate(ctx context.Context, tx pgx.Tx, actor engine.Actor, sourceID, targetID string) error {
	n, err := problemsql.New(tx).Relate(ctx, problemsql.RelateParams{ID: db.NewID(), Key: RelRaisedFrom, SourceID: sourceID, TargetID: targetID, CreatedBy: optionalTrim(actor.MemberID)})
	if err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	if err := engine.AddActivity(ctx, tx, sourceID, actor.MemberID, "relation", RelRaisedFrom, relationTarget{Target: targetID}, nil); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, targetID, actor.MemberID, "relation", RelRaisedFrom+".inverse", relationSource{Source: sourceID}, nil)
}

// Links elenca ciò che è stato fatto a partire dal problema: il lavoro creato da qui e, letti dagli
// altri moduli, eccezioni, deroghe, override e pull request di adozione.
func (s *Service) Links(ctx context.Context, tx pgx.Tx, kind, ref, appID string) ([]Link, error) {
	out := []Link{}
	rows, err := problemsql.New(tx).RegisteredLinks(ctx, problemsql.RegisteredLinksParams{Kind: kind, Ref: ref})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		l := Link{ID: r.ID, Action: r.Action, Ref: r.TargetRef, Label: r.TargetLabel, Status: r.Status, At: &r.CreatedAt, By: r.DisplayName}
		if r.ElementKey != "" {
			l.Element, l.Ref = r.ElementKey, r.ElementKey
		}
		l.URL = urlOf(l.Ref)
		out = append(out, l)
	}
	derived, err := s.derived(ctx, tx, kind, ref, appID)
	if err != nil {
		return nil, err
	}
	// Un collegamento registrato e quello letto dal modulo possono descrivere la stessa cosa.
	for _, d := range derived {
		if !slices.ContainsFunc(out, func(l Link) bool { return l.Action == d.Action && l.Ref == d.Ref }) {
			out = append(out, d)
		}
	}
	slices.SortStableFunc(out, func(a, b Link) int {
		switch {
		case a.At == nil || b.At == nil:
			return 0
		case a.At.Before(*b.At):
			return -1
		case a.At.After(*b.At):
			return 1
		}
		return 0
	})
	return out, nil
}

func (s *Service) derived(ctx context.Context, tx pgx.Tx, kind, ref, appID string) ([]Link, error) {
	q := problemsql.New(tx)
	var rows []derivedRow
	var err error
	switch kind {
	case KindFinding:
		rows, err = q.FindingDerivedLinks(ctx, ref)
	case KindGate:
		var r []problemsql.GateDerivedLinksRow
		r, err = q.GateDerivedLinks(ctx, ref)
		for _, x := range r {
			rows = append(rows, derivedRow(x))
		}
	case KindRequirement:
		var r []problemsql.RequirementDerivedLinksRow
		r, err = q.RequirementDerivedLinks(ctx, ref)
		for _, x := range r {
			rows = append(rows, derivedRow(x))
		}
	case KindAdherence:
		if appID == "" {
			return nil, nil
		}
		var r []problemsql.AdherenceDerivedLinksRow
		r, err = q.AdherenceDerivedLinks(ctx, appID)
		for _, x := range r {
			rows = append(rows, derivedRow(x))
		}
	default:
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Link
	for _, r := range rows {
		l := Link{Derived: true, ID: r.ID, Action: r.Action, Label: r.Label, Status: r.Status, URL: r.Url, At: &r.At, By: r.By, Ref: r.Ref}
		if kind == KindRequirement {
			l.Element = r.Ref
		}
		out = append(out, l)
	}
	return out, nil
}

// ElementLinks elenca i collegamenti dal lato del lavoro: da quali problemi nasce l'elemento.
type Origin struct {
	ID    string     `json:"id"`
	Kind  string     `json:"kind"`
	Ref   string     `json:"ref"`
	Label string     `json:"label"`
	At    *time.Time `json:"at"`
	By    *string    `json:"by"`
	// Application: l'applicazione del problema (chiave e nome).
	Application *AppRef `json:"application"`
}

// Origins elenca i problemi da cui nasce un elemento di lavoro.
func (s *Service) Origins(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Origin, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	rows, err := problemsql.New(tx).LinkOrigins(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out := []Origin{}
	for _, r := range rows {
		o := Origin{ID: r.ID, Kind: r.SourceKind, Ref: r.SourceRef, Label: r.SourceLabel, At: &r.CreatedAt, By: r.DisplayName}
		if r.AppID != nil {
			o.Application = &AppRef{ID: *r.AppID, Key: r.AppKey, Title: *r.AppTitle}
		}
		out = append(out, o)
	}
	return out, nil
}
