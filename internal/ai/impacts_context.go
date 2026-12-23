package ai

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/ai/masking"
	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/platform/clip"
)

// impactsContext legge le fonti con i permessi della persona e scrive il messaggio per il modello.
func (s *Service) impactsContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, o *impOutcome, backtest bool, masker *masking.Masker) (string, *impFacts, []string, error) {
	req := o.request
	r := &impactsReader{s: s, tx: tx, actor: actor, o: o, backtest: backtest, q: aisql.New(tx), req: req,
		f:   &impFacts{apps: map[string]*impApp{}, byRef: map[string]*impApp{}, impacted: map[string]bool{}, asset: map[string][]string{}, similar: map[string][]string{}},
		ids: []string{req.ID}}
	o.keys = map[string]string{}

	// Impatti della richiesta: esclusi (o, nella prova, la verità del confronto).
	if err := r.readImpacted(ctx); err != nil {
		return "", nil, nil, err
	}

	// Unità e richiedente.
	unit, _ := r.q.RequestingUnitName(ctx, req.ID)
	rq, _ := r.q.RequestRequester(ctx, req.ID)

	// Catalogo: applicazioni non dismesse che la persona può leggere.
	catalog, all, err := r.readCatalog(ctx)
	if err != nil {
		return "", nil, nil, err
	}
	if err := r.readCatalogLinks(ctx, catalog); err != nil {
		return "", nil, nil, err
	}
	ab, err := r.citedAssets(ctx)
	if err != nil {
		return "", nil, nil, err
	}
	sb, err := r.similarRequests(ctx, unit, rq.ID)
	if err != nil {
		return "", nil, nil, err
	}
	catalog = r.rankCatalog(catalog)
	o.read.Catalog = len(catalog)
	cb := r.catalogText(catalog)
	ib := r.impactedText(all)
	rb := impRequestText(req, unit, rq.DisplayName)

	user := tools.Data("request", masker.Mask(rb)) + "\n\n" + tools.Data("cited_assets", masker.Mask(ab)) + "\n\n" +
		tools.Data("already_impacted", masker.Mask(ib)) + "\n\n" + tools.Data("catalog", masker.Mask(cb)) + "\n\n" +
		tools.Data("similar_requests", masker.Mask(sb))
	return user, r.f, r.ids, nil
}

// impactsReader raccoglie le letture, con i permessi della persona, che servono al messaggio sugli impatti.
type impactsReader struct {
	s        *Service
	tx       pgx.Tx
	actor    engine.Actor
	o        *impOutcome
	backtest bool
	q        *aisql.Queries
	req      *engine.Element
	f        *impFacts
	ids      []string
}

// readImpacted legge gli impatti della richiesta: esclusi dal catalogo o, nella prova, la verità del confronto.
func (r *impactsReader) readImpacted(ctx context.Context) error {
	impacted, err := r.q.RequestImpactApplications(ctx, r.req.ID)
	if err != nil {
		return err
	}
	for _, x := range impacted {
		if !r.backtest {
			r.f.impacted[x.ApplicationID] = true
		} else if !x.Cancelled && !slices.Contains(r.o.truth, x.ApplicationID) {
			r.o.truth = append(r.o.truth, x.ApplicationID)
		}
	}
	return nil
}

// readCatalog legge le applicazioni non dismesse che la persona può leggere; restituisce anche l'elenco intero.
func (r *impactsReader) readCatalog(ctx context.Context) ([]*impApp, []architecture.Application, error) {
	all, err := r.s.o.Tools.Arch.Applications(ctx, r.tx, "")
	if err != nil {
		return nil, nil, err
	}
	var catalog []*impApp
	for _, a := range all {
		if a.StateCategory == "done" || a.StateCategory == "cancelled" {
			continue
		}
		if ok, err := r.s.o.Tools.Engine.CanRead(ctx, r.tx, r.actor, a.ID); err != nil {
			return nil, nil, err
		} else if !ok {
			continue
		}
		x := &impApp{id: a.ID, key: a.Key, name: a.Name, desc: strings.TrimSpace(a.Description), code: a.Code, team: a.Team, crit: a.Criticality}
		r.f.apps[a.ID] = x
		r.f.byRef[strings.ToLower(a.Key)] = x
		if a.Code != nil && *a.Code != "" {
			r.f.byRef[strings.ToLower(*a.Code)] = x
		}
		r.o.keys[a.ID] = a.Key
		catalog = append(catalog, x)
	}
	return catalog, all, nil
}

