package discovery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	dai "regia/internal/ai/discovery"
	"regia/internal/ai/queue"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
)

const (
	// pictureRunes è quanto testo si guarda insieme, circa 45 mila token: bastano per i punti di una sessantina di riunioni.
	pictureRunes = 160000
	pictureTime  = 30 * time.Minute
	// pictureTries: dopo due interruzioni del servizio si chiude, altrimenti resterebbe in corso per sempre.
	pictureTries = 2
)

// pictureSlot: un quadro alla volta, perché è la richiesta più lunga e le letture devono poter andare avanti.
var pictureSlot = make(chan struct{}, 1)

// pictureSoon scrive subito i quadri in coda, senza aspettare il prossimo giro.
func (s *Server) pictureSoon(ctx context.Context) {
	go func() {
		if _, err := s.pictureDue(context.WithoutCancel(ctx)); err != nil {
			s.Log.Warn("quadro delle Discovery", "error", err)
		}
	}()
}

// pictureDue scrive i quadri in coda, uno alla volta. Quelli che aspettano ancora una lettura restano per dopo.
func (s *Server) pictureDue(ctx context.Context) (int, error) {
	if s.Assistant == nil {
		return 0, nil
	}
	select {
	case pictureSlot <- struct{}{}:
		defer func() { <-pictureSlot }()
	default:
		return 0, nil
	}
	done := 0
	seen := map[string]bool{}
	for ctx.Err() == nil {
		due, err := dsc.DuePictures(ctx, s.DB.Owner)
		if err != nil {
			return done, err
		}
		// Ogni quadro si prova una volta per giro: uno che non si può prendere non deve far girare a vuoto.
		due = slices.DeleteFunc(due, func(d dsc.DuePicture) bool { return seen[d.TenantID] || seen[d.DiscoveryID] })
		if len(due) == 0 {
			return done, nil
		}
		seen[due[0].DiscoveryID] = true
		switch err := s.pictureOne(ctx, due[0]); {
		case errors.Is(err, errAiDown):
			seen[due[0].TenantID] = true
		case err != nil:
			return done, err
		default:
			done++
		}
	}
	return done, nil
}

// pictureRun è un quadro in corso a nome di chi l'ha chiesto. refs sono le fonti nell'ordine dei testi mandati.
type pictureRun struct {
	s       *Server
	e       *discoveryEnv
	due     dsc.DuePicture
	in      dai.PictureInput
	refs    []dsc.AssistantSource
	skipped []string
	run     *dai.Run
	// again: il quadro si riscrive dagli stessi testi, senza niente di nuovo.
	again bool
	// closed è ciò su cui le persone hanno già detto la loro, repeats quante voci nuove lo ripetevano.
	closed  []closedItem
	repeats int
}

// errTaken: lo stesso lavoro lo sta già facendo un altro.
var errTaken = errors.New("lavoro già preso da un altro")

// pictureOne scrive un quadro. Un esito negativo si scrive sul quadro: l'errore restituito è solo del servizio.
func (s *Server) pictureOne(ctx context.Context, d dsc.DuePicture) error {
	ctx, cancel := context.WithTimeout(queue.Background(ctx), pictureTime)
	defer cancel()
	if d.Tries >= pictureTries {
		return dsc.FailPicture(ctx, s.DB.Owner, d, "timeout")
	}
	actor, lang, err := s.Assistant.MemberActor(ctx, d.TenantID, d.MemberID)
	if err != nil && !errors.Is(err, ai.ErrForbidden) {
		return err
	}
	r := &pictureRun{s: s, due: d, run: &dai.Run{TenantID: d.TenantID, Actor: actor, Lang: lang}}
	if err == nil {
		r.e = &discoveryEnv{ctx: i18n.WithLang(ctx, lang), actor: actor, p: &auth.Principal{TenantID: d.TenantID, MemberID: d.MemberID, AccountID: actor.AccountID, MemberType: "standard"}}
		err = r.write()
	}
	return s.closeRun(ctx, r.e, r.run, "picture", d.DiscoveryID, err,
		func(ctx context.Context, reason string) error { return dsc.PausePicture(ctx, s.DB.Owner, d, reason) },
		func(ctx context.Context, reason string) error { return dsc.FailPicture(ctx, s.DB.Owner, d, reason) })
}

