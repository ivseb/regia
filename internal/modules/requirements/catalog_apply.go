package requirements

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Applicazione delle baseline

func (s *Service) checkBaseline(ctx context.Context, tx pgx.Tx, a engine.Action) ([]string, error) {
	if a.Ref == "" {
		return []string{"indica in \"ref\" la chiave del catalogo"}, nil
	}
	d, _, err := currentCatalog(ctx, tx, a.Ref)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return []string{fmt.Sprintf("catalogo %q inesistente o senza una versione pubblicata", a.Ref)}, nil
	}
	if a.When != "" {
		if _, err := engine.ParseCondition(a.When); err != nil {
			return []string{"condizione dell'azione non valida: " + err.Error()}, nil
		}
	}
	if b := a.Params["baseline"]; b != "" && !slices.ContainsFunc(d.Baselines, func(x Baseline) bool { return x.Key == b }) {
		return []string{fmt.Sprintf("baseline %q inesistente nel catalogo %s", b, a.Ref)}, nil
	}
	return nil, nil
}

func (s *Service) actionBaseline(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if ok, err := typeExists(ctx, tx, TypeKey); err != nil || !ok {
		return "", err
	}
	keys, err := s.applyBaselines(ctx, tx, actor, el, a.Ref, a.Params["baseline"], a.When)
	if err != nil {
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			return ve.Msg, nil
		}
		return "", err
	}
	if len(keys) == 0 {
		return "", engine.ErrNoEffect
	}
	return fmt.Sprintf("catalogo %s: %d requisiti (%s)", a.Ref, len(keys), strings.Join(keys, ", ")), nil
}

// baselineOpts sono le opzioni con cui si applica un catalogo: l'azione del processo (una baseline,
// una condizione in più) oppure le risposte di un questionario (baseline e voci accese, senza la
// condizione della baseline: l'hanno già decisa le risposte).
type baselineOpts struct {
	Only       string   // una sola baseline (azione del processo)
	Baselines  []string // baseline da accendere (risposte del questionario)
	Items      []string // singole voci da accendere, al livello dell'oggetto (risposte del questionario)
	IgnoreWhen bool     // ignora la condizione della baseline
	When       string   // condizione in più sui fatti dell'impatto o del work package
	ReviewID   string   // la valutazione da cui nascono i requisiti (per la storia e la relazione «nasce da»)
}

// applyBaselines crea i requisiti delle baseline del catalogo che si applicano: quelle di
// applicazione per ogni impatto (o work package) attivo, o per quello indicato, la cui condizione è
// vera sui fatti dell'impatto, quelle di progetto sulla richiesta (o sul progetto). Le voci già
// presenti sullo stesso oggetto non si ripetono. Restituisce le chiavi dei requisiti creati.
func (s *Service) applyBaselines(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, catalog, only, when string) ([]string, error) {
	return s.applyCatalog(ctx, tx, actor, el, catalog, baselineOpts{Only: only, When: when})
}

// applyCatalogTo accende le baseline e le voci indicate dalle risposte di una valutazione, senza
// guardare la condizione delle baseline.
func (s *Service) applyCatalogTo(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, catalog string, baselines, items []string, reviewID string) ([]string, error) {
	return s.applyCatalog(ctx, tx, actor, el, catalog, baselineOpts{Baselines: baselines, Items: items, IgnoreWhen: true, ReviewID: reviewID})
}