// readCatalogLinks legge capability e dipendenze fra le applicazioni del catalogo.
func (r *impactsReader) readCatalogLinks(ctx context.Context, catalog []*impApp) error {
	f := r.f
	appIDs := make([]string, 0, len(catalog))
	for _, x := range catalog {
		appIDs = append(appIDs, x.id)
	}
	caps, err := r.q.ApplicationCapabilities(ctx, appIDs)
	if err != nil {
		return err
	}
	for _, c := range caps {
		if a := f.apps[c.SourceID]; a != nil && len(a.caps) < 8 {
			a.caps = append(a.caps, c.Title)
		}
	}
	deps, err := r.q.ApplicationDependencies(ctx, appIDs)
	if err != nil {
		return err
	}
	for _, d := range deps {
		a, b := f.apps[d.SourceID], f.apps[d.TargetID]
		if a != nil && b != nil && !slices.Contains(a.deps, d.TargetID) {
			a.deps = append(a.deps, d.TargetID)
			b.users = append(b.users, d.SourceID)
		}
	}
	return nil
}

// citedAssets elenca gli asset citati dalla richiesta e le applicazioni che li compongono o li usano.
func (r *impactsReader) citedAssets(ctx context.Context) (string, error) {
	f := r.f
	var ab strings.Builder
	assets, err := r.q.RequestAssets(ctx, r.req.ID)
	if err != nil {
		return "", err
	}
	for _, as := range assets {
		if ok, err := r.s.o.Tools.Engine.CanRead(ctx, r.tx, r.actor, as.ID); err != nil {
			return "", err
		} else if !ok {
			continue
		}
		r.o.read.Assets++
		r.ids = append(r.ids, as.ID)
		comps, err := r.q.AssetComponents(ctx, as.ID)
		if err != nil {
			return "", err
		}
		var parts []string
		for _, c := range comps {
			if a := f.apps[c.TargetID]; a != nil {
				what := "la compone"
				if c.Key == "uses" {
					what = "la usa"
				}
				parts = append(parts, fmt.Sprintf("%s %s (%s)", a.key, a.name, what))
				if !slices.Contains(f.asset[a.id], as.Title) {
					f.asset[a.id] = append(f.asset[a.id], as.Title)
				}
			}
		}
		if len(parts) == 0 {
			fmt.Fprintf(&ab, "- %s: nessuna applicazione collegata\n", as.Title)
		} else {
			fmt.Fprintf(&ab, "- %s → %s\n", as.Title, strings.Join(parts, "; "))
		}
	}
	if ab.Len() == 0 {
		ab.WriteString("nessun asset citato\n")
	}
	return ab.String(), nil
}

// simReq è una richiesta simile del passato con i motivi per cui lo è.
type simReq struct {
	el  *engine.Element
	why []string
}

// collectSimilar trova le richieste simili con impatti: per testo, stesso richiedente, stessa unità.
func (r *impactsReader) collectSimilar(ctx context.Context, unit, requesterID string) ([]*simReq, error) {
	req := r.req
	var sims []*simReq
	byID := map[string]*simReq{}
	addSim := func(el *engine.Element, why string) {
		if el.ID == req.ID {
			return
		}
		if x := byID[el.ID]; x != nil {
			if !slices.Contains(x.why, why) {
				x.why = append(x.why, why)
			}
			return
		}
		x := &simReq{el: el, why: []string{why}}
		byID[el.ID] = x
		sims = append(sims, x)
	}
	withImpacts := func(id string) bool {
		ok, _ := r.q.RequestHasImpacts(ctx, id)
		return ok
	}
	texty, err := r.s.similar(ctx, r.tx, r.actor, []string{"business_request"}, req.Title, clip.Runes(req.BodyText, 2000), impSimilar+4)
	if err != nil {
		return nil, err
	}
	for _, el := range texty {
		if el.ID != req.ID && withImpacts(el.ID) {
			addSim(el, "testo simile")
		}
	}
	more := func(why string, found []string) error {
		for _, id := range found {
			el, err := r.s.o.Tools.Engine.Get(ctx, r.tx, r.actor, id)
			if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
				continue
			}
			if err != nil {
				return err
			}
			addSim(el, why)
		}
		return nil
	}
	if requesterID != "" {
		found, err := r.q.SimilarRequestsOfRequester(ctx, aisql.SimilarRequestsOfRequesterParams{MemberID: requesterID, RequestID: req.ID})
		if err == nil {
			err = more("stesso richiedente", found)
		}
		if err != nil {
			return nil, err
		}
	}
	if unit != "" {
		found, err := r.q.SimilarRequestsOfUnit(ctx, req.ID)
		if err == nil {
			err = more("stessa unità", found)
		}
		if err != nil {
			return nil, err
		}
	}
	return sims, nil
}

