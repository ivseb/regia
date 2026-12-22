package evidence

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/coverage"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// AutoEvidence è un'evidenza automatica: un rilascio approvato, una scansione, una revisione
// degli accessi. È il punto di aggancio del modulo DevSecOps (collettore "devsecops.release")
// e di ogni altro collettore: l'evidenza si collega ai controlli indicati e a quelli iscritti
// al collettore (ext_control.collectors). Con lo stesso collettore e riferimento esterno
// l'invio è idempotente.
type AutoEvidence struct {
	Collector   string     `json:"collector"`
	ExternalRef string     `json:"external_ref"`
	Title       string     `json:"title"`
	Summary     string     `json:"summary"`
	URL         string     `json:"url"`
	Application string     `json:"application"` // codice (API-CLI) o chiave dell'applicazione; vuoto = tutto il tenant
	Controls    []string   `json:"controls"`
	OccurredAt  *time.Time `json:"occurred_at"`
	ValidUntil  string     `json:"valid_until"`
}

// AutoResult è l'esito di un invio automatico.
type AutoResult struct {
	Key      string   `json:"key"`
	Created  bool     `json:"created"`
	Controls []string `json:"controls"`
}

// RecordAutomatic registra un'evidenza automatica (grc.collect o grc.admin).
func (s *Service) RecordAutomatic(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AutoEvidence) (*AutoResult, error) {
	if !actor.Has(core.PermCollect) && !actor.Has(core.PermAdmin) {
		return nil, engine.ErrForbidden
	}
	if !CollectorRe.MatchString(in.Collector) || in.Collector == core.CollectorVerification {
		return nil, engine.InvalidValue("collector", "collettore non valido (es. devsecops.release)")
	}
	in.ExternalRef = strings.TrimSpace(in.ExternalRef)
	if in.ExternalRef == "" || len(in.ExternalRef) > 200 {
		return nil, engine.TooLong("external_ref", 200, "riferimento esterno obbligatorio (massimo 200 caratteri), per l'idempotenza")
	}
	if ok, err := core.Configured(ctx, tx); err != nil || !ok {
		return nil, errors.Join(err, engine.InvalidCode("validation.grc.module_not_configured", "collector", "modulo della conformità non configurato nel tenant"))
	}
	q := grcsql.New(tx)
	existing, err := q.AutoEvidenceByExternalRef(ctx, grcsql.AutoEvidenceByExternalRefParams{Collector: &in.Collector, ExternalRef: &in.ExternalRef})
	if err == nil {
		return &AutoResult{Key: sqlval.Deref(existing), Created: false, Controls: []string{}}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	sc, ids, err := s.autoScopeAndControls(ctx, tx, q, &in)
	if err != nil {
		return nil, err
	}
	at := s.Now().UTC().Truncate(time.Microsecond)
	from := at
	if in.OccurredAt != nil {
		from = in.OccurredAt.UTC().Truncate(time.Microsecond)
	}
	until, err := ParseDay("valid_until", in.ValidUntil)
	if err != nil {
		return nil, err
	}
	if until == nil {
		st, err := core.LoadSettings(ctx, tx)
		if err != nil {
			return nil, err
		}
		t := from.AddDate(0, 0, st.DefaultValidityDays)
		until = &t
	}
	el, err := s.insertAutoEvidence(ctx, tx, actor, q, in, sc, ids, from, at, until.UTC().Truncate(time.Microsecond))
	if err != nil {
		return nil, err
	}
	keys := []string{}
	if len(ids) > 0 {
		refs, err := q.ElementRefsByIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, r := range refs {
			keys = append(keys, sqlval.Deref(r))
		}
	}
	return &AutoResult{Key: el.Key, Created: true, Controls: keys}, nil
}

// autoScopeAndControls valida l'indirizzo e la sintesi, risolve il perimetro e raccoglie i controlli indicati più quelli iscritti al collettore.
func (s *Service) autoScopeAndControls(ctx context.Context, tx pgx.Tx, q *grcsql.Queries, in *AutoEvidence) (coverage.Scope, []string, error) {
	var err error
	in.URL = strings.TrimSpace(in.URL)
	if in.URL != "" {
		if err := CheckURL(in.URL); err != nil {
			return coverage.Scope{}, nil, err
		}
	}
	if len(in.Summary) > 20000 {
		return coverage.Scope{}, nil, engine.InvalidCode("validation.grc.text_too_long", "summary", "sintesi troppo lunga")
	}
	sc := coverage.TenantScope
	if strings.TrimSpace(in.Application) != "" {
		if sc, err = s.ResolveScope(ctx, tx, "application", in.Application); err != nil {
			return coverage.Scope{}, nil, err
		}
	}
	ids := []string{}
	for _, k := range in.Controls {
		id, err := s.ControlRef(ctx, tx, k)
		if err != nil {
			return coverage.Scope{}, nil, engine.NotFound("controls", "control", "controllo %q inesistente", k)
		}
		ids = append(ids, id)
	}
	subscribed, err := q.ControlsSubscribedToCollector(ctx, in.Collector)
	if err != nil {
		return coverage.Scope{}, nil, err
	}
	for _, id := range subscribed {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return sc, ids, nil
}

// insertAutoEvidence crea l'elemento, lo firma a nome del collettore, lo collega ai controlli e lo scrive nel registro.
func (s *Service) insertAutoEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *grcsql.Queries, in AutoEvidence, sc coverage.Scope, ids []string, from, at, u time.Time) (*engine.Element, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = in.Collector + " " + in.ExternalRef
	}
	el, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: core.SpaceKey, TypeKey: core.EvidenceType, Title: title, BodyText: strings.TrimSpace(in.Summary)})
	if err != nil {
		return nil, err
	}
	kind := "automatic"
	if strings.HasPrefix(in.Collector, "devsecops.") {
		kind = "release"
	}
	elT, ou := coverage.ScopeTargets(sc)
	target := sc.ID
	sig := sigInput{id: el.ID, kind: kind, title: el.Title, body: strings.TrimSpace(in.Summary), url: in.URL, scopeKind: sc.Kind, target: target,
		attachments: []string{}, validFrom: from, validUntil: &u, signer: "collector:" + in.Collector + ":" + actor.MemberID, at: at}
	signature := sig.signature()
	if err := q.InsertAutoEvidence(ctx, grcsql.InsertAutoEvidenceParams{ElementID: el.ID, Collector: &in.Collector, ExternalRef: &in.ExternalRef,
		Kind: kind, Url: sqlval.OptionalString(in.URL), ScopeKind: sc.Kind, TargetElementID: elT, TargetOrgUnitID: ou, ValidFrom: from,
		ValidUntil: &u, By: sqlval.OptionalString(actor.MemberID), ValidatedAt: &at, Signature: &signature}); err != nil {
		return nil, err
	}
	if err := linkControls(ctx, tx, el.ID, ids); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.evidence.automatic", core.EvidenceType, el.ID, map[string]any{"collector": in.Collector,
		"external_ref": in.ExternalRef, "controls": ids}); err != nil {
		return nil, err
	}
	return el, nil
}