// originRequest è la prima richiesta confluita nel progetto (nil se non ne ha).
func (s *Service) originRequest(ctx context.Context, tx pgx.Tx, sys engine.Actor, projectID string) (*engine.Element, error) {
	id, err := reqsql.New(tx).OriginRequest(ctx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.eng.Get(ctx, tx, sys, id)
}

// applyCatalog crea i requisiti del catalogo per l'oggetto: baseline che si applicano e voci accese dalle risposte.
func (s *Service) applyCatalog(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, catalog string, opt baselineOpts) ([]string, error) {
	d, version, err := currentCatalog(ctx, tx, catalog)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, engine.InvalidParams("validation.requirements.catalog_unpublished", "catalog", map[string]any{"catalog": catalog}, "catalogo %s senza una versione pubblicata", catalog)
	}
	top, units, err := s.catalogSubjects(ctx, tx, reader(actor.MemberID), el)
	if err != nil {
		return nil, err
	}
	var extra engine.Condition
	if opt.When != "" {
		if extra, err = engine.ParseCondition(opt.When); err != nil {
			return nil, engine.InvalidValue("when", "condizione non valida: %v", err)
		}
	}
	run := &catalogRun{s: s, actor: actor, d: d, version: version, catalog: catalog, opt: opt}
	if err := run.applyBaselines(ctx, tx, top, units, extra); err != nil {
		return nil, err
	}
	if err := run.applyItems(ctx, tx, top, units); err != nil {
		return nil, err
	}
	return run.created, nil
}

// applyBaselines applica, nell'ordine del catalogo, le baseline che valgono: quelle di progetto sul livello più alto, le altre su ogni applicazione.
func (cr *catalogRun) applyBaselines(ctx context.Context, tx pgx.Tx, top *subject, units []subject, extra engine.Condition) error {
	var topFacts engine.Facts
	var err error
	for _, b := range cr.d.Baselines {
		if cr.opt.Only != "" && b.Key != cr.opt.Only {
			continue
		}
		if cr.opt.IgnoreWhen && !slices.Contains(cr.opt.Baselines, b.Key) {
			continue // dalle risposte si accendono solo le baseline indicate
		}
		cond := engine.Condition{}
		if b.When != "" && !cr.opt.IgnoreWhen {
			if cond, err = engine.ParseCondition(b.When); err != nil {
				continue // la pubblicazione lo impedisce; per prudenza la baseline non si applica
			}
		}
		if b.Scope == "project" {
			if top == nil {
				continue
			}
			if err := cr.applyProjectBaseline(ctx, tx, b, cond, *top, &topFacts); err != nil {
				return err
			}
			continue
		}
		if err := cr.applyUnitBaseline(ctx, tx, b, cond, extra, units); err != nil {
			return err
		}
	}
	return nil
}

// applyItems crea le singole voci accese dalle risposte sull'oggetto della valutazione.
func (cr *catalogRun) applyItems(ctx context.Context, tx pgx.Tx, top *subject, units []subject) error {
	// Le singole voci accese dalle risposte nascono sull'oggetto della valutazione, al suo livello.
	if len(cr.opt.Items) > 0 {
		var own *subject
		switch {
		case top != nil:
			own = top
		case len(units) == 1:
			own = &units[0]
		}
		if own != nil {
			if err := cr.apply(ctx, tx, *own, "", cr.opt.Items); err != nil {
				return err
			}
		}
	}
	return nil
}

