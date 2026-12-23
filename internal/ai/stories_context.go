package ai

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/ai/masking"
	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/platform/clip"
	"regia/internal/platform/sqlval"
)

// storiesContext legge le fonti con i permessi della persona e scrive il messaggio per il modello.
// Restituisce anche i titoli delle story esistenti (per i doppioni) e gli elementi citati.
func (s *Service) storiesContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, epic *engine.Element, read *StoriesRead, masker *masking.Masker) (string, []string, []string, error) {
	sr := &storiesReader{s: s, tx: tx, actor: actor, read: read, q: aisql.New(tx), ids: []string{epic.ID}, appIDs: []string{}}

	// Da dove nasce l'epic: l'impatto (con la richiesta) o il work package (con il progetto).
	if epic.ParentID != nil {
		if parent := sr.get(ctx, *epic.ParentID); parent != nil {
			if err := sr.readOrigin(ctx, parent); err != nil {
				return "", nil, nil, err
			}
		}
	}
	if sr.ob.Len() == 0 {
		sr.ob.WriteString("l'epic non nasce da un impatto né da un work package\n")
	}

	// Applicazioni coinvolte: quella dell'impatto o del work package e quelle collegate all'epic.
	ab, err := sr.applicationsText(ctx, epic)
	if err != nil {
		return "", nil, nil, err
	}

	// Story già sotto l'epic (anche chiuse; non le annullate).
	sb, titles, err := sr.existingStories(ctx, epic)
	if err != nil {
		return "", nil, nil, err
	}

	var eb strings.Builder
	fmt.Fprintf(&eb, "epic: %s «%s» · fase: %s\n", epic.Key, epic.Title, epic.State)
	fmt.Fprintf(&eb, "descrizione:\n  %s\n", indent(clip.Runes(strings.TrimSpace(epic.BodyText), stBodyRunes)))

	user := tools.Data("epic", masker.Mask(eb.String())) + "\n\n" + tools.Data("origin", masker.Mask(sr.ob.String())) + "\n\n" +
		tools.Data("applications", masker.Mask(ab)) + "\n\n" + tools.Data("existing_stories", masker.Mask(sb))
	return user, titles, sr.ids, nil
}

// storiesReader raccoglie le letture, con i permessi della persona, che servono al messaggio sulle story.
type storiesReader struct {
	s      *Service
	tx     pgx.Tx
	actor  engine.Actor
	read   *StoriesRead
	q      *aisql.Queries
	ids    []string
	appIDs []string
	ob     strings.Builder
}

// get legge un elemento; nil se la persona non lo vede (o è sparito).
func (r *storiesReader) get(ctx context.Context, id string) *engine.Element {
	el, err := r.s.o.Tools.Engine.Get(ctx, r.tx, r.actor, id)
	if err != nil {
		return nil
	}
	return el
}

// addApp tiene l'applicazione una volta sola.
func (r *storiesReader) addApp(id *string) {
	if id != nil && *id != "" && !slices.Contains(r.appIDs, *id) {
		r.appIDs = append(r.appIDs, *id)
	}
}

// origin scrive una riga dell'origine dell'epic e ne segna l'elemento fra quelli letti.
func (r *storiesReader) origin(what string, el *engine.Element, extra string) {
	r.ids = append(r.ids, el.ID)
	r.read.Origin = append(r.read.Origin, el.Key)
	fmt.Fprintf(&r.ob, "- %s %s «%s» · fase: %s%s\n  %s\n", what, el.Key, el.Title, el.State, extra,
		indent(clip.Runes(strings.TrimSpace(el.BodyText), stOriginRunes)))
}