// similarRequests descrive le richieste simili con i loro impatti e segna sulle applicazioni da quali provengono.
func (r *impactsReader) similarRequests(ctx context.Context, unit, requesterID string) (string, error) {
	f := r.f
	sims, err := r.collectSimilar(ctx, unit, requesterID)
	if err != nil {
		return "", err
	}
	if len(sims) > impSimilar {
		sims = sims[:impSimilar]
	}
	var sb strings.Builder
	for _, x := range sims {
		apps, err := r.q.SimilarRequestImpactApplications(ctx, x.el.ID)
		if err != nil {
			return "", err
		}
		var names []string
		for _, id := range apps {
			if a := f.apps[id]; a != nil {
				names = append(names, a.key+" "+a.name)
				if !slices.Contains(f.similar[id], x.el.Key) {
					f.similar[id] = append(f.similar[id], x.el.Key)
				}
			}
		}
		if len(names) == 0 {
			continue
		}
		r.o.read.Similar++
		r.ids = append(r.ids, x.el.ID)
		fmt.Fprintf(&sb, "- %s «%s» (%s) · fase: %s\n  %s\n  impatti: %s\n", x.el.Key, x.el.Title, strings.Join(x.why, ", "), x.el.State,
			indent(clip.Runes(strings.TrimSpace(x.el.BodyText), impSimilarRunes)), strings.Join(names, "; "))
	}
	if sb.Len() == 0 {
		sb.WriteString("nessuna richiesta simile con impatti\n")
	}
	return sb.String(), nil
}

// rankCatalog mette prima le applicazioni legate da asset, richieste simili e impatti, poi quelle con
// più parole in comune con la richiesta; al massimo impCatalog, poi in ordine di nome.
func (r *impactsReader) rankCatalog(catalog []*impApp) []*impApp {
	f, req := r.f, r.req
	words := strings.Fields(strings.ToLower(searchWords(req.Title+" "+req.BodyText, 20)))
	for _, a := range catalog {
		switch {
		case len(f.asset[a.id]) > 0 || len(f.similar[a.id]) > 0:
			a.score = 1000
		case f.impacted[a.id]:
			a.score = 500
		}
		hay := strings.ToLower(a.name + " " + a.desc + " " + strings.Join(a.caps, " "))
		for _, w := range words {
			if len([]rune(w)) >= 4 && strings.Contains(hay, w) {
				a.score += 10
			}
		}
	}
	sort.SliceStable(catalog, func(i, j int) bool { return catalog[i].score > catalog[j].score })
	if len(catalog) > impCatalog {
		catalog = catalog[:impCatalog]
	}
	sort.SliceStable(catalog, func(i, j int) bool { return catalog[i].name < catalog[j].name })
	return catalog
}

// catalogText descrive le applicazioni del catalogo ridotto, con team, criticità, capability e dipendenze.
func (r *impactsReader) catalogText(catalog []*impApp) string {
	f := r.f
	var cb strings.Builder
	keysOf := func(list []string) string {
		var out []string
		for _, id := range list {
			if a := f.apps[id]; a != nil {
				out = append(out, a.key)
			}
		}
		return strings.Join(out, ", ")
	}
	for _, a := range catalog {
		fmt.Fprintf(&cb, "- %s «%s»", a.key, a.name)
		if a.code != nil && *a.code != "" {
			fmt.Fprintf(&cb, " [%s]", *a.code)
		}
		if a.team != nil {
			fmt.Fprintf(&cb, " · team: %s", *a.team)
		}
		if a.crit != nil {
			fmt.Fprintf(&cb, " · criticità: %s", *a.crit)
		}
		if len(a.caps) > 0 {
			fmt.Fprintf(&cb, " · capability: %s", strings.Join(a.caps, ", "))
		}
		if len(a.deps) > 0 {
			fmt.Fprintf(&cb, " · dipende da: %s", keysOf(a.deps))
		}
		if len(a.users) > 0 {
			fmt.Fprintf(&cb, " · usata da: %s", keysOf(a.users))
		}
		cb.WriteString("\n")
		if a.desc != "" {
			fmt.Fprintf(&cb, "  %s\n", indent(clip.Runes(a.desc, impAppRunes)))
		}
	}
	if cb.Len() == 0 {
		cb.WriteString("nessuna applicazione nel catalogo\n")
	}
	return cb.String()
}

// impactedText elenca le applicazioni già impattate dalla richiesta (e le conta).
func (r *impactsReader) impactedText(all []architecture.Application) string {
	var ib strings.Builder
	for _, a := range all {
		if x := r.f.apps[a.ID]; x != nil && r.f.impacted[a.ID] {
			fmt.Fprintf(&ib, "- %s «%s»\n", x.key, x.name)
			r.o.read.Impacted++
		}
	}
	if ib.Len() == 0 {
		ib.WriteString("nessuna\n")
	}
	return ib.String()
}

// impRequestText descrive la richiesta: chiave, fase, unità richiedente, richiedente e descrizione.
func impRequestText(req *engine.Element, unit, requester string) string {
	var rb strings.Builder
	fmt.Fprintf(&rb, "richiesta: %s «%s» · fase: %s\n", req.Key, req.Title, req.State)
	if unit != "" {
		fmt.Fprintf(&rb, "unità richiedente: %s\n", unit)
	}
	if requester != "" {
		fmt.Fprintf(&rb, "richiedente: %s\n", requester)
	}
	fmt.Fprintf(&rb, "descrizione:\n  %s\n", indent(clip.Runes(strings.TrimSpace(req.BodyText), impBodyRunes)))
	return rb.String()
}