// catalogSubjects dice dove nascono i requisiti: top è l'oggetto dei requisiti di progetto (nil per un impatto o un work package), units sono gli impatti o i work package attivi.
func (s *Service) catalogSubjects(ctx context.Context, tx pgx.Tx, sys engine.Actor, el *engine.Element) (*subject, []subject, error) {
	var top *subject
	var units []subject
	switch el.TypeKey {
	case RequestType:
		top = &subject{req: el}
		ids, err := reqsql.New(tx).ActiveImpactIDs(ctx, el.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, id := range ids {
			imp, err := s.eng.Get(ctx, tx, sys, id)
			if err != nil {
				return nil, nil, err
			}
			units = append(units, subject{req: el, imp: imp})
		}
	case ImpactType:
		req, err := s.eng.Get(ctx, tx, sys, sqlval.Deref(el.ParentID))
		if err != nil {
			return nil, nil, err
		}
		units = []subject{{req: req, imp: el}}
	case ProjectType:
		origin, err := s.originRequest(ctx, tx, sys, el.ID)
		if err != nil {
			return nil, nil, err
		}
		top = &subject{proj: el, req: origin}
		ids, err := reqsql.New(tx).ActiveWorkPackageIDs(ctx, el.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, id := range ids {
			wp, err := s.eng.Get(ctx, tx, sys, id)
			if err != nil {
				return nil, nil, err
			}
			units = append(units, subject{proj: el, req: origin, wp: wp})
		}
	case WorkPackageType:
		proj, err := s.eng.Get(ctx, tx, sys, sqlval.Deref(el.ParentID))
		if err != nil {
			return nil, nil, err
		}
		origin, err := s.originRequest(ctx, tx, sys, proj.ID)
		if err != nil {
			return nil, nil, err
		}
		units = []subject{{proj: proj, req: origin, wp: el}}
	default:
		return nil, nil, engine.InvalidCode("validation.requirements.baseline_element", "element", "le baseline si applicano a richieste, impatti, progetti e work package")
	}
	return top, units, nil
}

// catalogRun tiene ciò che serve a creare i requisiti di un catalogo e raccoglie le chiavi di quelli creati.
type catalogRun struct {
	s       *Service
	actor   engine.Actor
	d       *Definition
	version int
	catalog string
	opt     baselineOpts
	created []string
}

// newFrom prepara il requisito da creare per una voce del catalogo, risolvendo il team valutatore.
func (cr *catalogRun) newFrom(ctx context.Context, tx pgx.Tx, baseline string, it *Item) (NewRequirement, error) {
	in := NewRequirement{Title: it.Title, Text: it.Text, Category: it.Category, Origin: "catalog", CatalogKey: cr.catalog,
		CatalogVersion: cr.version, CatalogItemKey: it.Key, BaselineKey: baseline, Method: it.Verification.Method,
		Check: it.Verification.Check, Criterion: it.Verification.Criterion, VerifierRole: it.Verification.Role, ReviewID: cr.opt.ReviewID}
	if it.Verification.Team != "" {
		var err error
		in.VerifierTeamID, in.VerifierArea, err = verifierUnit(ctx, tx, it.Verification.Team, false)
		if errors.Is(err, pgx.ErrNoRows) {
			return in, engine.NotFound("verification", "team", "team valutatore %q inesistente", it.Verification.Team)
		}
		if err != nil {
			return in, err
		}
	}
	return in, nil
}

// apply crea sul soggetto i requisiti delle voci indicate (le voci che non esistono più si saltano).
func (cr *catalogRun) apply(ctx context.Context, tx pgx.Tx, sub subject, baseline string, keys []string) error {
	for _, k := range keys {
		it := cr.d.item(k)
		if it == nil {
			continue
		}
		in, err := cr.newFrom(ctx, tx, baseline, it)
		if err != nil {
			return err
		}
		r, err := cr.s.create(ctx, tx, cr.actor, sub, in)
		if err != nil {
			return err
		}
		if r != nil {
			cr.created = append(cr.created, r.Key)
		}
	}
	return nil
}

// applyProjectBaseline applica una baseline di progetto all'oggetto di livello alto, se la sua condizione è vera sui suoi fatti (letti una volta sola).
func (cr *catalogRun) applyProjectBaseline(ctx context.Context, tx pgx.Tx, b Baseline, cond engine.Condition, top subject, topFacts *engine.Facts) error {
	if !cond.Empty() {
		if *topFacts == nil {
			var err error
			if *topFacts, err = cr.s.eng.ElementFacts(ctx, tx, top.target()); err != nil {
				return err
			}
		}
		if !cond.Eval(*topFacts) {
			return nil
		}
	}
	return cr.apply(ctx, tx, top, b.Key, b.Items)
}

// applyUnitBaseline applica una baseline di applicazione a ogni impatto o work package su cui le condizioni sono vere.
func (cr *catalogRun) applyUnitBaseline(ctx context.Context, tx pgx.Tx, b Baseline, cond, extra engine.Condition, units []subject) error {
	for _, u := range units {
		if !cond.Empty() || !extra.Empty() {
			f, err := cr.s.eng.ElementFacts(ctx, tx, u.target())
			if err != nil {
				return err
			}
			if !cond.Eval(f) || !extra.Eval(f) {
				continue
			}
		}
		if err := cr.apply(ctx, tx, u, b.Key, b.Items); err != nil {
			return err
		}
	}
	return nil
}

// ApplyBaselines applica a mano le baseline di un catalogo a una richiesta o a un impatto
// (chi può creare requisiti). Serve anche per le richieste già oltre la fase della regola.
func (s *Service) ApplyBaselines(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, catalog string) ([]string, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	req := el
	if el.TypeKey == ImpactType || el.TypeKey == WorkPackageType {
		if req, err = s.eng.Get(ctx, tx, reader(actor.MemberID), sqlval.Deref(el.ParentID)); err != nil {
			return nil, err
		}
	}
	ok, err := s.canCreate(ctx, tx, actor, req, el)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	keys, err := s.applyBaselines(ctx, tx, actor, el, catalog, "", "")
	if err != nil {
		return nil, err
	}
	if keys == nil {
		keys = []string{}
	}
	return keys, audited(ctx, tx, actor, "requirement.baseline", el.TypeKey, el.ID, baselineAudit{Catalog: catalog, Created: len(keys)})
}

// PreviewItem è un'applicazione (o una richiesta) con l'esito della condizione.
type PreviewItem struct {
	ID      string            `json:"id"`
	Key     string            `json:"key"`
	Code    string            `json:"code,omitempty"`
	Title   string            `json:"title"`
	Matched bool              `json:"matched"`
	Facts   map[string]string `json:"facts"`
}

// PreviewCondition mostra su quali applicazioni (scope application) o richieste aperte
// (scope project) una condizione di baseline è vera, con i valori dei fatti usati.
func (s *Service) PreviewCondition(ctx context.Context, tx pgx.Tx, actor engine.Actor, condition, scope string) ([]PreviewItem, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	cond, err := engine.ParseCondition(condition)
	if err != nil {
		return nil, engine.InvalidParams("validation.requirements.condition_error", "condition", map[string]any{"detail": err.Error()}, "%v", err)
	}
	typ := "application"
	if scope == "project" {
		typ = RequestType
	}
	keys := cond.Keys()
	els, loaded, err := s.eng.PreviewElements(ctx, tx, reader(actor.MemberID), typ, keys)
	if err != nil {
		return nil, err
	}
	if loaded == nil && typ == RequestType {
		ids := make([]string, 0, len(els))
		for _, el := range els {
			ids = append(ids, el.ID)
		}
		ctx, err = s.WithRequestPreviews(ctx, tx, ids)
		if err != nil {
			return nil, err
		}
	}
	out := []PreviewItem{}
	for _, el := range els {
		f := loaded[el.ID]
		if f == nil {
			f, err = s.eng.ElementFacts(ctx, tx, el)
			if err != nil {
				return nil, err
			}
		}
		it := PreviewItem{ID: el.ID, Key: el.Key, Title: el.Title, Matched: cond.Eval(f), Facts: map[string]string{}}
		for _, k := range keys {
			vals := f[k]
			parts := make([]string, 0, len(vals))
			for _, v := range vals {
				if v != nil {
					parts = append(parts, fmt.Sprint(v))
				}
			}
			it.Facts[k] = strings.Join(parts, ", ")
		}
		if c, ok := f["code"]; ok && len(c) > 0 && c[0] != nil {
			it.Code = fmt.Sprint(c[0])
		}
		out = append(out, it)
	}
	slices.SortStableFunc(out, func(a, b PreviewItem) int {
		if a.Matched != b.Matched {
			if a.Matched {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Title, b.Title)
	})
	return out, nil
}