// readOrigin descrive il genitore dell'epic (impatto, work package o altro) con ciò da cui nasce.
func (r *storiesReader) readOrigin(ctx context.Context, parent *engine.Element) error {
	switch parent.TypeKey {
	case "impact":
		im, err := r.q.ImpactOrigin(ctx, parent.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		reqID, appID := sqlval.OptionalString(im.RequestID), sqlval.OptionalString(im.ApplicationID)
		extra := ""
		if im.ChangeKind != "" {
			extra = " · intervento: " + im.ChangeKind
		}
		r.origin("impatto", parent, extra)
		r.addApp(appID)
		if reqID != nil {
			if req := r.get(ctx, *reqID); req != nil {
				r.origin("richiesta", req, "")
			}
		}
	case "work_package":
		return r.readWorkPackageOrigin(ctx, parent)
	default:
		r.origin("genitore ("+parent.TypeName+")", parent, "")
	}
	return nil
}

// readWorkPackageOrigin descrive il work package con il suo progetto, l'impatto e la richiesta.
func (r *storiesReader) readWorkPackageOrigin(ctx context.Context, parent *engine.Element) error {
	wp, err := r.q.WorkPackageOrigin(ctx, parent.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	projID, appID, impID := sqlval.OptionalString(wp.ProjectID), wp.ApplicationID, wp.ImpactID
	r.origin("work package", parent, "")
	r.addApp(appID)
	if projID != nil {
		if pr := r.get(ctx, *projID); pr != nil {
			r.origin("progetto", pr, "")
		}
	}
	if impID != nil {
		if im := r.get(ctx, *impID); im != nil {
			r.origin("impatto", im, "")
			reqID, _ := r.q.ImpactRequestID(ctx, im.ID)
			if reqID != "" {
				if req := r.get(ctx, reqID); req != nil {
					r.origin("richiesta", req, "")
				}
			}
		}
	}
	return nil
}

// applicationsText elenca le applicazioni coinvolte, quelle dell'origine e quelle collegate all'epic.
func (r *storiesReader) applicationsText(ctx context.Context, epic *engine.Element) (string, error) {
	linked, err := r.q.ElementLinksOfEpic(ctx, epic.ID)
	if err != nil {
		return "", err
	}
	for i := range linked {
		r.addApp(&linked[i])
	}
	var ab strings.Builder
	for _, id := range r.appIDs {
		if r.read.Applications >= stApps {
			break
		}
		app := r.get(ctx, id)
		if app == nil {
			continue
		}
		code, _ := r.q.ApplicationCode(ctx, app.ID)
		r.ids = append(r.ids, app.ID)
		r.read.Applications++
		fmt.Fprintf(&ab, "- %s «%s»", app.Key, app.Title)
		if code != nil && *code != "" {
			fmt.Fprintf(&ab, " [%s]", *code)
		}
		ab.WriteString("\n")
		if d := strings.TrimSpace(app.BodyText); d != "" {
			fmt.Fprintf(&ab, "  %s\n", indent(clip.Runes(d, stAppRunes)))
		}
	}
	if ab.Len() == 0 {
		ab.WriteString("nessuna applicazione\n")
	}
	return ab.String(), nil
}

// existingStories elenca le story già sotto l'epic, con i titoli per evitare i doppioni.
func (r *storiesReader) existingStories(ctx context.Context, epic *engine.Element) (string, []string, error) {
	children, err := r.q.StoriesUnderEpic(ctx, aisql.StoriesUnderEpicParams{ParentID: epic.ID, MaxRows: stExisting})
	if err != nil {
		return "", nil, err
	}
	var titles []string
	var sb strings.Builder
	for _, id := range children {
		st := r.get(ctx, id)
		if st == nil {
			continue
		}
		titles = append(titles, st.Title)
		r.ids = append(r.ids, st.ID)
		fmt.Fprintf(&sb, "- %s «%s» · fase: %s\n", st.Key, st.Title, st.State)
		if c, _ := st.Fields[FieldAcceptanceCriteria].(string); strings.TrimSpace(c) != "" {
			fmt.Fprintf(&sb, "  criteri: %s\n", indent(clip.Runes(strings.TrimSpace(c), 400)))
		}
	}
	r.read.Existing = len(titles)
	if sb.Len() == 0 {
		sb.WriteString("nessuna story\n")
	}
	return sb.String(), titles, nil
}