// closeRun chiude un lavoro lungo che non è riuscito: registra la spesa, poi lo rimette in attesa se il servizio AI non
// risponde, altrimenti lo chiude con il motivo. L'errore restituito è solo del servizio.
func (s *Server) closeRun(ctx context.Context, e *discoveryEnv, run *dai.Run, kind, id string, err error, pause, fail func(context.Context, string) error) error {
	if err == nil || errors.Is(err, errTaken) {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	if run.Tokens > 0 {
		e.ctx = ctx
		if err := s.discoveryTx(e, false, func(tx pgx.Tx) error {
			return dsc.AddUse(ctx, tx, id, kind, run.Cost, run.Tokens)
		}); ignoreGone(err) != nil {
			return err
		}
	}
	if waitsForAI(err, run) {
		if err := pause(ctx, failureCode(err)); err != nil {
			return err
		}
		return errAiDown
	}
	reason := failureCode(err)
	if ignoreGone(err) == nil || errors.Is(err, ai.ErrForbidden) {
		reason = "access"
	}
	return fail(ctx, reason)
}

// write prende il quadro, raccoglie i testi, chiama il modello e salva.
func (r *pictureRun) write() error {
	if err := r.s.discoveryTx(r.e, false, r.gather); err != nil {
		return err
	}
	defer r.s.keepLease(r.e.ctx, func(ctx context.Context) error { return dsc.KeepPicture(ctx, r.s.DB.Owner, r.due) })()
	found, err := r.s.discoveryAI().Picture(r.e.ctx, r.run, r.in)
	if err != nil {
		return err
	}
	found, r.repeats = r.withoutRepeats(found)
	r.e.ctx = context.WithoutCancel(r.e.ctx)
	return r.s.discoveryTx(r.e, false, func(tx pgx.Tx) error { return r.save(tx, found) })
}

// gather prende la prenotazione e mette insieme obiettivo, testi, scelte del gruppo e quadro di prima.
func (r *pictureRun) gather(tx pgx.Tx) error {
	e, id := r.e, r.due.DiscoveryID
	h, err := e.writable(tx, id, false)
	if err != nil {
		return err
	}
	if ok, err := dsc.ClaimPicture(e.ctx, tx, id); err != nil || !ok {
		if err == nil {
			err = errTaken
		}
		return err
	}
	r.in.Goal = h.Purpose()
	sources, err := dsc.SourcesForAssistant(e.ctx, tx, id, false)
	if err != nil {
		return err
	}
	points, err := dsc.Suggestions(e.ctx, tx, id, "", false)
	if err != nil {
		return err
	}
	picked := pickTexts(sources, points)
	r.in.Texts, r.refs, r.skipped = picked.texts, picked.refs, picked.skipped
	book, err := dsc.LoadNotebook(e.ctx, tx, id)
	if err != nil {
		return err
	}
	for _, t := range book.Topics {
		r.in.Areas = append(r.in.Areas, t.Title)
	}
	for _, d := range book.Decisions {
		if d.Chosen != nil {
			r.in.Decided = append(r.in.Decided, d.Question+" → "+d.Options[*d.Chosen].Text)
		}
	}
	before, err := dsc.LoadPicture(e.ctx, tx, id)
	if err != nil {
		return err
	}
	marks, err := dsc.PictureMarks(e.ctx, tx, id)
	if err != nil {
		return err
	}
	r.closed = closedItems(marks, book.Decisions)
	r.in.Reader = before.Name
	r.again = before.News == 0
	for _, x := range before.Items {
		// Chi riscrive dagli stessi testi non è contento di come è scritto: il modello ricopierebbe le frasi di prima anche
		// quando gli si chiede di no, quindi riceve solo le voci su cui una persona ha già detto qualcosa.
		if r.again && x.Mark == "" && x.By == "" {
			continue
		}
		r.in.Before = append(r.in.Before, dai.PictureBefore{ID: x.ID, Kind: x.Kind, Text: x.Text, Settled: settledMark(x)})
	}
	state, err := dsc.LoadAssistant(e.ctx, tx, id)
	r.run.Room = state.Limit - state.Spent
	return err
}

// settledMark: un fatto portato nel documento resta anche nel quadro; un disaccordo deciso e una domanda che
// ha avuto risposta no. Una domanda ancora senza risposta resta finché il materiale non la porta.
func settledMark(x dsc.PictureItem) bool {
	return x.Mark == "dropped" || x.Mark == "done" && (x.Kind == "conflict" || x.Kind == "gap")
}

// pickedTexts sono i testi scelti per il modello: refs le fonti nello stesso ordine, skipped quelle rimaste fuori.
type pickedTexts struct {
	texts   []dai.PictureText
	refs    []dsc.AssistantSource
	skipped []string
}

// pickTexts decide che cosa mandare. Se tutto ci sta, i testi vanno interi. Altrimenti ogni fonte entra con i passaggi già
// ricavati dalla lettura, e lo spazio che resta va ai testi interi da cui è uscito di più.
func pickTexts(sources []dsc.AssistantSource, found []dsc.Suggestion) (out pickedTexts) {
	slices.SortStableFunc(sources, func(a, b dsc.AssistantSource) int { return heldAt(a).Compare(heldAt(b)) })
	points := map[string][]dai.PicturePoint{}
	for _, g := range found {
		if g.State != "discarded" {
			text := strings.TrimSpace(g.Text + ". " + g.Why)
			points[g.SourceID] = append(points[g.SourceID], dai.PicturePoint{Text: strings.TrimSuffix(text, "."), Quote: g.Quote, Moment: g.Moment})
		}
	}
	short := fitPoints(points)
	size := map[string]int{}
	total := 0
	for _, src := range sources {
		size[src.ID] = len([]rune(src.Body))
		total += size[src.ID]
	}
	whole := map[string]bool{}
	if total <= pictureRunes {
		for _, src := range sources {
			whole[src.ID] = true
		}
	} else if !short {
		whole = fullTexts(sources, points, size)
	}
	for _, src := range sources {
		text := dai.PictureText{Title: src.Title + " · " + heldAt(src).Format(time.DateOnly)}
		if src.People != "" {
			text.Title += " · " + src.People
		}
		switch {
		case whole[src.ID]:
			text.Body = src.Body
		case len(points[src.ID]) > 0:
			text.Points, text.Short = points[src.ID], short
		default:
			out.skipped = append(out.skipped, src.ID)
			continue
		}
		out.texts = append(out.texts, text)
		out.refs = append(out.refs, src)
	}
	return out
}

// fitPoints fa stare i punti di tutte le fonti nello spazio, togliendo prima le parole esatte, che servono solo a chi
// controlla, e poi gli ultimi punti delle fonti che ne hanno di più: nessuna fonte resta fuori perché le altre sono lunghe.
func fitPoints(points map[string][]dai.PicturePoint) (short bool) {
	cost := func(short bool) (n int) {
		for _, list := range points {
			for _, p := range list {
				n += len([]rune(p.Text))
				if !short {
					n += len([]rune(p.Quote))
				}
			}
		}
		return n
	}
	if cost(false) <= pictureRunes {
		return false
	}
	for most := longest(points); most > 1 && cost(true) > pictureRunes; most-- {
		for id, list := range points {
			points[id] = list[:min(len(list), most-1)]
		}
	}
	return true
}

func longest(points map[string][]dai.PicturePoint) int {
	n := 0
	for _, list := range points {
		n = max(n, len(list))
	}
	return n
}

// fullTexts sceglie i testi da mandare interi nello spazio che i passaggi lasciano libero.
func fullTexts(sources []dsc.AssistantSource, points map[string][]dai.PicturePoint, size map[string]int) map[string]bool {
	room := pictureRunes
	cost := map[string]int{}
	for _, src := range sources {
		for _, p := range points[src.ID] {
			cost[src.ID] += len([]rune(p.Text + p.Quote))
		}
		room -= cost[src.ID]
	}
	// Prima chi ha detto di più in meno spazio: una nota di dieci righe con cinque punti vale più di un'ora di verbale.
	ranked := slices.Clone(sources)
	worth := func(s dsc.AssistantSource) float64 { return float64(len(points[s.ID])) / float64(size[s.ID]+1) }
	slices.SortStableFunc(ranked, func(a, b dsc.AssistantSource) int {
		switch x, y := worth(a), worth(b); {
		case x > y:
			return -1
		case x < y:
			return 1
		}
		return 0
	})
	whole := map[string]bool{}
	for _, src := range ranked {
		if more := size[src.ID] - cost[src.ID]; more <= room {
			whole[src.ID] = true
			room -= max(more, 0)
		}
	}
	return whole
}

func heldAt(src dsc.AssistantSource) time.Time {
	if src.HeldAt != nil {
		return *src.HeldAt
	}
	return src.At
}

// save scrive il quadro nuovo tenendo l'identità delle voci che continuano, così le scelte delle persone restano al loro posto.
func (r *pictureRun) save(tx pgx.Tx, found dai.Picture) error {
	e, id := r.e, r.due.DiscoveryID
	if _, err := e.writable(tx, id, false); err != nil {
		return err
	}
	c := dsc.PictureContent{Problem: found.Problem, Asked: found.Asked, Blocks: found.Blocks, Changes: found.Changes, Skipped: r.skipped}
	if r.again {
		c.Changes = []string{}
	}
	if c.Skipped == nil {
		c.Skipped = []string{}
	}
	used := map[string]bool{}
	for _, x := range found.Items {
		item := dsc.PictureItem{ID: x.Was, Kind: x.Kind, Area: x.Area, Text: x.Text, Why: x.Why, WrongIf: x.WrongIf, Ask: x.Ask, Who: x.Who,
			Cites: r.cites(x.Refs), Parts: []dsc.PicturePart{}}
		for _, p := range x.Parts {
			item.Parts = append(item.Parts, dsc.PicturePart{Text: p.Text, Who: p.Who, Cites: r.cites(p.Refs)})
		}
		if item.ID == "" || used[item.ID] {
			item.ID, item.New = db.NewID(), !r.again && len(r.in.Before) > 0
		}
		used[item.ID] = true
		c.Items = append(c.Items, item)
	}
	read := []string{}
	for _, src := range r.refs {
		read = append(read, dsc.SourceRef(src.ID, src.Version))
	}
	if err := dsc.AddUse(e.ctx, tx, id, "picture", r.run.Cost, r.run.Tokens); err != nil {
		return err
	}
	ok, err := dsc.FinishPicture(e.ctx, tx, id, read, c)
	if err != nil || !ok {
		return err
	}
	if err := dsc.Touch(e.ctx, tx, id); err != nil {
		return err
	}
	return e.auditDiscovery(tx, id, "ai.picture", assistantAudit{Tokens: r.run.Tokens, Sources: len(read), Repeats: r.repeats})
}

func (r *pictureRun) cites(refs []dai.PictureRef) []dsc.PictureCite {
	out := []dsc.PictureCite{}
	for _, ref := range refs {
		src := r.refs[ref.Text]
		out = append(out, dsc.PictureCite{SourceID: src.ID, Version: src.Version, Quote: clip.Runes(ref.Quote, 500), Moment: ref.Moment})
	}
	return out
}
